package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"ducorin/internal/secrets"
	"ducorin/internal/store"
)

const (
	cookieName = "ducorin_session"
	// Chrome caps cookie lifetime at 400 days; the database enforces the real limit (sessionIdleLimit).
	cookieMaxAgeSeconds = 400 * 24 * 60 * 60
	sessionIdleLimit    = 30 * 24 * time.Hour
	touchInterval       = time.Minute

	maxFailedLogins = 5
	lockoutDuration = 15 * time.Minute
)

const (
	settingPasswordHash = "password_hash"
	settingTOTPLastStep = "totp_last_step"
)

// Auth decides who may use Ducorin: this computer before setup, any device only with a login session after.
type Auth struct {
	store   *store.Store
	secrets secrets.Store
	now     func() time.Time

	// The authenticator secret is read from the secret store once at startup and cached in memory.
	secretMutex sync.RWMutex
	totpSecret  string

	ceremonies ceremonies

	// loginMutex serializes logins and setup so lockout counting and TOTP replay checks can't race.
	loginMutex       sync.Mutex
	failedLogins     int
	firstFailureAt   time.Time
	lockedUntil      time.Time
	pendingTOTPKey   string
	pendingTOTPImage []byte

	oneTimeMutex  sync.Mutex
	oneTimeTokens map[string]oneTimeToken
}

func New(store *store.Store, secretStore secrets.Store) (*Auth, error) {
	secret, err := secretStore.Load()
	if err != nil {
		return nil, err
	}
	return &Auth{store: store, secrets: secretStore, now: time.Now, totpSecret: secret}, nil
}

func (auth *Auth) currentTOTPSecret() string {
	auth.secretMutex.RLock()
	defer auth.secretMutex.RUnlock()
	return auth.totpSecret
}

// adoptPendingTOTPKey makes the confirmed pending key the authenticator, used by setup and by reset.
// step is the time step of the confirming code, so that code can't be used again to log in.
// The caller holds loginMutex.
func (auth *Auth) adoptPendingTOTPKey(step int64, extraSettings map[string]string) error {
	if err := auth.secrets.Save(auth.pendingTOTPKey); err != nil {
		return err
	}
	auth.secretMutex.Lock()
	auth.totpSecret = auth.pendingTOTPKey
	auth.secretMutex.Unlock()

	settings := map[string]string{settingTOTPLastStep: strconv.FormatInt(step, 10)}
	for key, value := range extraSettings {
		settings[key] = value
	}
	if err := auth.store.SetSettings(settings); err != nil {
		return err
	}
	auth.pendingTOTPKey = ""
	auth.pendingTOTPImage = nil
	return nil
}

// IsLocal reports whether the request's TCP peer is a loopback address.
func IsLocal(request *http.Request) bool {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// IsProxied reports whether the request carries forwarding headers from a reverse proxy or tunnel.
func IsProxied(request *http.Request) bool {
	return len(request.Header.Values("X-Forwarded-For")) > 0 ||
		len(request.Header.Values("Forwarded")) > 0 ||
		len(request.Header.Values("X-Forwarded-Host")) > 0
}

// IsDirectLocal reports whether the request comes directly from loopback without proxy headers.
func IsDirectLocal(request *http.Request) bool {
	return IsLocal(request) && !IsProxied(request)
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
	return hasPassword && auth.currentTOTPSecret() != ""
}

// publicAPIPaths can be called without logging in; everything else under /api/ needs a session.
var publicAPIPaths = map[string]bool{
	"/api/health":      true,
	"/api/auth/status": true,
	// The installer calls it with curl; the handler itself refuses anything but this computer.
	"/api/update/restart-when-idle":   true,
	"/api/auth/login":                 true,
	"/api/auth/local":                 true,
	"/api/auth/passkeys/login/begin":  true,
	"/api/auth/passkeys/login/finish": true,
}

func (auth *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !sameOriginOrSafe(request) {
			writeError(writer, http.StatusForbidden, "This request came from another website, so Ducorin refused it.")
			return
		}
		isHook := request.Method == http.MethodPost && request.URL.Path == "/api/hook"
		beforeSetupLocal := IsDirectLocal(request) && !auth.SetupComplete()
		if beforeSetupLocal || !strings.HasPrefix(request.URL.Path, "/api/") || publicAPIPaths[request.URL.Path] || isHook {
			next.ServeHTTP(writer, request)
			return
		}
		if _, ok := auth.currentSession(request); !ok {
			writeError(writer, http.StatusUnauthorized, "Please sign in again.")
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

// SessionCookieName is the login cookie; the preview door keeps it from the dev servers it forwards to.
const SessionCookieName = cookieName

// Messages people may see in the app, shared so the same problem is worded the same everywhere.
const (
	LocalOnlyMessage  = "This can only be done on the computer running Ducorin."
	BadRequestMessage = "Ducorin couldn't read that request. Reload the page and try again."
)

// LoggedIn says whether the request carries a valid login session.
func (auth *Auth) LoggedIn(request *http.Request) bool {
	_, ok := auth.currentSession(request)
	return ok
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

// LoginSessionID returns the id of the visitor's login; ok is false without one (the Mac itself needs none).
func (auth *Auth) LoginSessionID(request *http.Request) (int64, bool) {
	if auth == nil || request == nil {
		return 0, false
	}
	session, ok := auth.currentSession(request)
	return session.ID, ok
}

// DeviceName returns the visitor's login session device name, or "computer" when no login session is present.
func (auth *Auth) DeviceName(request *http.Request) string {
	if auth == nil || request == nil {
		return "computer"
	}
	session, ok := auth.currentSession(request)
	if !ok {
		return "computer"
	}
	return describeDevice(session.UserAgent)
}

// ValidLoginsUsedAfter is the cutoff: a login last used before it has expired.
func (auth *Auth) ValidLoginsUsedAfter() time.Time {
	return auth.now().Add(-sessionIdleLimit)
}
