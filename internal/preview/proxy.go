// Package preview lets the phone open a dev server running on this computer: the user types a port
// and a logged-in phone's requests are forwarded to it.
package preview

import (
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// OpenPath is served by the preview door itself: it remembers the picked port and opens the app.
// The dot keeps it apart from any path a dev server uses.
const OpenPath = "/.ducorin-preview/open"

// portCookie remembers, per browser, which port the preview door forwards to.
const portCookie = "ducorin_preview_port"

// Proxy is the preview door: it forwards a logged-in browser's requests, path unchanged, to the port
// it picked on this computer. It only ever forwards to 127.0.0.1.
type Proxy struct {
	// LoggedIn says whether the request carries a valid Ducorin login.
	LoggedIn func(*http.Request) bool
	// Refused lists ports never forwarded to: Ducorin's own.
	Refused []int
	// PrivateCookies are Ducorin's own cookies; the dev server never sees them.
	PrivateCookies []string
}

func (proxy *Proxy) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if !proxy.LoggedIn(request) {
		http.Error(writer, "Log in to Ducorin on this phone first, then open the preview again.", http.StatusUnauthorized)
		return
	}
	if request.URL.Path == OpenPath {
		proxy.open(writer, request)
		return
	}
	cookie, err := request.Cookie(portCookie)
	if err != nil {
		http.Error(writer, "Pick a port in Ducorin's Preview screen first.", http.StatusBadRequest)
		return
	}
	port, ok := proxy.allowed(cookie.Value)
	if !ok {
		http.Error(writer, "That port cannot be previewed.", http.StatusForbidden)
		return
	}
	proxy.forward(port).ServeHTTP(writer, request)
}

func (proxy *Proxy) allowed(text string) (int, bool) {
	port, err := strconv.Atoi(text)
	if err != nil || port < 1 || port > 65535 || slices.Contains(proxy.Refused, port) {
		return 0, false
	}
	return port, true
}

func (proxy *Proxy) open(writer http.ResponseWriter, request *http.Request) {
	port, ok := proxy.allowed(request.URL.Query().Get("port"))
	if !ok {
		http.Error(writer, "That port cannot be previewed.", http.StatusForbidden)
		return
	}
	http.SetCookie(writer, &http.Cookie{
		Name: portCookie, Value: strconv.Itoa(port), Path: "/",
		HttpOnly: true, Secure: request.TLS != nil, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(writer, request, "/", http.StatusSeeOther)
}

func (proxy *Proxy) forward(port int) *httputil.ReverseProxy {
	target := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", port)}
	return &httputil.ReverseProxy{
		Rewrite: func(outgoing *httputil.ProxyRequest) {
			outgoing.SetURL(target)
			// Dev servers such as Vite answer only to the host names they expect.
			outgoing.Out.Host = fmt.Sprintf("localhost:%d", port)
			proxy.dropPrivateCookies(outgoing.Out)
		},
		ModifyResponse: func(response *http.Response) error {
			response.Header.Set("Referrer-Policy", "no-referrer")
			return nil
		},
		ErrorHandler: func(writer http.ResponseWriter, _ *http.Request, err error) {
			log.Printf("preview of port %d: %v", port, err)
			http.Error(writer, fmt.Sprintf("Nothing answers on port %d on your computer. Is the dev server running?", port), http.StatusBadGateway)
		},
	}
}

func (proxy *Proxy) dropPrivateCookies(request *http.Request) {
	cookies := request.Cookies()
	request.Header.Del("Cookie")
	var kept []string
	for _, cookie := range cookies {
		if cookie.Name == portCookie || slices.Contains(proxy.PrivateCookies, cookie.Name) {
			continue
		}
		kept = append(kept, cookie.Name+"="+cookie.Value)
	}
	if len(kept) > 0 {
		request.Header.Set("Cookie", strings.Join(kept, "; "))
	}
}
