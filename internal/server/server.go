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
	"sync"
	"time"

	"github.com/skip2/go-qrcode"

	"ducorin/internal/agent"
	"ducorin/internal/auth"
	"ducorin/internal/git"
	"ducorin/internal/hooks"
	"ducorin/internal/network"
	"ducorin/internal/notify"
	"ducorin/internal/preview"
	"ducorin/internal/schedule"
	"ducorin/internal/sessions"
	"ducorin/internal/speech"
	"ducorin/internal/store"
)

// Server serves the same handler on localhost and, when connected, on the Tailscale address.
type Server struct {
	port         int
	previewPort  int
	preview      http.Handler
	demo         bool
	handler      http.Handler
	auth         *auth.Auth
	certificates *network.Certificates
	hub          *hooks.Hub
	store        *store.Store

	mutex          sync.Mutex
	running        bool
	listeners      map[string]*http.Server // keyed by listen address
	tailscaleHost  string
	tailscaleState network.TailscaleState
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
	Auth    *auth.Auth
	Store   *store.Store
	Library *sessions.Library
	Watcher *sessions.Watcher
	Hub     *hooks.Hub
	Runner  agent.Agent
	// Capabilities tells the live stream when an agent's commands or models changed.
	Capabilities *agent.CapabilitiesCache
	// Quit ends Ducorin the same way its Quit menu item does; nil when it cannot (tests, demo).
	Quit func()
	// PreviewPort is where the phone opens dev servers on this computer; 0 turns preview off.
	PreviewPort        int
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
	// Scheduler runs schedules; Budget holds the daily cost limit. Both nil in demo mode.
	Scheduler *schedule.Scheduler
	Budget    *schedule.Budget
	// ThemesFolder holds the user's own theme files; empty means none.
	ThemesFolder string
}

