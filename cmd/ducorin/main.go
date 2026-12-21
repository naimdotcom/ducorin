package main

import (
	"context"
	"flag"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"ducorin/internal/agent"
	"ducorin/internal/agent/claude"
	"ducorin/internal/agent/shared"
	"ducorin/internal/auth"
	"ducorin/internal/autostart"
	"ducorin/internal/browser"
	"ducorin/internal/config"
	"ducorin/internal/demo"
	"ducorin/internal/git"
	"ducorin/internal/hooks"
	"ducorin/internal/network"
	"ducorin/internal/notify"
	"ducorin/internal/schedule"
	"ducorin/internal/secrets"
	"ducorin/internal/server"
	"ducorin/internal/sessions"
	"ducorin/internal/speech"
	"ducorin/internal/store"
	"ducorin/internal/tray"
	"ducorin/web"
)

const AppName = "Ducorin"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "addon" {
		os.Exit(runAddonCommand(os.Args[2:]))
	}

	demoMode := flag.Bool("demo", false, "run a self-contained demo with sample data on 127.0.0.1")
	portOverride := flag.Int("port", 0, "TCP port to listen on")
	flag.Parse()

	if *portOverride < 0 || *portOverride > 65535 {
		log.Fatalf("invalid port %d: must be between 1 and 65535", *portOverride)
	}

	ui, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		log.Fatal(err)
	}
	if *demoMode {
		port := demo.DefaultPort
		if *portOverride > 0 {
			port = *portOverride
		}
		if err := demo.Run(ui, port); err != nil {
			log.Fatal(err)
		}
		return
	}

	logPath := setupLogging()

	configDir, err := config.Dir()
	if err != nil {
		log.Fatalf("config folder: %v", err)
	}
	settings, err := config.Load(configDir)
	if err != nil {
		log.Fatalf("config.json: %v", err)
	}
	if *portOverride > 0 {
		settings.Port = *portOverride
	}
	database, err := store.Open(filepath.Join(configDir, "ducorin.db"))
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer database.Close()
	secretStore, err := secrets.New(database)
	if err != nil {
		log.Fatalf("secret store: %v", err)
	}
	authenticator, err := auth.New(database, secretStore)
	if err != nil {
		log.Fatalf("read authenticator secret: %v", err)
	}

	sessionsRoot, err := sessions.DefaultRoot()
	if err != nil {
		log.Fatalf("sessions folder: %v", err)
	}
	watcher, err := sessions.Watch(sessionsRoot)
	if err != nil {
		log.Fatalf("watch sessions: %v", err)
	}
	library := sessions.NewLibrary(sessionsRoot)
	chatsRoot := filepath.Join(configDir, "chats")
	if err := os.MkdirAll(chatsRoot, 0o700); err != nil {
		log.Fatalf("chats folder: %v", err)
	}
	library.AddRoot(chatsRoot)
	if codexRoot, err := sessions.DefaultCodexRoot(); err == nil {
		library.SetCodexRoot(codexRoot)
	}
	watcher.AddRoot(chatsRoot)
	library.SetStore(database)
	library.SetHiddenFolders(settings.HiddenFolders)
	notifier, err := notify.New(database, authenticator.ValidLoginsUsedAfter)
	if err != nil {
		log.Fatalf("notifications: %v", err)
	}
	claudeSettingsPath, err := hooks.ClaudeSettingsPath()
	if err != nil {
		log.Fatalf("claude code settings: %v", err)
	}
	hub := hooks.NewHub(library, notifier)
	hub.SetStore(database)
	// Claude processes end with Ducorin: their input closes when it exits, and Claude Code then exits too.
	claudeRunner := claude.New(library, hub, settings.AllowedRoots, "")
	claudeRunner.SetStore(database)
	capabilities := agent.NewCapabilitiesCache(database)
	claudeRunner.SetCapabilitiesCache(capabilities)
	agents := newAgentSet(agent.NewCatalog(database), claudeRunner, shared.Host{
		Library: library, Attention: hub, Store: database, ChatsRoot: chatsRoot, AllowedRoots: settings.AllowedRoots,
		Capabilities: capabilities,
	})
	hub.SetAgentNames(func(agentID string) string {
		for _, each := range agents.router.Agents() {
			if manifest := each.Manifest(); manifest.ID == agentID {
				return manifest.Name
			}
		}
		return ""
	})
	budget := schedule.NewBudget(database, func() (float64, error) {
		usage, err := library.UsageAnalyticsFor(time.Now(), "", sessions.UsageToday)
		return usage.Today.CostUSD, err
	}, func(title, body string) {
		notifier.Send(notify.Message{Kind: notify.KindAttention, Title: title, Body: body, URL: "/usage", Tag: "daily-cost-limit"})
	})
	scheduler := schedule.New(database, agents.router)
	scheduler.ChatBusy = hub.ChatBusy
	scheduler.Budget = budget
	scheduler.ProjectFolder = library.ProjectPath
	scheduler.Projects = func() ([]string, error) {
		projects, err := library.ListProjects()
		ids := make([]string, 0, len(projects))
		for _, project := range projects {
			ids = append(ids, project.ID)
		}
		return ids, err
	}
	gitService := git.New(library, settings.AllowedRoots)
	gitService.SetMessageGenerator(git.NewAgentMessageGenerator(agents, storeCommitMessageSettings{store: database}))
	appServer := server.New(ui, settings.Port, server.Services{
		Auth:               authenticator,
		Store:              database,
		Library:            library,
		Watcher:            watcher,
		Hub:                hub,
		Runner:             agents.router,
		Capabilities:       capabilities,
		Addons:             agents.catalog,
		AgentProgram:       agents.program,
		AgentsChanged:      agents.refresh,
		Git:                gitService,
		Notifier:           notifier,
		Certificates:       network.NewCertificates(configDir),
		Speech:             speech.New(filepath.Join(configDir, "speech")),
		ClaudeSettingsPath: claudeSettingsPath,
		LogPath:            logPath,
		AllowedRoots:       settings.AllowedRoots,
		Quit:               tray.Quit,
		PreviewPort:        settings.PreviewPort,
		Scheduler:          scheduler,
		Budget:             budget,
		ThemesFolder:       filepath.Join(configDir, "themes"),
	})

	if err := appServer.Start(); err != nil {
		if anotherCopyRunning(appServer.LocalURL()) {
			log.Printf("%s is already running; opening it", AppName)
			browser.Open(appServer.LocalURL())
			return
		}
		log.Fatalf("cannot start: %v", err)
	}
	log.Printf("%s running at %s", AppName, appServer.LocalURL())
	go warmCaches(library, agents.router)
	scheduler.Start(context.Background())
	notify.HandleMacActions(notify.MacActions{
		Answer: func(permissionID string, allow bool) error {
			choice := hooks.ChoiceDeny
			if allow {
				choice = hooks.ChoiceAllow
			}
			return hub.AnswerAs(permissionID, hooks.Reply{Choice: choice}, "desktop notification")
		},
		Open: func(path string) { browser.Open(appServer.OneTimeURL(path)) },
	})

	if !authenticator.SetupComplete() {
		browser.Open(appServer.OneTimeURL("/setup"))
	}

	if err := autostart.Refresh(); err != nil {
		log.Printf("launch at login refresh: %v", err)
	}

	tray.Run(AppName, appServer, database)
}

