package demo

import (
	"context"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"ducorin/internal/hooks"
	"ducorin/internal/notify"
	"ducorin/internal/server"
	"ducorin/internal/sessions"
	"ducorin/internal/speech"
	"ducorin/internal/store"
)

const DefaultPort = 7879

const (
	// Deliberate demo scripting delay so the user sees the chat continue live after clicking Allow.
	continuationDelay = 2 * time.Second
)

// Environment owns the temporary folder, database, and demo server lifecycle.
type Environment struct {
	TempDir      string
	SessionsRoot string
	Store        *store.Store
	Library      *sessions.Library
	Watcher      *sessions.Watcher
	Hub          *hooks.Hub
	Server       *server.Server

	ctx        context.Context
	cancel     context.CancelFunc
	permMutex  sync.Mutex
	permCancel context.CancelFunc
}

// NewEnvironment creates an isolated demo environment in a fresh temp directory.
func NewEnvironment(ui fs.FS, port int) (*Environment, error) {
	if port <= 0 {
		port = DefaultPort
	}
	tempDir, err := os.MkdirTemp("", "ducorin-demo-*")
	if err != nil {
		return nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(tempDir)
		}
	}()

	database, err := store.Open(filepath.Join(tempDir, "ducorin.db"))
	if err != nil {
		return nil, err
	}
	defer func() {
		if cleanup {
			database.Close()
		}
	}()

	now := time.Now()
	sessionsRoot := filepath.Join(tempDir, "projects")
	if err := os.MkdirAll(sessionsRoot, 0o700); err != nil {
		return nil, err
	}
	if err := seedProjects(sessionsRoot, now); err != nil {
		return nil, err
	}
	if err := seedDatabase(database, now); err != nil {
		return nil, err
	}

	watcher, err := sessions.Watch(sessionsRoot)
	if err != nil {
		return nil, err
	}
	library := sessions.NewLibrary(sessionsRoot)
	library.SetStore(database)
	notifier, err := notify.New(database, func() time.Time { return time.Now().Add(-30 * 24 * time.Hour) })
	if err != nil {
		return nil, err
	}
	hub := hooks.NewHub(library, notifier)
	hub.SetStore(database)

	ctx, cancel := context.WithCancel(context.Background())
	demoRunner := newDemoRunner(ctx, sessionsRoot, library, hub)
	demoGit := newDemoGit()

	env := &Environment{
		TempDir:      tempDir,
		SessionsRoot: sessionsRoot,
		Store:        database,
		Library:      library,
		Watcher:      watcher,
		Hub:          hub,
		ctx:          ctx,
		cancel:       cancel,
	}
	env.startPendingPermission()

	env.Server = server.NewDemo(ui, port, server.DemoServices{
		Store:    database,
		Library:  library,
		Watcher:  watcher,
		Hub:      hub,
		Runner:   demoRunner,
		Git:      demoGit,
		Notifier: notifier,
		Speech:   speech.New(filepath.Join(tempDir, "speech")),
		DiagnosticsReport: func(context.Context) server.DiagnosticsReport {
			return demoDiagnosticsReport()
		},
		OnReset: env.Reset,
	})

	cleanup = false
	return env, nil
}

// Close stops the server, cancels background demo goroutines, closes the database, and removes TempDir.
func (env *Environment) Close() {
	env.permMutex.Lock()
	if env.permCancel != nil {
		env.permCancel()
	}
	env.permMutex.Unlock()
	env.cancel()
	if env.Server != nil {
		env.Server.Stop()
	}
	if env.Store != nil {
		env.Store.Close()
	}
	if env.TempDir != "" {
		os.RemoveAll(env.TempDir)
	}
}

// Reset restores the demo's pending permission request and resets the active sample chat.
func (env *Environment) Reset() error {
	env.permMutex.Lock()
	if env.permCancel != nil {
		env.permCancel()
		env.permCancel = nil
	}
	env.permMutex.Unlock()

	env.Hub.StopAll("demo reset")
	if err := resetWeatherActiveSession(env.SessionsRoot, time.Now()); err != nil {
		return err
	}
	env.startPendingPermission()
	return nil
}

func (env *Environment) startPendingPermission() {
	env.permMutex.Lock()
	if env.permCancel != nil {
		env.permCancel()
	}
	permCtx, permCancel := context.WithCancel(env.ctx)
	env.permCancel = permCancel
	env.permMutex.Unlock()

	env.Hub.SetDucorinProcess(weatherProjectID, weatherSessionID, true)
	input := pendingPermissionInput(env.SessionsRoot)
	signals, stop := env.Hub.Subscribe()
	defer stop()
	go func() {
		decision, ok := env.Hub.HoldForPhone(permCtx, input)
		if !ok || decision.Behavior != "allow" {
			return
		}
		select {
		case <-time.After(continuationDelay):
		case <-permCtx.Done():
			return
		}
		if err := appendWeatherContinuation(env.SessionsRoot, time.Now()); err != nil {
			log.Printf("demo continuation: %v", err)
		}
		env.Hub.SetActivity(weatherProjectID, weatherSessionID, hooks.StatusIdle)
	}()
	<-signals
}

func demoDiagnosticsReport() server.DiagnosticsReport {
	return server.DiagnosticsReport{
		GeneratedAt: time.Now(),
		Hostname:    "Demo MacBook Pro",
		Checks: []server.DiagnosticCheck{
			{ID: "ducorin", Label: "Ducorin & OS", Status: server.DiagnosticOK, Detail: "demo mode"},
			{ID: "claude", Label: "Claude Code CLI", Status: server.DiagnosticOK, Detail: "2.1.202 (demo)"},
			{ID: "hooks", Label: "Claude Code hooks", Status: server.DiagnosticOK, Detail: "Connected (demo)"},
			{ID: "tailscale", Label: "Tailscale address", Status: server.DiagnosticOK, Detail: "100.64.0.10 (demo)"},
			{ID: "certificate", Label: "HTTPS certificate", Status: server.DiagnosticOK, Detail: "Active for demo.ts.net"},
			{ID: "push_subscriptions", Label: "Push subscriptions", Status: server.DiagnosticOK, Detail: "1 active device"},
			{ID: "quiet_hours", Label: "Quiet hours", Status: server.DiagnosticOK, Detail: "Off"},
			{ID: "notification_failures", Label: "Notification delivery", Status: server.DiagnosticOK, Detail: "No recent failures"},
		},
		RecentFailures: []notify.SendFailure{},
		LogTail:        []string{"Ducorin demo mode active (no private data or real processes)."},
	}
}

// Run starts the demo server in the foreground and cleans up on Ctrl+C / SIGTERM.
func Run(ui fs.FS, port int) error {
	env, err := NewEnvironment(ui, port)
	if err != nil {
		return err
	}
	defer env.Close()

	if err := env.Server.Start(); err != nil {
		return err
	}
	log.Printf("Ducorin demo running at %s (press Ctrl+C to stop)", env.Server.LocalURL())

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-sigCtx.Done()
	log.Printf("stopping Ducorin demo")
	return nil
}
