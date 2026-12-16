package server

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/skip2/go-qrcode"

	"tether/internal/auth"
	"tether/internal/network"
	"tether/internal/sessions"
)

// Server serves the same handler on localhost and, when connected, on the Tailscale address.
type Server struct {
	port    int
	handler http.Handler

	mutex         sync.Mutex
	running       bool
	listeners     map[string]*http.Server // keyed by listen address
	tailscaleHost string
}

func New(ui fs.FS, port int, authenticator *auth.Auth, library *sessions.Library, watcher *sessions.Watcher) *Server {
	server := &Server{port: port, listeners: map[string]*http.Server{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", handleHealth)
	mux.HandleFunc("GET /api/connect", server.handleConnect)
	mux.HandleFunc("GET /api/connect/qr.png", server.handleConnectQR)
	authenticator.RegisterRoutes(mux)
	(&sessionsAPI{library: library, watcher: watcher}).register(mux)
	mux.Handle("/", spaHandler(ui))
	server.handler = server.requireKnownHost(authenticator.Middleware(mux))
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
		server.mutex.Lock()
		known := host == "127.0.0.1" || host == "localhost" || (host != "" && host == server.tailscaleHost)
		server.mutex.Unlock()
		if !known {
			http.Error(writer, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (server *Server) LocalURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d", server.port)
}

// PhoneURL is the address a phone on the same tailnet opens, or "" when Tailscale is not connected.
func (server *Server) PhoneURL() string {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	if server.tailscaleHost == "" {
		return ""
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
	if err := server.listen("127.0.0.1"); err != nil {
		return err
	}
	server.running = true
	server.syncTailscaleLocked()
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

// SyncTailscale follows the Tailscale address as it appears, changes or disappears.
func (server *Server) SyncTailscale() {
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
	if err := server.listen(current); err != nil {
		log.Printf("could not listen on Tailscale %s: %v", current, err)
		return
	}
	server.tailscaleHost = current
}

func (server *Server) listen(host string) error {
	address := net.JoinHostPort(host, fmt.Sprint(server.port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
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
	if !auth.IsLocal(request) {
		http.Error(writer, "only available on this computer", http.StatusForbidden)
		return
	}
	writeJSON(writer, request, map[string]string{"phoneUrl": server.PhoneURL()})
}

func (server *Server) handleConnectQR(writer http.ResponseWriter, request *http.Request) {
	if !auth.IsLocal(request) {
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
