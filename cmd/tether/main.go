package main

import (
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"tether/internal/auth"
	"tether/internal/autostart"
	"tether/internal/browser"
	"tether/internal/config"
	"tether/internal/hooks"
	"tether/internal/network"
	"tether/internal/notify"
	"tether/internal/runner"
	"tether/internal/secrets"
	"tether/internal/server"
	"tether/internal/sessions"
	"tether/internal/store"
	"tether/internal/tray"
	"tether/web"
)

const AppName = "Tether"

const port = 7878

func main() {
	setupLogging()

	ui, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		log.Fatal(err)
	}
	configDir, err := config.Dir()
	if err != nil {
		log.Fatalf("config folder: %v", err)
	}
	settings, err := config.Load(configDir)
	if err != nil {
		log.Fatalf("config.json: %v", err)
	}
	database, err := store.Open(filepath.Join(configDir, "tether.db"))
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
	library.SetStore(database)
	notifier, err := notify.New(database, authenticator.ValidLoginsUsedAfter)
	if err != nil {
		log.Fatalf("notifications: %v", err)
	}
	claudeSettingsPath, err := hooks.ClaudeSettingsPath()
	if err != nil {
		log.Fatalf("claude code settings: %v", err)
	}
	hub := hooks.NewHub(library, notifier)
	// Claude processes end with Tether: their input closes when it exits, and Claude Code then exits too.
	claudeRunner := runner.New(library, hub, settings.AllowedRoots, "")
	appServer := server.New(ui, port, server.Services{
		Auth:               authenticator,
		Library:            library,
		Watcher:            watcher,
		Hub:                hub,
		Runner:             claudeRunner,
		Notifier:           notifier,
		Certificates:       network.NewCertificates(configDir),
		ClaudeSettingsPath: claudeSettingsPath,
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
	notify.HandleMacActions(notify.MacActions{
		Answer: func(permissionID string, allow bool) error {
			choice := hooks.ChoiceDeny
			if allow {
				choice = hooks.ChoiceAllow
			}
			return hub.Answer(permissionID, hooks.Reply{Choice: choice})
		},
		Open: func(path string) { browser.Open(appServer.LocalURL() + path) },
	})

	if !authenticator.SetupComplete() {
		browser.Open(appServer.LocalURL() + "/setup")
	}

	if err := autostart.Refresh(); err != nil {
		log.Printf("launch at login refresh: %v", err)
	}

	tray.Run(AppName, appServer, database)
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
func setupLogging() {
	configDir, err := config.Dir()
	if err != nil {
		return
	}
	logFile, err := os.OpenFile(filepath.Join(configDir, "tether.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, logFile))
}