// warmCaches reads every transcript once at launch (about a second for a few hundred MB), so the first
// page after a restart finds the project list, usage and plan limits ready instead of waiting for them.
func warmCaches(library *sessions.Library, runner agent.Agent) {
	started := time.Now()
	if _, err := library.ListProjects(); err != nil {
		log.Printf("warm project list: %v", err)
	}
	if _, err := library.UsageAnalytics(time.Now()); err != nil {
		log.Printf("warm usage: %v", err)
	}
	runner.UsageLimits()
	log.Printf("caches warmed in %s", time.Since(started).Round(time.Millisecond))
}

func anotherCopyRunning(localURL string) bool {
	client := http.Client{Timeout: 2 * time.Second}
	response, err := client.Get(localURL + "/api/health")
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode == http.StatusOK
}

// The .app has no terminal, so logs also go to a file in the config folder.
func setupLogging() string {
	configDir, err := config.Dir()
	if err != nil {
		return ""
	}
	logPath := filepath.Join(configDir, "ducorin.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return ""
	}
	log.SetOutput(io.MultiWriter(os.Stderr, logFile))
	return logPath
}

type storeCommitMessageSettings struct {
	store *store.Store
}

func (s storeCommitMessageSettings) CommitMessageSettings() git.CommitMessageSettings {
	agentID, _, _ := s.store.Setting(git.SettingCommitMsgAgent)
	model, _, _ := s.store.Setting(git.SettingCommitMsgModel)
	return git.CommitMessageSettings{Agent: agentID, Model: model}
}
