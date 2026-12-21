package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ducorin/internal/agent"
	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

func TestProjectsCanOnlyBeAddedInsideAllowedFolders(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	inside := filepath.Join(root, "my_app")
	if err := os.Mkdir(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	database, err := store.Open(filepath.Join(t.TempDir(), "ducorin.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	library := sessions.NewLibrary(t.TempDir())
	library.SetStore(database)
	mux := http.NewServeMux()
	(&projectsAPI{library: library, allowedRoots: []string{root}}).register(mux)
	call := func(method, target, body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(method, target, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(recorder, request)
		return recorder
	}

	for _, path := range []string{outside, filepath.Join(root, "escape"), root + "/my_app/../..", "/"} {
		if got := call(http.MethodGet, "/api/folders?path="+url.QueryEscape(path), ""); got.Code != http.StatusForbidden {
			t.Errorf("list %s: %d %s", path, got.Code, got.Body)
		}
		if got := call(http.MethodPost, "/api/projects", `{"path":"`+path+`"}`); got.Code != http.StatusForbidden {
			t.Errorf("add %s: %d %s", path, got.Code, got.Body)
		}
	}
	if got := call(http.MethodPost, "/api/projects", `{"path":"`+inside+`"}`); got.Code != http.StatusOK {
		t.Fatalf("add: %d %s", got.Code, got.Body)
	}
	projects, err := library.ListProjects()
	if err != nil || len(projects) != 1 || projects[0].Name != "my_app" {
		t.Fatalf("ListProjects() = %+v, %v", projects, err)
	}
	id := projects[0].ID
	if list, err := library.ListSessions(id); err != nil || len(list) != 0 {
		t.Fatalf("ListSessions() = %v, %v", list, err)
	}
	// Chats can start there: the folder is known and a new transcript has a place.
	if path, err := library.ProjectPath(id); err != nil || path != projects[0].Path {
		t.Fatalf("ProjectPath() = %q, %v", path, err)
	}
	if _, err := library.NewSessionPath(id, "first"); err != nil {
		t.Fatalf("NewSessionPath() = %v", err)
	}
}

func TestAgentsListSaysWhichAreNotReady(t *testing.T) {
	database, err := store.Open(filepath.Join(t.TempDir(), "ducorin.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	catalog := agent.NewCatalog(database)
	if err := catalog.SetEnabled("codex", false); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&agentsAPI{catalog: catalog, installed: func(manifest agent.Manifest) bool { return manifest.ID != "claude" }}).register(mux)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/agents", nil))
	body := recorder.Body.String()
	claude, codex, antigravity := strings.Index(body, `"id":"claude"`), strings.Index(body, `"id":"codex"`), strings.Index(body, `"id":"antigravity"`)
	if claude < 0 || codex < claude || antigravity < codex {
		t.Fatalf("unexpected order: %s", body)
	}
	if !strings.Contains(body[claude:codex], `"state":"notInstalled"`) || !strings.Contains(body[codex:antigravity], `"state":"off"`) {
		t.Errorf("states: %s", body)
	}
	if !strings.Contains(body[antigravity:], `"state":"ready"`) || !strings.Contains(body[antigravity:], `"default":true`) {
		t.Errorf("the first ready agent is not the default: %s", body)
	}
}
