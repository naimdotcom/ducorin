package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"ducorin/internal/store"
)

func TestArtifactsAPIAllowsOnlyMDAndHTMLInAllowedRoots(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	allowed := filepath.Join(root, "work")
	project := filepath.Join(allowed, "app")
	brain := filepath.Join(root, "brain")
	conv := filepath.Join(brain, "conv-123")
	outside := filepath.Join(root, "outside")
	for _, dir := range []string{project, conv, outside} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	mdFile := filepath.Join(project, "plan.md")
	htmlFile := filepath.Join(project, "report.html")
	goFile := filepath.Join(project, "main.go")
	brainMD := filepath.Join(conv, "plan.md")
	brainNested := filepath.Join(conv, "sub", "nested.md")
	outsideMD := filepath.Join(outside, "secret.md")
	symlinkMD := filepath.Join(project, "escape.md")

	if err := os.MkdirAll(filepath.Dir(brainNested), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(mdFile, []byte("# Hello\n"), 0o600)
	_ = os.WriteFile(htmlFile, []byte("<h1>Hi</h1>"), 0o600)
	_ = os.WriteFile(goFile, []byte("package main"), 0o600)
	_ = os.WriteFile(brainMD, []byte("# Brain plan"), 0o600)
	_ = os.WriteFile(brainNested, []byte("# Nested"), 0o600)
	_ = os.WriteFile(outsideMD, []byte("# Outside"), 0o600)
	_ = os.Symlink(outsideMD, symlinkMD)

	db, err := store.Open(filepath.Join(root, "ducorin.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mux := http.NewServeMux()
	(&artifactsAPI{store: db, allowedRoots: []string{allowed}, brainRoot: brain}).register(mux)

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/artifacts/read?path="+url.QueryEscape(path), nil)
		mux.ServeHTTP(rec, req)
		return rec
	}

	if rec := get(mdFile); rec.Code != http.StatusOK {
		t.Fatalf("md file: got %d, want 200 (%s)", rec.Code, rec.Body.String())
	} else {
		var body ArtifactContent
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body.Kind != "md" || body.Content != "# Hello\n" {
			t.Fatalf("unexpected md body: %+v", body)
		}
	}

	if rec := get(htmlFile); rec.Code != http.StatusOK {
		t.Fatalf("html file: got %d, want 200", rec.Code)
	}
	if rec := get(brainMD); rec.Code != http.StatusOK {
		t.Fatalf("brain md: got %d, want 200", rec.Code)
	}
	if rec := get(goFile); rec.Code != http.StatusForbidden {
		t.Fatalf("go file: got %d, want 403", rec.Code)
	}
	if rec := get(outsideMD); rec.Code != http.StatusForbidden {
		t.Fatalf("outside md: got %d, want 403", rec.Code)
	}
	if rec := get(symlinkMD); rec.Code != http.StatusForbidden {
		t.Fatalf("symlink escape: got %d, want 403", rec.Code)
	}
	if rec := get(brainNested); rec.Code != http.StatusForbidden {
		t.Fatalf("nested brain md: got %d, want 403", rec.Code)
	}

	// Disable artifact viewer via settings and verify read is blocked.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/artifacts/settings", bytes.NewBufferString(`{"enabled":false,"allowHtmlScripts":false}`))
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT settings: got %d, want 200", rec.Code)
	}
	if rec := get(mdFile); rec.Code != http.StatusForbidden {
		t.Fatalf("disabled viewer: got %d, want 403", rec.Code)
	}
}

func TestEnsureGitInfoExclude(t *testing.T) {
	project := t.TempDir()
	excludeDir := filepath.Join(project, ".git", "info")
	if err := os.MkdirAll(excludeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	excludeFile := filepath.Join(excludeDir, "exclude")
	if err := os.WriteFile(excludeFile, []byte("# existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	ensureGitInfoExclude(project, ".ducorin-artifacts/")
	ensureGitInfoExclude(project, ".ducorin-artifacts/")
	got, err := os.ReadFile(excludeFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "# existing\n.ducorin-artifacts/\n"
	if string(got) != want {
		t.Fatalf("got %q, want %q", string(got), want)
	}
}
