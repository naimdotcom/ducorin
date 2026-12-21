package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"ducorin/internal/store"
)

const testPassword = "correct horse battery"

// memorySecrets stands in for the Keychain so tests never touch the real one.
type memorySecrets struct{ secret string }

func (secrets *memorySecrets) Load() (string, error)    { return secrets.secret, nil }
func (secrets *memorySecrets) Save(secret string) error { secrets.secret = secret; return nil }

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
	authenticator, err := New(database, &memorySecrets{})
	if err != nil {
		t.Fatal(err)
	}
	app.auth = authenticator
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
	local   bool
	body    string
	origin  string
	cookie  *http.Cookie
	headers map[string]string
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
	for key, value := range options.headers {
		request.Header.Set(key, value)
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
	if response := app.do("GET", "/api/totp/pending.png", requestOptions{local: true}); response.Code != http.StatusOK {
		app.t.Fatalf("totp image: %d", response.Code)
	}
	secret := app.auth.pendingTOTPKey
	body := `{"password":"` + testPassword + `","code":"` + app.code(secret, app.clock) + `"}`
	if response := app.do("POST", "/api/setup", requestOptions{local: true, body: body}); response.Code != http.StatusOK {
		app.t.Fatalf("setup: %d %s", response.Code, response.Body)
	}
	// Move past the step used during setup, so tests start with a fresh code.
	app.clock = app.clock.Add(time.Minute)
	// Most tests check one factor at a time; the two-factor rule has its own tests (factors_test.go).
	if err := app.auth.store.SetSettings(map[string]string{settingLoginFactors: string(LoginEither)}); err != nil {
		app.t.Fatal(err)
	}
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

func (app *testApp) localSession() *http.Cookie {
	app.t.Helper()
	token, err := app.auth.MintOneTimeToken()
	if err != nil {
		app.t.Fatal(err)
	}
	response := app.do("GET", "/api/auth/local?token="+token, requestOptions{local: true})
	if response.Code != http.StatusSeeOther {
		app.t.Fatalf("one-time login: got %d %s", response.Code, response.Body)
	}
	return sessionCookie(app.t, response)
}

func TestLocalRequestsNeedLoginAfterSetup(t *testing.T) {
	app := newTestApp(t)
	if response := app.do("GET", "/api/private", requestOptions{local: true}); response.Code != http.StatusOK {
		t.Fatalf("local request before setup: got %d", response.Code)
	}
	app.completeSetup()
	if response := app.do("GET", "/api/private", requestOptions{local: true}); response.Code != http.StatusUnauthorized {
		t.Fatalf("local request after setup without cookie: got %d", response.Code)
	}
	var status map[string]bool
	statusResp := app.do("GET", "/api/auth/status", requestOptions{local: true})
	json.Unmarshal(statusResp.Body.Bytes(), &status)
	if status["authenticated"] || !status["local"] || !status["setupComplete"] {
		t.Fatalf("unexpected local status without cookie: %+v", status)
	}
	cookie := app.localSession()
	if response := app.do("GET", "/api/private", requestOptions{local: true, cookie: cookie}); response.Code != http.StatusOK {
		t.Fatalf("local request with cookie: got %d", response.Code)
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
	if response := app.do("GET", "/api/totp/pending.png", requestOptions{}); response.Code != http.StatusUnauthorized {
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
	if response := app.do("GET", "/api/totp/pending.png", requestOptions{cookie: cookie}); response.Code != http.StatusForbidden {
		t.Fatalf("logged-in remote setup image: got %d", response.Code)
	}
}

func TestSetupRejectsWrongCodeAndShortPassword(t *testing.T) {
	app := newTestApp(t)
	app.do("GET", "/api/totp/pending.png", requestOptions{local: true})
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

func (app *testApp) changePassword(options requestOptions, method, secret, newPassword string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(changePasswordRequest{Method: method, Secret: secret, NewPassword: newPassword})
	options.body = string(body)
	return app.do("POST", "/api/auth/password", options)
}

func TestPhoneNeedsProofToChangePassword(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()
	cookie := sessionCookie(t, app.login("password", testPassword))

	if response := app.changePassword(requestOptions{cookie: cookie}, "password", "wrong password", "a new password here"); response.Code != http.StatusUnauthorized {
		t.Fatalf("wrong current password: got %d", response.Code)
	}
	if response := app.changePassword(requestOptions{cookie: cookie}, "password", testPassword, "short"); response.Code != http.StatusBadRequest {
		t.Fatalf("short new password: got %d", response.Code)
	}
	if response := app.changePassword(requestOptions{cookie: cookie}, "password", testPassword, "a new password here"); response.Code != http.StatusOK {
		t.Fatalf("right current password: got %d", response.Code)
	}
	if response := app.login("password", testPassword); response.Code != http.StatusUnauthorized {
		t.Fatal("old password must stop working")
	}
	if response := app.login("password", "a new password here"); response.Code != http.StatusOK {
		t.Fatalf("new password: got %d", response.Code)
	}
}

func TestPasswordChangeSignsOutOtherDevices(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()
	phone := sessionCookie(t, app.login("password", testPassword))
	laptop := sessionCookie(t, app.login("password", testPassword))

	app.changePassword(requestOptions{cookie: phone}, "password", testPassword, "a new password here")
	if response := app.do("GET", "/api/private", requestOptions{cookie: phone}); response.Code != http.StatusOK {
		t.Fatalf("device that changed the password stays signed in: got %d", response.Code)
	}
	if response := app.do("GET", "/api/private", requestOptions{cookie: laptop}); response.Code != http.StatusUnauthorized {
		t.Fatalf("other device must be signed out: got %d", response.Code)
	}
}

func TestMacChangesPasswordWithoutProof(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()
	cookie := app.localSession()
	if response := app.changePassword(requestOptions{local: true, cookie: cookie}, "", "", "a new password here"); response.Code != http.StatusOK {
		t.Fatalf("Mac recovery path: got %d", response.Code)
	}
}

func TestPasswordChangeCountsTowardLockout(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()
	cookie := sessionCookie(t, app.login("password", testPassword))
	for attempt := 1; attempt <= maxFailedLogins; attempt++ {
		app.changePassword(requestOptions{cookie: cookie}, "password", "wrong password", "a new password here")
	}
	if response := app.changePassword(requestOptions{cookie: cookie}, "password", testPassword, "a new password here"); response.Code != http.StatusTooManyRequests {
		t.Fatalf("guessing through password change must lock: got %d", response.Code)
	}
}

func TestSignOutOtherDevices(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()
	phone := sessionCookie(t, app.login("password", testPassword))
	laptop := sessionCookie(t, app.login("password", testPassword))

	response := app.do("GET", "/api/auth/sessions", requestOptions{cookie: phone})
	var sessions []sessionView
	json.Unmarshal(response.Body.Bytes(), &sessions)
	// Finishing setup signs this computer in, so it is the third session.
	if len(sessions) != 3 {
		t.Fatalf("expected 3 sessions, got %d", len(sessions))
	}

	app.do("POST", "/api/auth/sessions/revoke-others", requestOptions{cookie: phone, body: `{}`})
	if response := app.do("GET", "/api/private", requestOptions{cookie: phone}); response.Code != http.StatusOK {
		t.Fatalf("asking device stays signed in: got %d", response.Code)
	}
	if response := app.do("GET", "/api/private", requestOptions{cookie: laptop}); response.Code != http.StatusUnauthorized {
		t.Fatalf("other device must be signed out: got %d", response.Code)
	}
}

func TestSignOutOneDevice(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()
	phone := sessionCookie(t, app.login("password", testPassword))
	localCookie := app.localSession()
	sessions, _ := app.auth.store.ActiveLoginSessions(app.clock.Add(-time.Hour))

	var phoneID int64
	for _, s := range sessions {
		if s.IP == "100.64.0.2" {
			phoneID = s.ID
			break
		}
	}
	app.do("DELETE", "/api/auth/sessions/"+strconv.FormatInt(phoneID, 10), requestOptions{local: true, cookie: localCookie})
	if response := app.do("GET", "/api/private", requestOptions{cookie: phone}); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out device: got %d", response.Code)
	}
}

func TestAuthenticatorResetOnlyOnMac(t *testing.T) {
	app := newTestApp(t)
	oldSecret := app.completeSetup()
	cookie := sessionCookie(t, app.login("password", testPassword))
	localCookie := app.localSession()

	if response := app.do("POST", "/api/auth/totp", requestOptions{cookie: cookie, body: `{"code":"123456"}`}); response.Code != http.StatusForbidden {
		t.Fatalf("phone reset: got %d", response.Code)
	}

	app.do("GET", "/api/totp/pending.png", requestOptions{local: true, cookie: localCookie})
	newSecret := app.auth.pendingTOTPKey
	body := `{"code":"` + app.code(newSecret, app.clock) + `"}`
	if response := app.do("POST", "/api/auth/totp", requestOptions{local: true, cookie: localCookie, body: body}); response.Code != http.StatusOK {
		t.Fatalf("Mac reset: got %d %s", response.Code, response.Body)
	}
	app.clock = app.clock.Add(time.Minute)
	if response := app.login("totp", app.code(oldSecret, app.clock)); response.Code != http.StatusUnauthorized {
		t.Fatal("old authenticator must stop working")
	}
	if response := app.login("totp", app.code(newSecret, app.clock)); response.Code != http.StatusOK {
		t.Fatalf("new authenticator: got %d", response.Code)
	}
}

func TestDescribeDevice(t *testing.T) {
	cases := map[string]string{
		"Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36":                       "Chrome on Android",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1": "Safari on iPhone",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36 Edg/131.0":             "Edge on Mac",
		"curl/8.7.1": "Unknown device",
	}
	for userAgent, want := range cases {
		if got := describeDevice(userAgent); got != want {
			t.Errorf("describeDevice(%q) = %q, want %q", userAgent, got, want)
		}
	}
}

func TestAuthenticatorSecretStaysOutOfDatabase(t *testing.T) {
	app := newTestApp(t)
	secret := app.completeSetup()
	if _, found, _ := app.auth.store.Setting("totp_secret"); found {
		t.Fatal("the authenticator secret must live in the secret store, not the database")
	}
	if stored, _ := app.auth.secrets.Load(); stored != secret {
		t.Fatal("the secret store must hold the confirmed secret")
	}
}

func TestProxiedLocalRequestsRefused(t *testing.T) {
	for _, header := range []string{"X-Forwarded-For", "Forwarded", "X-Forwarded-Host"} {
		t.Run(header, func(t *testing.T) {
			app := newTestApp(t)
			headers := map[string]string{header: "203.0.113.5"}

			if response := app.do("GET", "/api/totp/pending.png", requestOptions{local: true, headers: headers}); response.Code != http.StatusUnauthorized {
				t.Fatalf("proxied setup image before setup: got %d", response.Code)
			}
			var status map[string]bool
			statusResp := app.do("GET", "/api/auth/status", requestOptions{local: true, headers: headers})
			json.Unmarshal(statusResp.Body.Bytes(), &status)
			if status["local"] || status["authenticated"] {
				t.Fatalf("proxied status must not be local or authenticated: %+v", status)
			}

			app.completeSetup()
			cookie := app.localSession()
			token, _ := app.auth.MintOneTimeToken()
			if response := app.do("GET", "/api/auth/local?token="+token, requestOptions{local: true, headers: headers}); response.Code != http.StatusForbidden {
				t.Fatalf("proxied one-time link: got %d", response.Code)
			}
			if response := app.do("POST", "/api/auth/totp", requestOptions{local: true, cookie: cookie, headers: headers, body: `{"code":"123456"}`}); response.Code != http.StatusForbidden {
				t.Fatalf("proxied totp reset: got %d", response.Code)
			}
			if response := app.changePassword(requestOptions{local: true, cookie: cookie, headers: headers}, "", "", "a new password here"); response.Code != http.StatusBadRequest {
				t.Fatalf("proxied password change without proof must fail: got %d", response.Code)
			}
		})
	}
}

func TestOneTimeLinkLifecycle(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()

	token, err := app.auth.MintOneTimeToken()
	if err != nil {
		t.Fatal(err)
	}
	if response := app.do("GET", "/api/auth/local?token="+token, requestOptions{}); response.Code != http.StatusForbidden {
		t.Fatalf("remote use must be forbidden without burning token: got %d", response.Code)
	}
	response := app.do("GET", "/api/auth/local?token="+token+"&next=/settings", requestOptions{local: true})
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/settings" {
		t.Fatalf("first use: status=%d location=%q", response.Code, response.Header().Get("Location"))
	}
	cookie := sessionCookie(t, response)
	if resp := app.do("GET", "/api/private", requestOptions{local: true, cookie: cookie}); resp.Code != http.StatusOK {
		t.Fatalf("session from one-time link: got %d", resp.Code)
	}
	if second := app.do("GET", "/api/auth/local?token="+token, requestOptions{local: true}); second.Code != http.StatusUnauthorized {
		t.Fatalf("reused token: got %d", second.Code)
	}

	expiredToken, err := app.auth.MintOneTimeToken()
	if err != nil {
		t.Fatal(err)
	}
	app.clock = app.clock.Add(oneTimeTokenTTL + time.Second)
	if expired := app.do("GET", "/api/auth/local?token="+expiredToken, requestOptions{local: true}); expired.Code != http.StatusUnauthorized {
		t.Fatalf("expired token: got %d", expired.Code)
	}
}

func TestSafeRedirectPath(t *testing.T) {
	cases := map[string]string{
		"":                         "/",
		"/":                        "/",
		"/settings":                "/settings",
		"/p/proj/s/1?foo=bar":      "/p/proj/s/1?foo=bar",
		"https://evil.example":     "/",
		"http://evil.example/path": "/",
		"//evil.example":           "/",
		`/\evil.example`:           "/",
		"javascript:alert(1)":      "/",
		"evil.example":             "/",
		"/settings\r\nEvil: 1":     "/",
	}
	for input, want := range cases {
		if got := SafeRedirectPath(input); got != want {
			t.Errorf("SafeRedirectPath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestOneTimeLinkBypassesLockout(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()

	for attempt := 1; attempt <= maxFailedLogins; attempt++ {
		body, _ := json.Marshal(loginRequest{Method: "password", Secret: "wrong password"})
		app.do("POST", "/api/auth/login", requestOptions{local: true, body: string(body)})
	}
	body, _ := json.Marshal(loginRequest{Method: "password", Secret: testPassword})
	if locked := app.do("POST", "/api/auth/login", requestOptions{local: true, body: string(body)}); locked.Code != http.StatusTooManyRequests {
		t.Fatalf("expected lockout, got %d", locked.Code)
	}

	token, err := app.auth.MintOneTimeToken()
	if err != nil {
		t.Fatal(err)
	}
	response := app.do("GET", "/api/auth/local?token="+token+"&next=/connect", requestOptions{local: true})
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/connect" {
		t.Fatalf("one-time link during lockout: status=%d location=%q", response.Code, response.Header().Get("Location"))
	}
	cookie := sessionCookie(t, response)
	if resp := app.do("GET", "/api/private", requestOptions{local: true, cookie: cookie}); resp.Code != http.StatusOK {
		t.Fatalf("session after lockout bypass: got %d", resp.Code)
	}
}
