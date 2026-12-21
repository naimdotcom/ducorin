package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"ducorin/internal/auth"
	"ducorin/internal/hooks"
	"ducorin/internal/network"
	"ducorin/internal/notify"
	"ducorin/internal/secrets"
	"ducorin/internal/server"
	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

func TestNormalModeRequiresLoginAfterSetup(t *testing.T) {
	dir := t.TempDir()
	database, err := store.Open(filepath.Join(dir, "ducorin.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer database.Close()

	secretStore, err := secrets.New(database)
	if err != nil {
		t.Fatalf("secrets.New: %v", err)
	}
	if err := secretStore.Save("JBSWY3DPEHPK3PXP"); err != nil {
		t.Fatalf("secretStore.Save: %v", err)
	}
	if err := database.SetSettings(map[string]string{"password_hash": "hash-value"}); err != nil {
		t.Fatalf("SetSettings: %v", err)
	}

	authenticator, err := auth.New(database, secretStore)
	if err != nil {
		t.Fatalf("auth.New: %v", err)
	}
	if !authenticator.SetupComplete() {
		t.Fatal("expected SetupComplete() to be true")
	}

	sessionsRoot := filepath.Join(dir, "projects")
	library := sessions.NewLibrary(sessionsRoot)
	notifier, err := notify.New(database, authenticator.ValidLoginsUsedAfter)
	if err != nil {
		t.Fatalf("notify.New: %v", err)
	}
	hub := hooks.NewHub(library, notifier)

	ui := fstest.MapFS{"index.html": {Data: []byte("ok")}}
	srv := server.New(ui, 7878, server.Services{
		Auth:         authenticator,
		Store:        database,
		Library:      library,
		Hub:          hub,
		Notifier:     notifier,
		Certificates: network.NewCertificates(dir),
	})

	// Unauthenticated loopback request to a protected API must be rejected.
	req := httptest.NewRequest(http.MethodGet, "/api/projects", nil)
	req.Host = "127.0.0.1:7878"
	req.RemoteAddr = "127.0.0.1:45678"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/projects without session = %d, want 401", rec.Code)
	}

	// /api/auth/status must report unauthenticated.
	statusReq := httptest.NewRequest(http.MethodGet, "/api/auth/status", nil)
	statusReq.Host = "127.0.0.1:7878"
	statusReq.RemoteAddr = "127.0.0.1:45678"
	statusRec := httptest.NewRecorder()
	srv.ServeHTTP(statusRec, statusReq)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("GET /api/auth/status = %d, want 200", statusRec.Code)
	}
	var status struct {
		Authenticated bool `json:"authenticated"`
		SetupComplete bool `json:"setupComplete"`
	}
	if err := json.Unmarshal(statusRec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.Authenticated {
		t.Fatal("normal mode must not be authenticated without a session")
	}
	if !status.SetupComplete {
		t.Fatal("expected setupComplete to be true")
	}

	// Demo reset endpoint must not exist in normal mode.
	resetReq := httptest.NewRequest(http.MethodPost, "/api/demo/reset", nil)
	resetReq.Host = "127.0.0.1:7878"
	resetReq.RemoteAddr = "127.0.0.1:45678"
	resetRec := httptest.NewRecorder()
	srv.ServeHTTP(resetRec, resetReq)
	if resetRec.Code != http.StatusUnauthorized {
		t.Fatalf("POST /api/demo/reset in normal mode = %d, want 401", resetRec.Code)
	}
}
