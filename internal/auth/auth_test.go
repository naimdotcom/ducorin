package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"tether/internal/store"
)

const testPassword = "correct horse battery"

type testApp struct {
	t       *testing.T
	auth    *Auth
	handler http.Handler
	clock   time.Time
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	database, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	app := &testApp{t: t, clock: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)}
	app.auth = New(database)
	app.auth.now = func() time.Time { return app.clock }

	mux := http.NewServeMux()
	app.auth.RegisterRoutes(mux)
	mux.HandleFunc("GET /api/private", func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
	})
	app.handler = app.auth.Middleware(mux)
	return app
}

type requestOptions struct {
	local  bool
	body   string
	origin string
	cookie *http.Cookie
}

func (app *testApp) do(method, path string, options requestOptions) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(options.body))
	request.Host = "100.64.0.1:7878"
	request.RemoteAddr = "100.64.0.2:50000"
	if options.local {
		request.Host = "127.0.0.1:7878"
		request.RemoteAddr = "127.0.0.1:50000"
	}
	if options.origin != "" {
		request.Header.Set("Origin", options.origin)
	}
	if options.cookie != nil {
		request.AddCookie(options.cookie)
	}
	recorder := httptest.NewRecorder()
	app.handler.ServeHTTP(recorder, request)
	return recorder
}

func (app *testApp) code(secret string, at time.Time) string {
	code, err := totp.GenerateCodeCustom(secret, at, totpOptions)
	if err != nil {
		app.t.Fatal(err)
	}
	return code
}

// completeSetup runs first-run setup from the Mac and returns the authenticator secret.
func (app *testApp) completeSetup() string {
	app.t.Helper()
	if response := app.do("GET", "/api/setup/totp.png", requestOptions{local: true}); response.Code != http.StatusOK {
		app.t.Fatalf("totp image: %d", response.Code)
	}
	secret := app.auth.pendingTOTPKey
	body := `{"password":"` + testPassword + `","code":"` + app.code(secret, app.clock) + `"}`
	if response := app.do("POST", "/api/setup", requestOptions{local: true, body: body}); response.Code != http.StatusOK {
		app.t.Fatalf("setup: %d %s", response.Code, response.Body)
	}
	// Move past the step used during setup, so tests start with a fresh code.
	app.clock = app.clock.Add(time.Minute)
	return secret
}

func (app *testApp) login(method, secret string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(loginRequest{Method: method, Secret: secret})
	return app.do("POST", "/api/auth/login", requestOptions{body: string(body)})
}

func sessionCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == cookieName && cookie.Value != "" {
			return cookie
		}
	}
	t.Fatalf("no session cookie in response (status %d: %s)", response.Code, response.Body)
	return nil
}

func TestLocalRequestsNeedNoLogin(t *testing.T) {
	app := newTestApp(t)
	if response := app.do("GET", "/api/private", requestOptions{local: true}); response.Code != http.StatusOK {
		t.Fatalf("local request: got %d", response.Code)
	}
}

func TestRemoteRequestsNeedLogin(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()
	if response := app.do("GET", "/api/private", requestOptions{}); response.Code != http.StatusUnauthorized {
		t.Fatalf("remote without cookie: got %d", response.Code)
	}
	if response := app.do("GET", "/api/auth/status", requestOptions{}); response.Code != http.StatusOK {
		t.Fatalf("status must stay public: got %d", response.Code)
	}
}

func TestSetupOnlyFromThisComputer(t *testing.T) {
	app := newTestApp(t)
	if response := app.do("GET", "/api/setup/totp.png", requestOptions{}); response.Code != http.StatusUnauthorized {
		t.Fatalf("remote setup image: got %d", response.Code)
	}
	if response := app.do("POST", "/api/setup", requestOptions{body: `{}`}); response.Code != http.StatusUnauthorized {
		t.Fatalf("remote setup: got %d", response.Code)
	}
	if response := app.login("password", testPassword); response.Code != http.StatusConflict {
		t.Fatalf("login before setup: got %d", response.Code)
	}
}

func TestLoggedInPhoneCannotRunSetup(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()
	cookie := sessionCookie(t, app.login("password", testPassword))
	if response := app.do("GET", "/api/setup/totp.png", requestOptions{cookie: cookie}); response.Code != http.StatusForbidden {
		t.Fatalf("logged-in remote setup image: got %d", response.Code)
	}
}

