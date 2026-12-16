package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"tether/internal/store"
)

const (
	cookieName = "tether_session"
	// Chrome caps cookie lifetime at 400 days; the database enforces the real limit (sessionIdleLimit).
	cookieMaxAgeSeconds = 400 * 24 * 60 * 60
	sessionIdleLimit    = 30 * 24 * time.Hour
	touchInterval       = time.Minute

	maxFailedLogins = 5
	lockoutDuration = 15 * time.Minute
)

const (
	settingPasswordHash = "password_hash"
	settingTOTPSecret   = "totp_secret"
	settingTOTPLastStep = "totp_last_step"
)

// Auth decides who may use Tether: this computer always, other devices only with a login session.
type Auth struct {
	store *store.Store
	now   func() time.Time

	// loginMutex serializes logins and setup so lockout counting and TOTP replay checks can't race.
	loginMutex       sync.Mutex
	failedLogins     int
	firstFailureAt   time.Time
	lockedUntil      time.Time
	pendingTOTPKey   string
	pendingTOTPImage []byte
}

func New(store *store.Store) *Auth {
	return &Auth{store: store, now: time.Now}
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

func clientIP(request *http.Request) string {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		return request.RemoteAddr
	}
	return host
}

func (auth *Auth) SetupComplete() bool {
	_, hasPassword, err := auth.store.Setting(settingPasswordHash)
	if err != nil {
		log.Printf("read settings: %v", err)
		return false
	}
	_, hasTOTP, _ := auth.store.Setting(settingTOTPSecret)
	return hasPassword && hasTOTP
}

// publicAPIPaths can be called without logging in; everything else under /api/ needs a session.
var publicAPIPaths = map[string]bool{
	"/api/health":      true,
	"/api/auth/status": true,
	"/api/auth/login":  true,
}

func (auth *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !sameOriginOrSafe(request) {
			writeError(writer, http.StatusForbidden, "cross-site request refused")
			return
		}
		if IsLocal(request) || !strings.HasPrefix(request.URL.Path, "/api/") || publicAPIPaths[request.URL.Path] {
			next.ServeHTTP(writer, request)
			return
		}
		if _, ok := auth.currentSession(request); !ok {
			writeError(writer, http.StatusUnauthorized, "login required")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

// sameOriginOrSafe blocks other websites (including ones open on this Mac) from making changes through
// the visitor's browser. Browsers always send Origin on cross-site POSTs; tools like curl send none.
func sameOriginOrSafe(request *http.Request) bool {
	switch request.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	origin := request.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	return err == nil && parsed.Host == request.Host
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (auth *Auth) currentSession(request *http.Request) (store.LoginSession, bool) {
	cookie, err := request.Cookie(cookieName)
	if err != nil || cookie.Value == "" {
		return store.LoginSession{}, false
	}
	now := auth.now()
	session, ok, err := auth.store.ActiveLoginSession(hashToken(cookie.Value), now.Add(-sessionIdleLimit))
	if err != nil {
		log.Printf("read login session: %v", err)
		return store.LoginSession{}, false
	}
	if ok && now.Sub(session.LastSeenAt) > touchInterval {
		if err := auth.store.TouchLoginSession(session.ID, clientIP(request), now); err != nil {
			log.Printf("update login session: %v", err)
		}
	}
	return session, ok
}

func (auth *Auth) startSession(writer http.ResponseWriter, request *http.Request, method string) error {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return err
	}
	token := hex.EncodeToString(tokenBytes)
	if err := auth.store.CreateLoginSession(hashToken(token), method, clientIP(request), request.UserAgent(), auth.now()); err != nil {
		return err
	}
	http.SetCookie(writer, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   cookieMaxAgeSeconds,
		HttpOnly: true,
		Secure:   request.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func clearSessionCookie(writer http.ResponseWriter) {
	http.SetCookie(writer, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}
