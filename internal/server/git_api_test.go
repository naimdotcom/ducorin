package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"ducorin/internal/git"
	"ducorin/internal/sessions"
)

type fakeGitMessageGenerator struct {
	message string
}

func (f fakeGitMessageGenerator) GenerateCommitMessage(_ context.Context, _ string) (string, error) {
	return f.message, nil
}

func newGitTestMux(t *testing.T) (http.Handler, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	allowed := filepath.Join(root, "work")
	repo := filepath.Join(allowed, "app")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	projects := filepath.Join(root, "projects")
	if err := os.MkdirAll(filepath.Join(projects, "-work-app"), 0o700); err != nil {
		t.Fatal(err)
	}
	line, _ := json.Marshal(map[string]any{
		"type":    "user",
		"cwd":     repo,
		"message": map[string]any{"role": "user", "content": "hi"},
	})
	if err := os.WriteFile(filepath.Join(projects, "-work-app", "s1.jsonl"), append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"config", "user.name", "Test"},
		{"config", "user.email", "test@example.com"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add", "file.txt"},
		{"commit", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	svc := git.New(sessions.NewLibrary(projects), []string{allowed})
	svc.SetMessageGenerator(fakeGitMessageGenerator{message: "Add greeting to file.txt"})
	mux := http.NewServeMux()
	(&gitAPI{git: svc}).register(mux)
	return mux, repo
}

func TestGitAPIStatusDiffMessageCommit(t *testing.T) {
	handler, repo := newGitTestMux(t)

	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("hello\nworld\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Status
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/projects/-work-app/git/status", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status returned %d: %s", rec.Code, rec.Body.String())
	}
	var status git.Status
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if len(status.Repos) != 1 || status.Repos[0].Name != "." || status.Repos[0].Branch != "main" || len(status.Repos[0].Files) != 1 || status.Repos[0].Files[0].Path != "file.txt" {
		t.Fatalf("unexpected status: %+v", status)
	}

	// Diff
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/projects/-work-app/git/diff?repo=.&path=file.txt", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("diff returned %d: %s", rec.Code, rec.Body.String())
	}
	var diff git.FileDiff
	if err := json.Unmarshal(rec.Body.Bytes(), &diff); err != nil {
		t.Fatal(err)
	}
	if len(diff.Hunks) != 1 {
		t.Fatalf("expected 1 hunk, got %+v", diff)
	}

	// Unknown repo -> 400
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/projects/-work-app/git/diff?repo=other&path=file.txt", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown repo, got %d", rec.Code)
	}

	// Suggest message
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/projects/-work-app/git/message", bytes.NewBufferString(`{"repo":".","files":["file.txt"]}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("message returned %d: %s", rec.Code, rec.Body.String())
	}
	var msg git.CommitMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Message != "Add greeting to file.txt" {
		t.Fatalf("unexpected suggested message: %q", msg.Message)
	}

	// Commit with empty message -> 400
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/projects/-work-app/git/commit", bytes.NewBufferString(`{"repo":".","message":"  ","files":["file.txt"]}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty message, got %d", rec.Code)
	}

	// Commit valid
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/projects/-work-app/git/commit", bytes.NewBufferString(`{"repo":".","message":"update file","files":["file.txt"]}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("commit returned %d: %s", rec.Code, rec.Body.String())
	}

	// Status should now be clean
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/projects/-work-app/git/status", nil)
	handler.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if len(status.Repos) != 1 || len(status.Repos[0].Files) != 0 {
		t.Fatalf("expected clean status after commit, got %+v", status.Repos)
	}
}

func TestGitAPIExtendedRoutes(t *testing.T) {
	handler, repo := newGitTestMux(t)

	// Branches
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/projects/-work-app/git/branches?repo=.", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("branches returned %d: %s", rec.Code, rec.Body.String())
	}
	var branches git.BranchesResult
	if err := json.Unmarshal(rec.Body.Bytes(), &branches); err != nil {
		t.Fatal(err)
	}
	if branches.Current != "main" || len(branches.Local) != 1 {
		t.Fatalf("unexpected branches: %+v", branches)
	}

	// Checkout create + invalid branch
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/projects/-work-app/git/checkout", bytes.NewBufferString(`{"repo":".","branch":"feat/ui","create":true}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("checkout returned %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/projects/-work-app/git/checkout", bytes.NewBufferString(`{"repo":".","branch":"bad..branch","create":true}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid branch, got %d", rec.Code)
	}

	// Log + CommitDetail
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/projects/-work-app/git/log?repo=.&limit=10", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("log returned %d: %s", rec.Code, rec.Body.String())
	}
	var logRes git.LogResult
	if err := json.Unmarshal(rec.Body.Bytes(), &logRes); err != nil {
		t.Fatal(err)
	}
	if len(logRes.Commits) != 1 {
		t.Fatalf("expected 1 commit, got %+v", logRes)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/projects/-work-app/git/commit?repo=.&hash="+logRes.Commits[0].Hash, nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("commit detail returned %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/projects/-work-app/git/commit?repo=.&hash=invalid", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid hash, got %d", rec.Code)
	}

	// Stage, Unstage, Stash, Discard
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("modified\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"stage", "unstage", "discard"} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "/api/projects/-work-app/git/"+path, bytes.NewBufferString(`{"repo":".","files":["file.txt"]}`))
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s returned %d: %s", path, rec.Code, rec.Body.String())
		}
	}

	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("for stash\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/projects/-work-app/git/stash", bytes.NewBufferString(`{"repo":".","action":"push","message":"wip"}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("stash push returned %d: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/projects/-work-app/git/stash", bytes.NewBufferString(`{"repo":".","action":"pop"}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("stash pop returned %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/projects/-work-app/git/sync", bytes.NewBufferString(`{"repo":".","action":"invalid"}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid sync action, got %d", rec.Code)
	}
}