func TestSetupRejectsWrongCodeAndShortPassword(t *testing.T) {
	app := newTestApp(t)
	app.do("GET", "/api/setup/totp.png", requestOptions{local: true})
	secret := app.auth.pendingTOTPKey

	short := `{"password":"short","code":"` + app.code(secret, app.clock) + `"}`
	if response := app.do("POST", "/api/setup", requestOptions{local: true, body: short}); response.Code != http.StatusBadRequest {
		t.Fatalf("short password: got %d", response.Code)
	}
	wrongCode := `{"password":"` + testPassword + `","code":"000000"}`
	if response := app.do("POST", "/api/setup", requestOptions{local: true, body: wrongCode}); response.Code != http.StatusBadRequest {
		t.Fatalf("wrong code: got %d", response.Code)
	}
	if app.auth.SetupComplete() {
		t.Fatal("setup must not complete after rejected attempts")
	}
}

func TestPasswordLoginGivesWorkingSession(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()

	if response := app.login("password", "wrong password"); response.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password: got %d", response.Code)
	}
	response := app.login("password", testPassword)
	if response.Code != http.StatusOK {
		t.Fatalf("right password: got %d", response.Code)
	}
	cookie := sessionCookie(t, response)
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("session cookie must be HttpOnly and SameSite=Lax")
	}
	if response := app.do("GET", "/api/private", requestOptions{cookie: cookie}); response.Code != http.StatusOK {
		t.Fatalf("with cookie: got %d", response.Code)
	}
}

func TestAuthenticatorCodeWorksOnce(t *testing.T) {
	app := newTestApp(t)
	secret := app.completeSetup()
	code := app.code(secret, app.clock)

	if response := app.login("totp", code); response.Code != http.StatusOK {
		t.Fatalf("fresh code: got %d %s", response.Code, response.Body)
	}
	if response := app.login("totp", code); response.Code != http.StatusUnauthorized {
		t.Fatalf("reused code: got %d", response.Code)
	}
	app.clock = app.clock.Add(30 * time.Second)
	if response := app.login("totp", app.code(secret, app.clock)); response.Code != http.StatusOK {
		t.Fatalf("next code: got %d", response.Code)
	}
}

func TestLockoutAfterRepeatedFailures(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()

	for attempt := 1; attempt <= maxFailedLogins; attempt++ {
		if response := app.login("password", "wrong password"); response.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: got %d", attempt, response.Code)
		}
	}
	if response := app.login("password", testPassword); response.Code != http.StatusTooManyRequests {
		t.Fatalf("right password while locked: got %d", response.Code)
	}
	app.clock = app.clock.Add(lockoutDuration + time.Second)
	if response := app.login("password", testPassword); response.Code != http.StatusOK {
		t.Fatalf("after lockout: got %d", response.Code)
	}
}

func TestOldFailuresAreForgotten(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()

	for attempt := 1; attempt < maxFailedLogins; attempt++ {
		app.login("password", "wrong password")
	}
	app.clock = app.clock.Add(lockoutDuration + time.Second)
	app.login("password", "wrong password")
	if response := app.login("password", testPassword); response.Code != http.StatusOK {
		t.Fatalf("stale failures must not lock: got %d", response.Code)
	}
}

func TestLogoutEndsSession(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()
	cookie := sessionCookie(t, app.login("password", testPassword))

	app.do("POST", "/api/auth/logout", requestOptions{cookie: cookie, body: `{}`})
	if response := app.do("GET", "/api/private", requestOptions{cookie: cookie}); response.Code != http.StatusUnauthorized {
		t.Fatalf("after logout: got %d", response.Code)
	}
}

func TestIdleSessionExpires(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()
	cookie := sessionCookie(t, app.login("password", testPassword))

	app.clock = app.clock.Add(sessionIdleLimit + time.Minute)
	if response := app.do("GET", "/api/private", requestOptions{cookie: cookie}); response.Code != http.StatusUnauthorized {
		t.Fatalf("idle session: got %d", response.Code)
	}
}

func TestCrossSiteChangesAreRefused(t *testing.T) {
	app := newTestApp(t)
	evil := requestOptions{local: true, body: `{}`, origin: "https://evil.example"}
	if response := app.do("POST", "/api/setup", evil); response.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST from a website on the Mac: got %d", response.Code)
	}
	same := requestOptions{local: true, body: `{}`, origin: "http://127.0.0.1:7878"}
	if response := app.do("POST", "/api/setup", same); response.Code == http.StatusForbidden {
		t.Fatal("same-origin POST must pass the origin check")
	}
}

func TestPasswordHashRoundTrip(t *testing.T) {
	hash, err := hashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	if !verifyPassword(testPassword, hash) || verifyPassword("other password", hash) {
		t.Fatal("password verification is wrong")
	}
}
