package demo

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"testing/fstest"

	"ducorin/internal/hooks"
	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

func testUI() fstest.MapFS {
	return fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html><html><body>demo</body></html>")},
	}
}

func doJSONRequest(t *testing.T, handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Host = "127.0.0.1:7879"
	req.RemoteAddr = "127.0.0.1:54321"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestDemoEnvironmentAndReset(t *testing.T) {
	env, err := NewEnvironment(testUI(), DefaultPort)
	if err != nil {
		t.Fatalf("NewEnvironment: %v", err)
	}
	tempDir := env.TempDir
	defer func() {
		env.Close()
		if _, err := os.Stat(tempDir); !os.IsNotExist(err) {
			t.Fatalf("expected temp dir %s to be removed on Close", tempDir)
		}
	}()

	if got := env.Server.PhoneURL(); got != "" {
		t.Fatalf("expected empty PhoneURL in demo mode, got %q", got)
	}

	// Auth status is pre-authenticated without setup/login.
	authRec := doJSONRequest(t, env.Server, http.MethodGet, "/api/auth/status", nil)
	if authRec.Code != http.StatusOK {
		t.Fatalf("GET /api/auth/status = %d, want 200", authRec.Code)
	}
	var authStatus map[string]bool
	if err := json.Unmarshal(authRec.Body.Bytes(), &authStatus); err != nil {
		t.Fatalf("decode auth status: %v", err)
	}
	if !authStatus["authenticated"] || !authStatus["setupComplete"] || !authStatus["local"] {
		t.Fatalf("unexpected demo auth status: %+v", authStatus)
	}

	// Projects, history, prompts, usage, and git endpoints all return seeded demo data.
	projRec := doJSONRequest(t, env.Server, http.MethodGet, "/api/projects", nil)
	if projRec.Code != http.StatusOK {
		t.Fatalf("GET /api/projects = %d, want 200", projRec.Code)
	}
	var projects []sessions.Project
	if err := json.Unmarshal(projRec.Body.Bytes(), &projects); err != nil {
		t.Fatalf("decode projects: %v", err)
	}
	if len(projects) != 3 {
		t.Fatalf("got %d projects, want 3", len(projects))
	}

	histRec := doJSONRequest(t, env.Server, http.MethodGet, "/api/history", nil)
	if histRec.Code != http.StatusOK {
		t.Fatalf("GET /api/history = %d, want 200", histRec.Code)
	}
	var history []store.ApprovalHistoryEntry
	if err := json.Unmarshal(histRec.Body.Bytes(), &history); err != nil || len(history) == 0 {
		t.Fatalf("expected seeded approval history, err=%v len=%d", err, len(history))
	}

	promptsRec := doJSONRequest(t, env.Server, http.MethodGet, "/api/prompts", nil)
	if promptsRec.Code != http.StatusOK {
		t.Fatalf("GET /api/prompts = %d, want 200", promptsRec.Code)
	}
	var prompts []store.SavedPrompt
	if err := json.Unmarshal(promptsRec.Body.Bytes(), &prompts); err != nil || len(prompts) == 0 {
		t.Fatalf("expected seeded saved prompts, err=%v len=%d", err, len(prompts))
	}

	usageRec := doJSONRequest(t, env.Server, http.MethodGet, "/api/usage", nil)
	if usageRec.Code != http.StatusOK {
		t.Fatalf("GET /api/usage = %d, want 200", usageRec.Code)
	}
	var usage struct {
		Last30Days sessions.UsageTotals `json:"last30Days"`
	}
	if err := json.Unmarshal(usageRec.Body.Bytes(), &usage); err != nil || usage.Last30Days.TotalTokens == 0 {
		t.Fatalf("expected non-zero 30-day usage, err=%v total=%d", err, usage.Last30Days.TotalTokens)
	}

	gitRec := doJSONRequest(t, env.Server, http.MethodGet, "/api/projects/"+weatherProjectID+"/git/status", nil)
	if gitRec.Code != http.StatusOK {
		t.Fatalf("GET git status = %d, want 200", gitRec.Code)
	}

	// Pending permission exists, can be answered, and /api/demo/reset restores it.
	attRec := doJSONRequest(t, env.Server, http.MethodGet, "/api/attention", nil)
	var snap hooks.Snapshot
	if err := json.Unmarshal(attRec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("decode attention: %v", err)
	}
	if len(snap.Permissions) != 1 {
		t.Fatalf("got %d pending permissions, want 1", len(snap.Permissions))
	}
	permID := snap.Permissions[0].ID

	ansRec := doJSONRequest(t, env.Server, http.MethodPost, "/api/permissions/"+permID, map[string]string{"choice": "allow"})
	if ansRec.Code != http.StatusOK {
		t.Fatalf("POST /api/permissions/%s = %d, want 200 (%s)", permID, ansRec.Code, ansRec.Body.String())
	}

	resetRec := doJSONRequest(t, env.Server, http.MethodPost, "/api/demo/reset", map[string]any{})
	if resetRec.Code != http.StatusOK {
		t.Fatalf("POST /api/demo/reset = %d, want 200", resetRec.Code)
	}

	attAfter := doJSONRequest(t, env.Server, http.MethodGet, "/api/attention", nil)
	var snapAfter hooks.Snapshot
	if err := json.Unmarshal(attAfter.Body.Bytes(), &snapAfter); err != nil {
		t.Fatalf("decode attention after reset: %v", err)
	}
	if len(snapAfter.Permissions) != 1 {
		t.Fatalf("after reset got %d pending permissions, want 1", len(snapAfter.Permissions))
	}
}
