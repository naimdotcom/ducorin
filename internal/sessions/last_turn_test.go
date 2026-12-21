package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLastTurnReadsLastMainThreadTurn(t *testing.T) {
	root := t.TempDir()
	content := strings.Join([]string{
		`{"type":"user","permissionMode":"default","message":{"content":"first"}}`,
		`{"type":"assistant","timestamp":"2026-12-16T16:00:00Z","entrypoint":"cli","effort":"high","message":{"model":"claude-opus-4-8"}}`,
		`{"type":"user","permissionMode":"plan","message":{"content":"second"}}`,
		`{"type":"assistant","timestamp":"2026-12-16T17:01:52.375Z","entrypoint":"claude-vscode","effort":"medium","requestedModel":"claude-sonnet-5-5","message":{"model":"claude-sonnet-5-5-20260101"}}`,
		`{"type":"assistant","isSidechain":true,"timestamp":"2026-12-16T17:05:00Z","entrypoint":"sdk-cli","effort":"low","requestedModel":"claude-haiku-4-5","message":{"model":"claude-haiku-4-5"}}`,
		`{"type":"assistant","timestamp":"2026-12-16T17:06:00Z","entrypoint":"claude-vscode","message":{"model":"<synthetic>"}}`,
		`{"type":"ai-title","aiTitle":"Some title"}`,
	}, "\n") + "\n"
	writeSession(t, root, "proj", "sess", content)

	library := NewLibrary(root)
	got, err := library.LastTurn("proj", "sess")
	if err != nil {
		t.Fatal(err)
	}
	wantTime := time.Date(2026, 12, 16, 17, 1, 52, 375_000_000, time.UTC)
	if got.Model != "claude-sonnet-5-5" || got.Effort != "medium" || got.PermissionMode != "plan" || got.Entrypoint != "claude-vscode" || !got.Timestamp.Equal(wantTime) {
		t.Fatalf("got %+v, want sonnet-5-5/medium/plan/claude-vscode/%v", got, wantTime)
	}
}

func TestLastTurnFallsBackToMessageModelAndClearsEarlierEffort(t *testing.T) {
	root := t.TempDir()
	content := strings.Join([]string{
		`{"type":"user","permissionMode":"acceptEdits","message":{"content":"first"}}`,
		`{"type":"assistant","timestamp":"2026-12-16T16:00:00Z","entrypoint":"cli","effort":"high","message":{"model":"claude-opus-4-8"}}`,
		`{"type":"assistant","timestamp":"2026-12-16T17:00:00Z","entrypoint":"ducorin","message":{"model":"claude-sonnet-4-6"}}`,
	}, "\n") + "\n"
	writeSession(t, root, "proj", "sess", content)

	library := NewLibrary(root)
	got, err := library.LastTurn("proj", "sess")
	if err != nil {
		t.Fatal(err)
	}
	if got.Model != "claude-sonnet-4-6" || got.Effort != "" || got.PermissionMode != "acceptEdits" || got.Entrypoint != "ducorin" {
		t.Fatalf("got %+v", got)
	}
}

func TestLastTurnGrowsTailAcrossLargeHistory(t *testing.T) {
	root := t.TempDir()
	// Make a >150 KiB line between the user's permissionMode and the assistant's reply so the
	// initial 64 KiB tail must grow to find permissionMode.
	bigPadding := strings.Repeat("x", 150*1024)
	content := strings.Join([]string{
		`{"type":"user","permissionMode":"auto","message":{"content":"start"}}`,
		`{"type":"user","message":{"content":"` + bigPadding + `"}}`,
		`{"type":"assistant","timestamp":"2026-12-16T18:00:00Z","entrypoint":"cli","requestedModel":"claude-opus-4-8","message":{"model":"claude-opus-4-8"}}`,
	}, "\n") + "\n"
	path := filepath.Join(root, "proj", "big.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	library := NewLibrary(root)
	got, err := library.LastTurn("proj", "big")
	if err != nil {
		t.Fatal(err)
	}
	if got.Model != "claude-opus-4-8" || got.PermissionMode != "auto" || got.Entrypoint != "cli" {
		t.Fatalf("got %+v", got)
	}
}
