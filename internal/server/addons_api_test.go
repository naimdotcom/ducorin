package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"ducorin/internal/agent"
	"ducorin/internal/store"
)

const testAddonManifest = `{
	"format": 1,
	"id": "opencode",
	"name": "OpenCode",
	"protocol": "acp",
	"command": {
		"name": "opencode",
		"args": ["acp"],
		"installHelp": "https://opencode.ai/docs"
	},
	"features": {
		"chat": {"streaming": true},
		"models": {"from": "agent"}
	},
	"notes": "Log in first."
}`

func newTestAddonsMux(t *testing.T, changedCount *int) *http.ServeMux {
	t.Helper()
	database, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	catalog := agent.NewCatalog(database)
	mux := http.NewServeMux()
	(&addonsAPI{
		catalog: catalog,
		program: func(manifest agent.Manifest) (string, error) {
			if manifest.Command.Name == "opencode" {
				return "/usr/local/bin/opencode", nil
			}
			return "", errors.New("not found")
		},
		changed: func() {
			if changedCount != nil {
				*changedCount++
			}
		},
	}).register(mux)
	return mux
}

func newLocalRequest(method, target string, body []byte) *http.Request {
	request := httptest.NewRequest(method, target, bytes.NewReader(body))
	request.RemoteAddr = "127.0.0.1:12345"
	return request
}

func TestAddonsAPIRefusesNonLocalOnAllRoutes(t *testing.T) {
	mux := newTestAddonsMux(t, nil)

	routes := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodGet, path: "/api/addons"},
		{method: http.MethodPost, path: "/api/addons/check", body: `{"manifest":"{}"}`},
		{method: http.MethodPost, path: "/api/addons", body: `{"manifest":"{}"}`},
		{method: http.MethodPut, path: "/api/addons/codex", body: `{"enabled":false}`},
		{method: http.MethodDelete, path: "/api/addons/codex"},
		{method: http.MethodPost, path: "/api/addons/codex/restore"},
		{method: http.MethodGet, path: "/api/addons/prompt"},
	}

	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			request := httptest.NewRequest(route.method, route.path, bytes.NewBufferString(route.body))
			request.RemoteAddr = "100.64.0.2:44321"
			recorder := httptest.NewRecorder()
			mux.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403; body = %s", recorder.Code, recorder.Body.String())
			}

			proxied := newLocalRequest(route.method, route.path, []byte(route.body))
			proxied.Header.Set("X-Forwarded-For", "100.64.0.2")
			proxiedRecorder := httptest.NewRecorder()
			mux.ServeHTTP(proxiedRecorder, proxied)
			if proxiedRecorder.Code != http.StatusForbidden {
				t.Fatalf("proxied status = %d, want 403", proxiedRecorder.Code)
			}
		})
	}
}

func TestAddonsAPILifecycle(t *testing.T) {
	var changed int
	mux := newTestAddonsMux(t, &changed)

	// List built-ins.
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, newLocalRequest(http.MethodGet, "/api/addons", nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /api/addons = %d", listRec.Code)
	}
	var list []addonResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("len(list) = %d, want 3", len(list))
	}

	// Bad manifest returns 400.
	badBody, _ := json.Marshal(addonManifestRequest{Manifest: `{"format":2}`})
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, newLocalRequest(http.MethodPost, "/api/addons/check", badBody))
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/addons/check bad = %d, want 400", badRec.Code)
	}

	// Check valid manifest returns 200 without mutating.
	addBody, _ := json.Marshal(addonManifestRequest{Manifest: testAddonManifest})
	checkRec := httptest.NewRecorder()
	mux.ServeHTTP(checkRec, newLocalRequest(http.MethodPost, "/api/addons/check", addBody))
	if checkRec.Code != http.StatusOK {
		t.Fatalf("POST /api/addons/check = %d, body = %s", checkRec.Code, checkRec.Body.String())
	}
	var checked addonResponse
	if err := json.Unmarshal(checkRec.Body.Bytes(), &checked); err != nil {
		t.Fatal(err)
	}
	if checked.ID != "opencode" || !checked.Installed || checked.ProgramPath != "/usr/local/bin/opencode" || checked.CommandLine != "opencode acp" {
		t.Fatalf("unexpected check response: %+v", checked)
	}
	if changed != 0 {
		t.Fatalf("changed = %d after check, want 0", changed)
	}

	// Add valid manifest.
	addRec := httptest.NewRecorder()
	mux.ServeHTTP(addRec, newLocalRequest(http.MethodPost, "/api/addons", addBody))
	if addRec.Code != http.StatusOK {
		t.Fatalf("POST /api/addons = %d, body = %s", addRec.Code, addRec.Body.String())
	}
	if changed != 1 {
		t.Fatalf("changed = %d after add, want 1", changed)
	}

	// Duplicate add returns 409.
	dupRec := httptest.NewRecorder()
	mux.ServeHTTP(dupRec, newLocalRequest(http.MethodPost, "/api/addons", addBody))
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("duplicate POST /api/addons = %d, want 409", dupRec.Code)
	}

	// Remove and restore a built-in.
	removeRec := httptest.NewRecorder()
	mux.ServeHTTP(removeRec, newLocalRequest(http.MethodDelete, "/api/addons/codex", nil))
	if removeRec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/addons/codex = %d, body = %s", removeRec.Code, removeRec.Body.String())
	}
	restoreRec := httptest.NewRecorder()
	mux.ServeHTTP(restoreRec, newLocalRequest(http.MethodPost, "/api/addons/codex/restore", nil))
	if restoreRec.Code != http.StatusOK {
		t.Fatalf("POST /api/addons/codex/restore = %d, body = %s", restoreRec.Code, restoreRec.Body.String())
	}
	if changed != 3 {
		t.Fatalf("changed = %d after remove+restore, want 3", changed)
	}

	// Missing add-on returns 404.
	missingRec := httptest.NewRecorder()
	mux.ServeHTTP(missingRec, newLocalRequest(http.MethodDelete, "/api/addons/missing", nil))
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("DELETE missing = %d, want 404", missingRec.Code)
	}

	// Prompt endpoint returns prompt text.
	promptRec := httptest.NewRecorder()
	mux.ServeHTTP(promptRec, newLocalRequest(http.MethodGet, "/api/addons/prompt", nil))
	if promptRec.Code != http.StatusOK {
		t.Fatalf("GET /api/addons/prompt = %d", promptRec.Code)
	}
	var promptResp map[string]string
	if err := json.Unmarshal(promptRec.Body.Bytes(), &promptResp); err != nil {
		t.Fatal(err)
	}
	if promptResp["prompt"] == "" {
		t.Fatal("GET /api/addons/prompt returned empty prompt")
	}
}
