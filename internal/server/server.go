package server

import (
	"context"
	"crypto/tls"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/skip2/go-qrcode"

	"tether/internal/agent"
	"tether/internal/auth"
	"tether/internal/git"
	"tether/internal/hooks"
	"tether/internal/network"
	"tether/internal/notify"
	"tether/internal/sessions"
	"tether/internal/speech"
	"tether/internal/store"
)

// Server serves the same handler on localhost and, when connected, on the Tailscale address.
type Server struct {
	port         int
	demo         bool
	handler      http.Handler
	auth         *auth.Auth
	certificates *network.Certificates

	mutex         sync.Mutex
	running       bool
	listeners     map[string]*http.Server // keyed by listen address
	tailscaleHost string
}

// GitService is the subset of git.Service exposed over HTTP.
type GitService interface {
	Status(project string) (git.Status, error)
	Diff(project, repo, path string) (git.FileDiff, error)
	Commit(project, repo, message string, files []string) (git.CommitResult, error)
	SuggestMessage(ctx context.Context, project, repo string, files []string) (git.CommitMessage, error)
	Branches(project, repo string) (git.BranchesResult, error)
	Checkout(project, repo, branch string, create bool) (git.CommandResult, error)
	Sync(project, repo, action string) (git.CommandResult, error)
	Log(project, repo string, limit, skip int) (git.LogResult, error)
	CommitDetail(project, repo, hash string) (git.CommitDetail, error)
	Stage(project, repo string, files []string) (git.CommandResult, error)
	Unstage(project, repo string, files []string) (git.CommandResult, error)
	Discard(project, repo string, files []string) (git.CommandResult, error)
	Stash(project, repo, action, message string) (git.CommandResult, error)
}

// Services are the parts of the app the HTTP API exposes.
type Services struct {
	Auth               *auth.Auth
	Store              *store.Store
	Library            *sessions.Library
	Watcher            *sessions.Watcher
	Hub                *hooks.Hub
	Runner             agent.Agent
	Git                GitService
	Notifier           *notify.Notifier
	Certificates       *network.Certificates
	Speech             *speech.Manager
	ClaudeSettingsPath string
	LogPath            string
	// Addons manages which agents exist; without it there is nothing to add or turn off.
	Addons        *agent.Catalog
	AgentProgram  func(agent.Manifest) (string, error)
	AgentsChanged func()
	// AllowedRoots are the folders a project may be added from.
	AllowedRoots []string
}

