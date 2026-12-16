package auth

import (
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"
)

const cookieName = "tether_session"

const loginRequiredPage = `<!doctype html>
<html><head><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Tether</title>
<style>body{margin:0;min-height:100vh;display:grid;place-content:center;text-align:center;
background:#1e1e1e;color:#ccc;font-family:-apple-system,system-ui,sans-serif;padding:24px}</style></head>
<body><div><h1>Tether</h1><p>Open the Tether menu on your computer, choose “Open on phone…”, and scan the QR code.</p></div></body></html>`

// Auth lets requests from this computer through and asks everyone else for the login cookie.
type Auth struct {
	token string
}

func New(token string) *Auth {
	return &Auth{token: token}
}

// IsLocal reports whether the request comes from this computer itself.
func IsLocal(request *http.Request) bool {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (auth *Auth) LoginPath() string {
	return "/login?token=" + auth.token
}

func (auth *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/login" {
			auth.handleLogin(writer, request)
			return
		}
		if IsLocal(request) || auth.hasValidCookie(request) {
			next.ServeHTTP(writer, request)
			return
		}
		writeLoginRequired(writer, request)
	})
}

func (auth *Auth) handleLogin(writer http.ResponseWriter, request *http.Request) {
	if !auth.matches(request.URL.Query().Get("token")) {
		writeLoginRequired(writer, request)
		return
	}
	http.SetCookie(writer, &http.Cookie{
		Name:     cookieName,
		Value:    auth.token,
		Path:     "/",
		Expires:  time.Now().AddDate(1, 0, 0),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(writer, request, "/", http.StatusSeeOther)
}

func (auth *Auth) hasValidCookie(request *http.Request) bool {
	cookie, err := request.Cookie(cookieName)
	return err == nil && auth.matches(cookie.Value)
}

func (auth *Auth) matches(candidate string) bool {
	return candidate != "" && subtle.ConstantTimeCompare([]byte(candidate), []byte(auth.token)) == 1
}

func writeLoginRequired(writer http.ResponseWriter, request *http.Request) {
	if strings.HasPrefix(request.URL.Path, "/api/") {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(writer).Encode(map[string]string{"error": "login required"})
		return
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusUnauthorized)
	writer.Write([]byte(loginRequiredPage))
}
