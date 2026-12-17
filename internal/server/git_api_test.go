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

	"tether/internal/git"
	"tether/internal/sessions"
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
