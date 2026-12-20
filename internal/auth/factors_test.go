package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (app *testApp) loginWith(password, code string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(loginRequest{Password: password, Code: code})
	return app.do("POST", "/api/auth/login", requestOptions{body: string(body)})
}

func (app *testApp) useBothFactors() {
	app.t.Helper()
	if err := app.auth.store.SetSettings(map[string]string{settingLoginFactors: ""}); err != nil {
		app.t.Fatal(err)
	}
}

func TestBothFactorsIsTheDefault(t *testing.T) {
	app := newTestApp(t)
	if got := app.auth.loginFactors(); got != LoginBoth {
		t.Fatalf("default factors = %q", got)
	}
}

func TestBothFactorsNeedsPasswordAndCode(t *testing.T) {
	app := newTestApp(t)
	secret := app.completeSetup()
	app.useBothFactors()

	if response := app.loginWith(testPassword, ""); response.Code != http.StatusBadRequest {
		t.Fatalf("password alone: got %d", response.Code)
	}
	if response := app.login("password", testPassword); response.Code != http.StatusBadRequest {
		t.Fatalf("old one-factor body: got %d", response.Code)
	}
	if response := app.loginWith("", app.code(secret, app.clock)); response.Code != http.StatusBadRequest {
		t.Fatalf("code alone: got %d", response.Code)
	}
	response := app.loginWith("wrong password", app.code(secret, app.clock))
	if response.Code != http.StatusUnauthorized || strings.Contains(response.Body.String(), "password\"") {
		t.Fatalf("wrong password: got %d %s", response.Code, response.Body)
	}
	// The wrong password did not use up the code, so the same code still works with the right one.
	cookie := sessionCookie(t, app.loginWith(testPassword, app.code(secret, app.clock)))
	if response := app.do("GET", "/api/private", requestOptions{cookie: cookie}); response.Code != http.StatusOK {
		t.Fatalf("session after both factors: got %d", response.Code)
	}
}

func TestBothFactorsFailureCountsOnce(t *testing.T) {
	app := newTestApp(t)
	secret := app.completeSetup()
	app.useBothFactors()
	for attempt := 1; attempt < maxFailedLogins; attempt++ {
		app.clock = app.clock.Add(time.Second)
		app.loginWith(testPassword, "000000")
	}
	if app.auth.failedLogins != maxFailedLogins-1 {
		t.Fatalf("failed logins = %d, want %d", app.auth.failedLogins, maxFailedLogins-1)
	}
	app.clock = app.clock.Add(time.Minute)
	if response := app.loginWith(testPassword, app.code(secret, app.clock)); response.Code != http.StatusOK {
		t.Fatalf("right factors before lockout: got %d %s", response.Code, response.Body)
	}
}

func TestEitherFactorLogsInWithOne(t *testing.T) {
	app := newTestApp(t)
	secret := app.completeSetup()
	if response := app.loginWith(testPassword, ""); response.Code != http.StatusOK {
		t.Fatalf("password alone: got %d", response.Code)
	}
	if response := app.loginWith("", app.code(secret, app.clock)); response.Code != http.StatusOK {
		t.Fatalf("code alone: got %d", response.Code)
	}
}

func TestChangingLoginFactorsFromAnotherDeviceNeedsBoth(t *testing.T) {
	app := newTestApp(t)
	secret := app.completeSetup()
	phone := sessionCookie(t, app.loginWith(testPassword, ""))

	if response := app.do("PUT", "/api/auth/login-factors", requestOptions{cookie: phone, body: `{"factors":"both","password":"` + testPassword + `"}`}); response.Code != http.StatusBadRequest {
		t.Fatalf("password only from phone: got %d", response.Code)
	}
	body := `{"factors":"both","password":"` + testPassword + `","code":"` + app.code(secret, app.clock) + `"}`
	if response := app.do("PUT", "/api/auth/login-factors", requestOptions{cookie: phone, body: body}); response.Code != http.StatusOK {
		t.Fatalf("both from phone: got %d %s", response.Code, response.Body)
	}
	if app.auth.loginFactors() != LoginBoth {
		t.Fatal("setting not saved")
	}
	// The phone stays signed in after the change.
	if response := app.do("GET", "/api/private", requestOptions{cookie: phone}); response.Code != http.StatusOK {
		t.Fatalf("phone after change: got %d", response.Code)
	}

	mac := app.localSession()
	if response := app.do("PUT", "/api/auth/login-factors", requestOptions{local: true, cookie: mac, body: `{"factors":"either"}`}); response.Code != http.StatusOK {
		t.Fatalf("from the Mac: got %d %s", response.Code, response.Body)
	}
	if response := app.do("PUT", "/api/auth/login-factors", requestOptions{local: true, cookie: mac, body: `{"factors":"none"}`}); response.Code != http.StatusBadRequest {
		t.Fatalf("unknown value: got %d", response.Code)
	}
}
