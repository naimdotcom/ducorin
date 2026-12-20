package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const passkeyHost = "mac.tail1.ts.net:7878"

func (app *testApp) overHTTPS(method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "https://"+passkeyHost+path, strings.NewReader(body))
	request.RemoteAddr = "100.64.0.2:50000"
	request.Header.Set("Origin", "https://"+passkeyHost)
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	app.handler.ServeHTTP(recorder, request)
	return recorder
}

func TestAddingAPasskeyNeedsHTTPSAndBothFactors(t *testing.T) {
	app := newTestApp(t)
	secret := app.completeSetup()
	app.useBothFactors()
	session := sessionCookie(t, app.loginWith(testPassword, app.code(secret, app.clock)))
	app.clock = app.clock.Add(2 * time.Duration(totpOptions.Period) * time.Second)

	plain := app.do("POST", "/api/auth/passkeys/add/begin", requestOptions{cookie: session, body: `{}`})
	if plain.Code != http.StatusBadRequest || !strings.Contains(plain.Body.String(), "https") {
		t.Fatalf("over the Tailscale IP: got %d %s", plain.Code, plain.Body)
	}
	if response := app.overHTTPS("POST", "/api/auth/passkeys/add/begin", `{"password":"`+testPassword+`"}`, session); response.Code != http.StatusBadRequest {
		t.Fatalf("without a code: got %d %s", response.Code, response.Body)
	}
	if response := app.overHTTPS("POST", "/api/auth/passkeys/add/begin", `{}`); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: got %d", response.Code)
	}

	body, _ := json.Marshal(addPasskeyRequest{Name: "Pixel", Password: testPassword, Code: app.code(secret, app.clock)})
	response := app.overHTTPS("POST", "/api/auth/passkeys/add/begin", string(body), session)
	if response.Code != http.StatusOK {
		t.Fatalf("with both factors: got %d %s", response.Code, response.Body)
	}
	var options struct {
		PublicKey struct {
			Challenge    string `json:"challenge"`
			RelyingParty struct {
				ID string `json:"id"`
			} `json:"rp"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &options); err != nil || options.PublicKey.Challenge == "" || options.PublicKey.RelyingParty.ID != "mac.tail1.ts.net" {
		t.Fatalf("options %s (%v)", response.Body, err)
	}
	var ceremony *http.Cookie
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == ceremonyCookieName {
			ceremony = cookie
		}
	}
	if ceremony == nil || !ceremony.HttpOnly || !ceremony.Secure {
		t.Fatalf("ceremony cookie %+v", ceremony)
	}
	// A made-up answer is refused, and the challenge can't be tried twice.
	if response := app.overHTTPS("POST", "/api/auth/passkeys/add/finish", `{"id":"x"}`, session, ceremony); response.Code != http.StatusBadRequest {
		t.Fatalf("fake answer: got %d", response.Code)
	}
	if response := app.overHTTPS("POST", "/api/auth/passkeys/add/finish", `{"id":"x"}`, session, ceremony); !strings.Contains(response.Body.String(), "expired") {
		t.Fatalf("second try: got %d %s", response.Code, response.Body)
	}
}

func TestPasskeySignInNeedsAPasskey(t *testing.T) {
	app := newTestApp(t)
	app.completeSetup()
	response := app.overHTTPS("POST", "/api/auth/passkeys/login/begin", `{}`)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "No passkey") {
		t.Fatalf("got %d %s", response.Code, response.Body)
	}
	if response := app.overHTTPS("POST", "/api/auth/passkeys/login/finish", `{}`); response.Code != http.StatusBadRequest {
		t.Fatalf("finish without begin: got %d", response.Code)
	}
}