func New(ui fs.FS, port int, services Services) *Server {
	if services.Auth == nil {
		panic("server.New requires non-nil Auth")
	}
	server := &Server{port: port, previewPort: services.PreviewPort, auth: services.Auth, certificates: services.Certificates, hub: services.Hub, store: services.Store, listeners: map[string]*http.Server{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", handleHealth)
	if services.PreviewPort != 0 {
		server.preview = server.requirePreviewHost(&preview.Proxy{
			LoggedIn:       services.Auth.LoggedIn,
			Refused:        []int{port, services.PreviewPort},
			PrivateCookies: []string{auth.SessionCookieName},
		})
		(&previewAPI{server: server}).register(mux)
	}
	mux.HandleFunc("GET /api/connect", server.handleConnect)
	mux.HandleFunc("GET /api/connect/qr.png", server.handleConnectQR)
	mux.HandleFunc("GET /api/connect/tailscale-qr.png", handleTailscaleQR)
	services.Auth.RegisterRoutes(mux)
	(&sessionsAPI{library: services.Library, watcher: services.Watcher, hub: services.Hub, notifier: services.Notifier, runner: services.Runner, capabilities: services.Capabilities, buildID: buildID(ui)}).register(mux)
	(&updateAPI{hub: services.Hub, quit: services.Quit}).register(mux)
	if services.Store != nil {
		(&rulesAPI{store: services.Store}).register(mux)
	}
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
	(&usageAPI{library: services.Library, runner: services.Runner, budget: services.Budget}).register(mux)
	if services.Store != nil && services.Scheduler != nil {
		(&schedulesAPI{store: services.Store, scheduler: services.Scheduler}).register(mux)
	}
	(&organizeAPI{library: services.Library}).register(mux)
	(&themesAPI{folder: services.ThemesFolder}).register(mux)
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
	server.handler = logSlowRequests(server.requireKnownHost(services.Auth.Middleware(mux)))
	return server
}

// requireKnownHost answers only to the addresses Ducorin listens on. This stops DNS rebinding:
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
			http.Error(writer, unknownHostMessage, http.StatusMisdirectedRequest)
			return
		}
		// Off this computer only HTTPS is served: it carries the post-quantum key exchange, and secure
		// cookies and notifications need it.
		if onTailscale && request.TLS == nil {
			if domain == "" {
				http.Error(writer, httpsOffMessage, http.StatusForbidden)
				return
			}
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

// PhoneURL is the HTTPS *.ts.net address a phone on the same tailnet opens, or "" when there is none
// yet; PhoneProblem says why. Plain HTTP is never offered off this computer: no post-quantum TLS,
// no secure cookie and no notifications.
func (server *Server) PhoneURL() string {
	if server.PhoneProblem() != "" {
		return ""
	}
	return fmt.Sprintf("https://%s:%d", server.certificates.Domain(), server.port)
}

// unknownHostMessage answers a request for a name Ducorin doesn't serve, such as a renamed computer.
const unknownHostMessage = "Open Ducorin with the address shown on its Connect page."

// PhoneProblem explains, in words for the user, why the phone cannot connect; "" when it can.
func (server *Server) PhoneProblem() string {
	return phoneProblems[server.PhoneState()]
}

// Phone setup states beyond Tailscale's own: Ducorin waiting for its certificate, or phone access off.
const (
	phoneCertificatePending network.TailscaleState = "certificatePending"
	phoneOff                network.TailscaleState = "off"
)

var phoneProblems = map[network.TailscaleState]string{
	phoneOff:                      "Phone access is off in this mode.",
	network.TailscaleNotInstalled: "Tailscale isn't installed on this computer. Install it from https://tailscale.com/download, then sign in.",
	network.TailscaleStopped:      "Tailscale isn't running on this computer. Open the Tailscale app and connect.",
	network.TailscaleNeedsLogin:   "Tailscale on this computer is signed out. Open Tailscale and sign in.",
	network.TailscaleNoHTTPS:      httpsOffMessage,
	phoneCertificatePending:       "Getting the HTTPS certificate from Tailscale. This takes up to a minute.",
	network.TailscaleReady:        "",
}

// PhoneState is the next phone setup step, from the last Tailscale check and Ducorin's own listeners.
func (server *Server) PhoneState() network.TailscaleState {
	if server.demo || server.certificates == nil {
		return phoneOff
	}
	server.mutex.Lock()
	state, tailscaleHost := server.tailscaleState, server.tailscaleHost
	server.mutex.Unlock()
	switch {
	case state != "" && state != network.TailscaleReady:
		return state
	case tailscaleHost == "":
		return network.TailscaleStopped
	case server.certificates.Domain() != "":
		return network.TailscaleReady
	case state == network.TailscaleReady:
		return phoneCertificatePending
	}
	// Not checked with Tailscale yet: without a certificate, HTTPS being off is the usual reason.
	return network.TailscaleNoHTTPS
}

// checkTailscale asks Tailscale for its state and tells open pages when the phone setup step changes.
func (server *Server) checkTailscale() {
	if server.demo {
		return
	}
	state := network.CheckTailscale(context.Background())
	server.mutex.Lock()
	server.tailscaleState = state
	server.mutex.Unlock()
	server.reportPhoneSetup()
}

func (server *Server) reportPhoneSetup() {
	if server.hub == nil {
		return
	}
	state := server.PhoneState()
	server.hub.SetPhoneSetup(hooks.PhoneSetup{
		State:         string(state),
		Problem:       phoneProblems[state],
		PhoneURL:      server.PhoneURL(),
		PhoneSignedIn: server.phoneHasSignedIn(),
	})
}

// phoneHasSignedIn reports whether a device other than this computer has an active login, which
// means the phone setup was finished at least once.
func (server *Server) phoneHasSignedIn() bool {
	if server.store == nil {
		return false
	}
	logins, err := server.store.ActiveLoginSessions(server.auth.ValidLoginsUsedAfter())
	if err != nil {
		return false
	}
	for _, login := range logins {
		if ip := net.ParseIP(login.IP); ip != nil && !ip.IsLoopback() {
			return true
		}
	}
	return false
}

const httpsOffMessage = "Turn on HTTPS Certificates in the Tailscale admin console (DNS page), then wait a minute. Ducorin only lets your phone in over HTTPS."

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
		go server.checkTailscale()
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
	if server.running {
		server.syncTailscaleLocked()
	}
	server.mutex.Unlock()
	server.checkTailscale()
}

func (server *Server) syncTailscaleLocked() {
	current := network.TailscaleIPv4()
	if current == server.tailscaleHost {
		return
	}
	if server.tailscaleHost != "" {
		address := net.JoinHostPort(server.tailscaleHost, fmt.Sprint(server.port))
		previewAddress := net.JoinHostPort(server.tailscaleHost, fmt.Sprint(server.previewPort))
		for _, each := range []string{address, previewAddress} {
			if httpServer, ok := server.listeners[each]; ok {
				httpServer.Close()
				delete(server.listeners, each)
			}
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
	if server.preview != nil {
		// Preview is optional: Ducorin works without it if its port is taken.
		if err := server.listenPreview(current); err != nil {
			log.Printf("could not open preview on Tailscale %s: %v", current, err)
		}
	}
}

// listenPreview opens the preview door: HTTPS only, and HTTP/1.1 only, because dev servers' live
// reload uses WebSocket upgrades, which HTTP/2 does not carry through the proxy.
func (server *Server) listenPreview(host string) error {
	address := net.JoinHostPort(host, fmt.Sprint(server.previewPort))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	listener = tls.NewListener(listener, &tls.Config{
		GetCertificate: server.certificates.GetCertificate,
		MinVersion:     tls.VersionTLS12,
		NextProtos:     []string{"http/1.1"},
	})
	httpServer := &http.Server{Handler: server.preview, ReadHeaderTimeout: 10 * time.Second}
	server.listeners[address] = httpServer
	go func() {
		if err := httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("preview on %s stopped: %v", address, err)
		}
	}()
	log.Printf("preview listening on https://%s", address)
	return nil
}

// PreviewOrigin is the address the phone opens previews at, or "" when the phone cannot connect.
func (server *Server) PreviewOrigin() string {
	if server.preview == nil || server.PhoneProblem() != "" {
		return ""
	}
	return fmt.Sprintf("https://%s:%d", server.certificates.Domain(), server.previewPort)
}

// requirePreviewHost answers only to the *.ts.net name, for the same DNS-rebinding reason as requireKnownHost.
func (server *Server) requirePreviewHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		host, _, err := net.SplitHostPort(request.Host)
		if err != nil {
			host = request.Host
		}
		if server.certificates == nil || host == "" || host != server.certificates.Domain() {
			http.Error(writer, unknownHostMessage, http.StatusMisdirectedRequest)
			return
		}
		next.ServeHTTP(writer, request)
	})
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
			NextProtos:     []string{"h2", "http/1.1"},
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
		http.Error(writer, auth.LocalOnlyMessage, http.StatusForbidden)
		return
	}
	writeJSON(writer, request, map[string]string{"phoneUrl": server.PhoneURL(), "problem": server.PhoneProblem()})
}

func (server *Server) handleConnectQR(writer http.ResponseWriter, request *http.Request) {
	if !auth.IsDirectLocal(request) {
		http.Error(writer, auth.LocalOnlyMessage, http.StatusForbidden)
		return
	}
	phoneURL := server.PhoneURL()
	if phoneURL == "" {
		http.Error(writer, server.PhoneProblem(), http.StatusServiceUnavailable)
		return
	}
	writeQR(writer, phoneURL)
}

// tailscaleDownloadURL picks the App Store or Play Store page for the phone that opens it.
const tailscaleDownloadURL = "https://tailscale.com/download"

// handleTailscaleQR shows the phone where to get Tailscale; the link is public, so any device may ask.
func handleTailscaleQR(writer http.ResponseWriter, _ *http.Request) {
	writeQR(writer, tailscaleDownloadURL)
}

func writeQR(writer http.ResponseWriter, text string) {
	image, err := qrcode.Encode(text, qrcode.Medium, 512)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}
	writer.Header().Set("Content-Type", "image/png")
	writer.Header().Set("Cache-Control", "no-store")
	writer.Write(image)
}
