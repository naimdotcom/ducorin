package server

import (
	"context"
	"ducorin/internal/agent"
	"io/fs"
	"net/http"
	"time"

	"ducorin/internal/hooks"
	"ducorin/internal/notify"
	"ducorin/internal/sessions"
	"ducorin/internal/speech"
	"ducorin/internal/store"
)

// DemoServices are the self-contained services used by ducorin --demo.
type DemoServices struct {
	Store             *store.Store
	Library           *sessions.Library
	Watcher           *sessions.Watcher
	Hub               *hooks.Hub
	Runner            agent.Agent
	Git               GitService
	Speech            *speech.Manager
	Notifier          *notify.Notifier
	DiagnosticsReport func(ctx context.Context) DiagnosticsReport
	OnReset           func() error
}

// NewDemo constructs a loopback-only Server without login or Tailscale.
// It is a separate constructor from New so normal mode cannot inherit an auth bypass.
func NewDemo(ui fs.FS, port int, services DemoServices) *Server {
	server := &Server{
		port:      port,
		demo:      true,
		listeners: map[string]*http.Server{},
	}
	mux := http.NewServeMux()
	(&speechAPI{speech: services.Speech}).register(mux)
	mux.HandleFunc("GET /api/health", handleHealth)
	mux.HandleFunc("GET /api/connect", server.handleConnect)
	mux.HandleFunc("GET /api/connect/qr.png", server.handleConnectQR)

	mux.HandleFunc("GET /api/auth/status", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, request, map[string]bool{
			"authenticated": true,
			"local":         true,
			"setupComplete": true,
		})
	})
	mux.HandleFunc("GET /api/auth/sessions", func(writer http.ResponseWriter, request *http.Request) {
		now := time.Now()
		writeJSON(writer, request, []map[string]any{
			{
				"id":         1,
				"device":     "iPhone (Safari)",
				"ip":         "100.64.0.42",
				"method":     "totp",
				"createdAt":  now.Add(-48 * time.Hour),
				"lastSeenAt": now.Add(-12 * time.Minute),
				"current":    false,
			},
		})
	})
	mux.HandleFunc("POST /api/auth/logout", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, request, map[string]bool{"ok": true})
	})

	(&sessionsAPI{library: services.Library, watcher: services.Watcher, hub: services.Hub, notifier: services.Notifier, runner: services.Runner}).register(mux)

	hooksHandler := &hooksAPI{hub: services.Hub}
	mux.HandleFunc("GET /api/attention", hooksHandler.handleAttention)
	mux.HandleFunc("POST /api/permissions/{id}", hooksHandler.handleAnswer)
	demoClaudeStatus := connectionStatus{Connected: true, SettingsPath: "(demo)"}
	mux.HandleFunc("GET /api/claude-connection", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, request, demoClaudeStatus)
	})
	mux.HandleFunc("POST /api/claude-connection", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, request, demoClaudeStatus)
	})
	mux.HandleFunc("DELETE /api/claude-connection", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, request, demoClaudeStatus)
	})

	if services.Runner != nil {
		(&runnerAPI{runner: services.Runner}).register(mux)
		(&usageAPI{library: services.Library, runner: services.Runner}).register(mux)
		(&agentsAPI{agent: services.Runner}).register(mux)
	}
	// No folders are allowed, so the demo can add no project from this computer.
	(&projectsAPI{library: services.Library}).register(mux)
	(&historyAPI{store: services.Store, library: services.Library}).register(mux)
	(&stopAllAPI{hub: services.Hub, runner: services.Runner}).register(mux)
	if services.Notifier != nil {
		(&notifyAPI{notifier: services.Notifier}).register(mux)
	}
	(&organizeAPI{library: services.Library}).register(mux)
	(&themesAPI{}).register(mux)
	if services.Store != nil {
		(&promptsAPI{store: services.Store}).register(mux)
	}
	if services.Git != nil {
		(&gitAPI{git: services.Git}).register(mux)
	}
	if services.DiagnosticsReport != nil {
		mux.HandleFunc("GET /api/diagnostics", func(writer http.ResponseWriter, request *http.Request) {
			writeJSON(writer, request, services.DiagnosticsReport(request.Context()))
		})
	}
	mux.HandleFunc("POST /api/demo/reset", func(writer http.ResponseWriter, request *http.Request) {
		if services.OnReset != nil {
			if err := services.OnReset(); err != nil {
				writeAPIError(writer, err)
				return
			}
		}
		writeJSON(writer, request, map[string]bool{"ok": true})
	})

	mux.Handle("/", spaHandler(ui))
	server.handler = server.requireKnownHost(mux)
	return server
}
