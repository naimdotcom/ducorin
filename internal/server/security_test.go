package server

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"ducorin/internal/auth"
	"ducorin/internal/hooks"
	"ducorin/internal/network"
	"ducorin/internal/notify"
	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

type stubSecrets struct{ secret string }

func (s *stubSecrets) Load() (string, error)    { return s.secret, nil }
func (s *stubSecrets) Save(secret string) error { s.secret = secret; return nil }

func newTestServer(t *testing.T, setupComplete bool) (*Server, *auth.Auth) {
	t.Helper()
	dir := t.TempDir()
	database, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	secrets := &stubSecrets{}
	if setupComplete {
		secrets.secret = "JBSWY3DPEHPK3PXP"
		if err := database.SetSettings(map[string]string{"password_hash": "stub"}); err != nil {
			t.Fatal(err)
		}
	}
	authenticator, err := auth.New(database, secrets)
	if err != nil {
		t.Fatal(err)
	}
	library := sessions.NewLibrary(filepath.Join(dir, "projects"))
	notifier, err := notify.New(database, authenticator.ValidLoginsUsedAfter)
	if err != nil {
		t.Fatal(err)
	}
	hub := hooks.NewHub(library, notifier)
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<html></html>")}}
	srv := New(fs.FS(ui), 7878, Services{
		Auth:               authenticator,
		Library:            library,
		Hub:                hub,
		Notifier:           notifier,
		Certificates:       network.NewCertificates(dir),
		ClaudeSettingsPath: filepath.Join(dir, "settings.json"),
	})
	return srv, authenticator
}

func TestHookEndpointSecurity(t *testing.T) {
	srv, _ := newTestServer(t, true)

	doHook := func(remoteAddr, origin string, headers map[string]string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/hook", strings.NewReader(`{"hook_event_name":"Stop"}`))
		req.Host = "127.0.0.1:7878"
		req.RemoteAddr = remoteAddr
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		srv.handler.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := doHook("127.0.0.1:50000", "", nil); code != http.StatusOK {
		t.Fatalf("direct local hook without cookie: got %d, want 200", code)
	}
	if code := doHook("100.64.0.2:50000", "", nil); code != http.StatusForbidden {
		t.Fatalf("remote hook: got %d, want 403", code)
	}
	for _, header := range []string{"X-Forwarded-For", "Forwarded", "X-Forwarded-Host"} {
		if code := doHook("127.0.0.1:50000", "", map[string]string{header: "1.2.3.4"}); code != http.StatusForbidden {
			t.Fatalf("proxied hook (%s): got %d, want 403", header, code)
		}
	}
	if code := doHook("127.0.0.1:50000", "http://127.0.0.1:7878", nil); code != http.StatusForbidden {
		t.Fatalf("same-origin browser hook: got %d, want 403", code)
	}
	if code := doHook("127.0.0.1:50000", "https://evil.example", nil); code != http.StatusForbidden {
		t.Fatalf("cross-origin browser hook: got %d, want 403", code)
	}
}

func TestLocalOnlyEndpointsRequireSessionAndRejectProxy(t *testing.T) {
	srv, authenticator := newTestServer(t, true)

	doReq := func(method, target string, cookie *http.Cookie, headers map[string]string) int {
		req := httptest.NewRequest(method, target, strings.NewReader(`{}`))
		req.Host = "127.0.0.1:7878"
		req.RemoteAddr = "127.0.0.1:50000"
		if cookie != nil {
			req.AddCookie(cookie)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		srv.handler.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := doReq(http.MethodGet, "/api/connect", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("connect without session: got %d, want 401", code)
	}
	if code := doReq(http.MethodPost, "/api/claude-connection", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("claude-connection without session: got %d, want 401", code)
	}

	token, err := authenticator.MintOneTimeToken()
	if err != nil {
		t.Fatal(err)
	}
	loginReq := httptest.NewRequest(http.MethodGet, "/api/auth/local?token="+token, nil)
	loginReq.Host = "127.0.0.1:7878"
	loginReq.RemoteAddr = "127.0.0.1:50000"
	loginRec := httptest.NewRecorder()
	srv.handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusSeeOther {
		t.Fatalf("one-time login: got %d", loginRec.Code)
	}
	var cookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "ducorin_session" {
			cookie = c
			break
		}
	}
	if cookie == nil {
		t.Fatal("missing session cookie from one-time login")
	}

	if code := doReq(http.MethodGet, "/api/connect", cookie, nil); code != http.StatusOK {
		t.Fatalf("connect with session: got %d, want 200", code)
	}
	if code := doReq(http.MethodGet, "/api/connect", cookie, map[string]string{"X-Forwarded-For": "1.2.3.4"}); code != http.StatusForbidden {
		t.Fatalf("proxied connect with session: got %d, want 403", code)
	}
	if code := doReq(http.MethodPost, "/api/claude-connection", cookie, map[string]string{"Forwarded": "for=1.2.3.4"}); code != http.StatusForbidden {
		t.Fatalf("proxied claude-connection with session: got %d, want 403", code)
	}
}