func New(ui fs.FS, port int, services Services) *Server {
	if services.Auth == nil {
		panic("server.New requires non-nil Auth")
	}
	server := &Server{port: port, auth: services.Auth, certificates: services.Certificates, listeners: map[string]*http.Server{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", handleHealth)
	mux.HandleFunc("GET /api/connect", server.handleConnect)
	mux.HandleFunc("GET /api/connect/qr.png", server.handleConnectQR)
	services.Auth.RegisterRoutes(mux)
	(&sessionsAPI{library: services.Library, watcher: services.Watcher, hub: services.Hub, notifier: services.Notifier, runner: services.Runner}).register(mux)
	(&hooksAPI{hub: services.Hub, auth: services.Auth, settingsPath: services.ClaudeSettingsPath, hookURL: server.LocalURL() + hookPath}).register(mux)
	(&runnerAPI{runner: services.Runner, store: services.Store, library: services.Library}).register(mux)
	var installed func(agent.Manifest) bool
	if services.AgentProgram != nil {
		installed = func(manifest agent.Manifest) bool {
			_, err := services.AgentProgram(manifest)
			return err == nil
		}
	}
	(&agentsAPI{agent: services.Runner, catalog: services.Addons, installed: installed}).register(mux)
	(&projectsAPI{library: services.Library, allowedRoots: services.AllowedRoots}).register(mux)
	if services.Addons != nil {
		(&addonsAPI{catalog: services.Addons, program: services.AgentProgram, changed: services.AgentsChanged}).register(mux)
	}
	(&historyAPI{store: services.Store, library: services.Library}).register(mux)
	(&stopAllAPI{auth: services.Auth, hub: services.Hub, runner: services.Runner}).register(mux)
	(&notifyAPI{notifier: services.Notifier, auth: services.Auth, certificates: services.Certificates}).register(mux)
	(&usageAPI{library: services.Library, runner: services.Runner}).register(mux)
	(&organizeAPI{library: services.Library}).register(mux)
	if services.Store != nil {
		(&promptsAPI{store: services.Store}).register(mux)
	}
	(&diagnosticsAPI{
		server:             server,
		runner:             services.Runner,
		notifier:           services.Notifier,
		certificates:       services.Certificates,
		claudeSettingsPath: services.ClaudeSettingsPath,
		hookURL:            server.LocalURL() + hookPath,
		logPath:            services.LogPath,
	}).register(mux)
	if services.Git != nil {
		(&gitAPI{git: services.Git, store: services.Store}).register(mux)
	}
	if services.Speech != nil {
		(&speechAPI{speech: services.Speech}).register(mux)
	}
	(&artifactsAPI{
		store:        services.Store,
		allowedRoots: services.AllowedRoots,
		brainRoot:    defaultBrainRoot(),
	}).register(mux)
	mux.Handle("/", spaHandler(ui))
	server.handler = server.requireKnownHost(services.Auth.Middleware(mux))
	return server
}

// requireKnownHost answers only to the addresses Tether listens on. This stops DNS rebinding:
// a website pointing its own domain at this computer would arrive with that domain as Host.
func (server *Server) requireKnownHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		host, _, err := net.SplitHostPort(request.Host)
		if err != nil {
			host = request.Host
		}
		var domain string
		if server.certificates != nil {
			domain = server.certificates.Domain()
		}
		server.mutex.Lock()
		tailscaleHost := server.tailscaleHost
		server.mutex.Unlock()
		onTailscale := !server.demo && tailscaleHost != "" && (host == tailscaleHost || (domain != "" && host == domain))
		if host != "127.0.0.1" && host != "localhost" && !onTailscale {
			http.Error(writer, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		// Once Tailscale has issued a certificate, the phone uses HTTPS only: notifications and secure cookies need it.
		if onTailscale && request.TLS == nil && domain != "" {
			target := fmt.Sprintf("https://%s:%d%s", domain, server.port, request.URL.RequestURI())
			http.Redirect(writer, request, target, http.StatusPermanentRedirect)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (server *Server) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	server.handler.ServeHTTP(writer, request)
}

func (server *Server) LocalURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d", server.port)
}

// OneTimeURL returns a single-use loopback login URL that sets a session cookie and redirects to targetPath.
func (server *Server) OneTimeURL(targetPath string) string {
	safeTarget := auth.SafeRedirectPath(targetPath)
	if server.auth == nil {
		return server.LocalURL() + safeTarget
	}
	token, err := server.auth.MintOneTimeToken()
	if err != nil {
		log.Printf("mint one-time login token: %v", err)
		return server.LocalURL() + safeTarget
	}
	return fmt.Sprintf("%s/api/auth/local?token=%s&next=%s", server.LocalURL(), token, url.QueryEscape(safeTarget))
}

// PhoneURL is the address a phone on the same tailnet opens, or "" when Tailscale is not connected.
// It is the HTTPS *.ts.net name when Tailscale has issued a certificate, else the plain Tailscale IP.
func (server *Server) PhoneURL() string {
	if server.demo || server.certificates == nil {
		return ""
	}
	domain := server.certificates.Domain()
	server.mutex.Lock()
	defer server.mutex.Unlock()
	if server.tailscaleHost == "" {
		return ""
	}
	if domain != "" {
		return fmt.Sprintf("https://%s:%d", domain, server.port)
	}
	return fmt.Sprintf("http://%s:%d", server.tailscaleHost, server.port)
}

func (server *Server) Running() bool {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	return server.running
}

// Start listens on localhost (an error here usually means another copy is running) and on Tailscale if available.
func (server *Server) Start() error {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	if server.running {
		return nil
	}
	if err := server.listen("127.0.0.1", false); err != nil {
		return err
	}
	server.running = true
	if !server.demo {
		server.syncTailscaleLocked()
		if server.certificates != nil {
			go server.certificates.Refresh()
		}
	}
	return nil
}

// Stop releases the lock before waiting for open requests, because those requests take the lock too.
func (server *Server) Stop() {
	server.mutex.Lock()
	stopping := server.listeners
	server.listeners = map[string]*http.Server{}
	server.running = false
	server.tailscaleHost = ""
	server.mutex.Unlock()

	for _, httpServer := range stopping {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		httpServer.Shutdown(ctx)
		cancel()
	}
}

// SyncTailscale follows the Tailscale address as it appears, changes or disappears, and keeps the
// HTTPS certificate current (in the background: getting one can take half a minute).
func (server *Server) SyncTailscale() {
	if server.demo {
		return
	}
	if server.certificates != nil {
		go server.certificates.Refresh()
	}
	server.mutex.Lock()
	defer server.mutex.Unlock()
	if server.running {
		server.syncTailscaleLocked()
	}
}

func (server *Server) syncTailscaleLocked() {
	current := network.TailscaleIPv4()
	if current == server.tailscaleHost {
		return
	}
	if server.tailscaleHost != "" {
		address := net.JoinHostPort(server.tailscaleHost, fmt.Sprint(server.port))
		if httpServer, ok := server.listeners[address]; ok {
			httpServer.Close()
			delete(server.listeners, address)
		}
		log.Printf("stopped listening on Tailscale %s", server.tailscaleHost)
	}
	server.tailscaleHost = ""
	if current == "" {
		return
	}
	if err := server.listen(current, true); err != nil {
		log.Printf("could not listen on Tailscale %s: %v", current, err)
		return
	}
	server.tailscaleHost = current
}

func (server *Server) listen(host string, tailscale bool) error {
	address := net.JoinHostPort(host, fmt.Sprint(server.port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	if tailscale {
		tlsConfig := &tls.Config{
			GetCertificate: server.certificates.GetCertificate,
			MinVersion:     tls.VersionTLS12,
			NextProtos:     []string{"http/1.1"},
		}
		listener = newDualListener(listener, tlsConfig, func() bool { return server.certificates.Domain() != "" })
	}
	httpServer := &http.Server{Handler: server.handler, ReadHeaderTimeout: 10 * time.Second}
	server.listeners[address] = httpServer
	go func() {
		if err := httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("server on %s stopped: %v", address, err)
		}
	}()
	log.Printf("listening on http://%s", address)
	return nil
}

func handleHealth(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, request, map[string]bool{"ok": true})
}

// The phone QR page is for the Mac's own screen; other devices have no use for it.
func (server *Server) handleConnect(writer http.ResponseWriter, request *http.Request) {
	if !auth.IsDirectLocal(request) {
		http.Error(writer, "only available on this computer", http.StatusForbidden)
		return
	}
	writeJSON(writer, request, map[string]string{"phoneUrl": server.PhoneURL()})
}

func (server *Server) handleConnectQR(writer http.ResponseWriter, request *http.Request) {
	if !auth.IsDirectLocal(request) {
		http.Error(writer, "only available on this computer", http.StatusForbidden)
		return
	}
	phoneURL := server.PhoneURL()
	if phoneURL == "" {
		http.Error(writer, "Tailscale is not connected", http.StatusServiceUnavailable)
		return
	}
	image, err := qrcode.Encode(phoneURL, qrcode.Medium, 512)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}
	writer.Header().Set("Content-Type", "image/png")
	writer.Header().Set("Cache-Control", "no-store")
	writer.Write(image)
}

// spaHandler serves real files as-is and falls back to index.html so client-side routes load.
func spaHandler(ui fs.FS) http.Handler {
	fileServer := http.FileServerFS(ui)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		name := strings.TrimPrefix(path.Clean(request.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if _, err := fs.Stat(ui, name); err != nil {
			http.ServeFileFS(writer, request, ui, "index.html")
			return
		}
		fileServer.ServeHTTP(writer, request)
	})
}
