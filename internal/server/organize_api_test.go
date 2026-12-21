package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

func TestOrganizeAndSearchEndpoints(t *testing.T) {
	dir := t.TempDir()
	database, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	projectsRoot := filepath.Join(dir, "projects")
	projectDir := filepath.Join(projectsRoot, "-Users-me-demo")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","cwd":"/Users/me/demo","message":{"content":"Deploy the billing service"}}` + "\n"
	if err := os.WriteFile(filepath.Join(projectDir, "s1.jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}

	library := sessions.NewLibrary(projectsRoot)
	library.SetStore(database)

	mux := http.NewServeMux()
	(&sessionsAPI{library: library}).register(mux)
	(&organizeAPI{library: library}).register(mux)

	body := bytes.NewBufferString(`{"title":"Billing Deploy","pinned":true,"archived":true}`)
	req := httptest.NewRequest(http.MethodPut, "/api/projects/-Users-me-demo/sessions/s1/metadata", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT metadata status = %d, body = %s", rec.Code, rec.Body.String())
	}

	searchReq := httptest.NewRequest(http.MethodGet, "/api/search?q=Billing", nil)
	searchRec := httptest.NewRecorder()
	mux.ServeHTTP(searchRec, searchReq)
	if searchRec.Code != http.StatusOK {
		t.Fatalf("GET search status = %d, body = %s", searchRec.Code, searchRec.Body.String())
	}
	var results []sessions.SearchResult
	if err := json.Unmarshal(searchRec.Body.Bytes(), &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Title != "Billing Deploy" || !results[0].Pinned || !results[0].Archived {
		t.Fatalf("unexpected search results: %+v", results)
	}

	missingReq := httptest.NewRequest(http.MethodPut, "/api/projects/-Users-me-demo/sessions/missing/metadata", bytes.NewBufferString(`{"pinned":true}`))
	missingRec := httptest.NewRecorder()
	mux.ServeHTTP(missingRec, missingReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("PUT missing session status = %d, want 404", missingRec.Code)
	}
}

func TestSearchProjectEndpoint(t *testing.T) {
	dir := t.TempDir()
	projectsRoot := filepath.Join(dir, "projects")
	alphaDir := filepath.Join(projectsRoot, "-Users-me-alpha")
	betaDir := filepath.Join(projectsRoot, "-Users-me-beta")
	if err := os.MkdirAll(alphaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(betaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	alphaLine := `{"type":"user","cwd":"/Users/me/alpha","message":{"content":"Deploy billing service"}}` + "\n"
	betaLine := `{"type":"user","cwd":"/Users/me/beta","message":{"content":"Deploy billing worker"}}` + "\n"
	if err := os.WriteFile(filepath.Join(alphaDir, "s1.jsonl"), []byte(alphaLine), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(betaDir, "s2.jsonl"), []byte(betaLine), 0o644); err != nil {
		t.Fatal(err)
	}

	library := sessions.NewLibrary(projectsRoot)
	mux := http.NewServeMux()
	(&organizeAPI{library: library}).register(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/search?q=billing&project=-Users-me-alpha", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET project search status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var results []sessions.SearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Project != "-Users-me-alpha" || results[0].Session != "s1" {
		t.Fatalf("unexpected project search results: %+v", results)
	}

	for _, bad := range []string{"unknown", "..", "../-Users-me-alpha"} {
		badReq := httptest.NewRequest(http.MethodGet, "/api/search?q=billing&project="+bad, nil)
		badRec := httptest.NewRecorder()
		mux.ServeHTTP(badRec, badReq)
		if badRec.Code != http.StatusNotFound {
			t.Fatalf("GET project search (%q) status = %d, want 404", bad, badRec.Code)
		}
	}
}
