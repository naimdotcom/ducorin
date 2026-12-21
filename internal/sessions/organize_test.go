package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ducorin/internal/store"
)

func writeTestSession(t *testing.T, dir, sessionID, cwd, userText, assistantText string, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := []any{
		map[string]any{
			"type": "user",
			"cwd":  cwd,
			"message": map[string]any{
				"content": userText,
			},
		},
		map[string]any{
			"type": "assistant",
			"message": map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": assistantText},
				},
			},
		},
	}
	var buf strings.Builder
	for _, line := range lines {
		encoded, err := json.Marshal(line)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(encoded)
		buf.WriteByte('\n')
	}
	path := filepath.Join(dir, sessionID+".jsonl")
	if err := os.WriteFile(path, []byte(buf.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}

func newTestLibrary(t *testing.T) (*Library, string) {
	t.Helper()
	dir := t.TempDir()
	database, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	root := filepath.Join(dir, "projects")
	lib := NewLibrary(root)
	lib.SetStore(database)
	return lib, root
}

func TestListSessionsPinSortAndCustomTitle(t *testing.T) {
	lib, root := newTestLibrary(t)
	projectDir := filepath.Join(root, "-Users-me-app")
	base := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

	writeTestSession(t, projectDir, "oldest", "/Users/me/app", "First prompt", "Reply 1", base)
	writeTestSession(t, projectDir, "middle", "/Users/me/app", "Second prompt", "Reply 2", base.Add(time.Minute))
	writeTestSession(t, projectDir, "newest", "/Users/me/app", "Third prompt", "Reply 3", base.Add(2*time.Minute))

	pinned := true
	if _, err := lib.UpdateChatMetadata("-Users-me-app", "oldest", store.ChatMetadataUpdate{Pinned: &pinned}); err != nil {
		t.Fatal(err)
	}
	customTitle := "Renamed Middle"
	archived := true
	if _, err := lib.UpdateChatMetadata("-Users-me-app", "middle", store.ChatMetadataUpdate{Title: &customTitle, Archived: &archived}); err != nil {
		t.Fatal(err)
	}

	list, err := lib.ListSessions("-Users-me-app")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("len = %d, want 3", len(list))
	}
	if list[0].ID != "oldest" || !list[0].Pinned {
		t.Fatalf("expected pinned oldest first, got %+v", list[0])
	}
	if list[1].ID != "newest" {
		t.Fatalf("expected newest second, got %+v", list[1])
	}
	if list[2].ID != "middle" || list[2].Title != "Renamed Middle" || list[2].CustomTitle != "Renamed Middle" || !list[2].Archived {
		t.Fatalf("expected renamed archived middle third, got %+v", list[2])
	}
}

func TestSearchMatchesAndRespectsCancellation(t *testing.T) {
	lib, root := newTestLibrary(t)
	base := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

	writeTestSession(t, filepath.Join(root, "-Users-me-alpha"), "s1", "/Users/me/alpha", "<system-reminder>secret-tag</system-reminder>Deploy kubernetes cluster", "I can help with the helm chart.", base)
	writeTestSession(t, filepath.Join(root, "-Users-me-beta"), "s2", "/Users/me/beta", "Fix login bug", "Updated the kubernetes ingress config.", base.Add(time.Minute))

	customTitle := "Kubernetes Runbook"
	pinned := true
	if _, err := lib.UpdateChatMetadata("-Users-me-alpha", "s1", store.ChatMetadataUpdate{Title: &customTitle, Pinned: &pinned}); err != nil {
		t.Fatal(err)
	}

	empty, err := lib.Search(context.Background(), "   ")
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty search: %+v err=%v", empty, err)
	}

	results, err := lib.Search(context.Background(), "kubernetes")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(results), results)
	}
	if results[0].Session != "s2" || !strings.Contains(strings.ToLower(results[0].Snippet), "kubernetes") {
		t.Fatalf("expected newest s2 first with snippet, got %+v", results[0])
	}
	if results[1].Session != "s1" || results[1].Title != "Kubernetes Runbook" || !results[1].Pinned {
		t.Fatalf("expected s1 second with custom title and pinned, got %+v", results[1])
	}

	// Context tags are stripped before searching user text.
	tagResults, err := lib.Search(context.Background(), "secret-tag")
	if err != nil {
		t.Fatal(err)
	}
	if len(tagResults) != 0 {
		t.Fatalf("expected context tag to be excluded, got %+v", tagResults)
	}

	// Project name matches.
	projResults, err := lib.Search(context.Background(), "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(projResults) != 1 || projResults[0].ProjectName != "alpha" {
		t.Fatalf("project search: %+v", projResults)
	}

	// Cancelled context stops immediately.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := lib.Search(ctx, "kubernetes"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestSearchCapsResults(t *testing.T) {
	lib, root := newTestLibrary(t)
	projectDir := filepath.Join(root, "-Users-me-many")
	base := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

	for i := 0; i < maxSearchResults+10; i++ {
		writeTestSession(t, projectDir, fmt.Sprintf("s-%03d", i), "/Users/me/many", "needle in prompt", "reply", base.Add(time.Duration(i)*time.Second))
	}

	results, err := lib.Search(context.Background(), "needle")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != maxSearchResults {
		t.Fatalf("len = %d, want %d", len(results), maxSearchResults)
	}
	if results[0].Session != fmt.Sprintf("s-%03d", maxSearchResults+9) {
		t.Fatalf("expected newest session first, got %s", results[0].Session)
	}
}

func TestSearchProject(t *testing.T) {
	lib, root := newTestLibrary(t)
	base := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

	writeTestSession(t, filepath.Join(root, "-Users-me-alpha"), "s1", "/Users/me/alpha", "Deploy kubernetes cluster", "Ready.", base)
	writeTestSession(t, filepath.Join(root, "-Users-me-alpha"), "s2", "/Users/me/alpha", "Unrelated prompt", "Nothing here.", base.Add(time.Minute))
	writeTestSession(t, filepath.Join(root, "-Users-me-beta"), "s3", "/Users/me/beta", "Fix kubernetes ingress", "Done.", base.Add(2*time.Minute))

	customTitle := "Kubernetes Runbook"
	if _, err := lib.UpdateChatMetadata("-Users-me-alpha", "s2", store.ChatMetadataUpdate{Title: &customTitle}); err != nil {
		t.Fatal(err)
	}

	results, err := lib.SearchProject(context.Background(), "-Users-me-alpha", "kubernetes")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(results), results)
	}
	if results[0].Session != "s2" || results[0].Title != "Kubernetes Runbook" {
		t.Fatalf("expected newest s2 first with custom title, got %+v", results[0])
	}
	if results[1].Session != "s1" || results[1].Project != "-Users-me-alpha" {
		t.Fatalf("expected s1 second from alpha, got %+v", results[1])
	}

	// Project name alone does not match inside single-project search.
	nameResults, err := lib.SearchProject(context.Background(), "-Users-me-alpha", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(nameResults) != 0 {
		t.Fatalf("expected project name not to match in SearchProject, got %+v", nameResults)
	}

	// Empty query on a valid project returns empty results.
	empty, err := lib.SearchProject(context.Background(), "-Users-me-alpha", "   ")
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty SearchProject: %+v err=%v", empty, err)
	}

	// Unknown or unsafe project IDs are rejected with ErrNotFound.
	for _, bad := range []string{"missing", "..", ".", "../-Users-me-alpha"} {
		if _, err := lib.SearchProject(context.Background(), bad, "kubernetes"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("SearchProject(%q) err = %v, want ErrNotFound", bad, err)
		}
	}
}
