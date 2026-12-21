package hooks

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ducorin/internal/notify"
	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

func newTestHubWithStore(t *testing.T) (*Hub, *store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	database, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	notifier, err := notify.New(database, func() time.Time { return time.Now().Add(-time.Hour) })
	if err != nil {
		t.Fatal(err)
	}
	notifier.SetPreferences(notify.Preferences{Mac: false, Finished: true, AnswerFromPhone: true})
	root := filepath.Join(dir, "projects")
	hub := NewHub(sessions.NewLibrary(root), notifier)
	hub.SetStore(database)
	return hub, database, filepath.Join(root, "-Users-me-app", "abc-123.jsonl")
}

func TestApprovalHistoryAllOutcomes(t *testing.T) {
	hub, database, transcript := newTestHubWithStore(t)
	clock := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	hub.now = func() time.Time { return clock }

	// 1. Allowed from a login session device
	res1 := requestInBackground(hub, permissionInput(transcript))
	p1 := waitForPermission(t, hub)
	clock = clock.Add(2 * time.Second)
	if err := hub.AnswerAs(p1.ID, Reply{Choice: ChoiceAllow}, "Safari on iPhone"); err != nil {
		t.Fatal(err)
	}
	<-res1

	// 2. Denied from desktop notification
	res2 := requestInBackground(hub, permissionInput(transcript))
	p2 := waitForPermission(t, hub)
	clock = clock.Add(3 * time.Second)
	if err := hub.AnswerAs(p2.ID, Reply{Choice: ChoiceDeny}, "desktop notification"); err != nil {
		t.Fatal(err)
	}
	<-res2

	// 3. Allowed always
	inputAlways := permissionInput(transcript)
	inputAlways.PermissionSuggestions = []json.RawMessage{
		json.RawMessage(`{"type":"addRules","behavior":"allow","destination":"session","rules":[{"toolName":"Bash","ruleContent":"npm test"}]}`),
	}
	res3 := requestInBackground(hub, inputAlways)
	p3 := waitForPermission(t, hub)
	clock = clock.Add(1 * time.Second)
	if err := hub.AnswerAs(p3.ID, Reply{Choice: ChoiceAllowAlways, Suggestion: 0}, "Chrome on Android"); err != nil {
		t.Fatal(err)
	}
	<-res3

	// 4. Withdrawn (answered at computer)
	res4 := requestInBackground(hub, permissionInput(transcript))
	waitForPermission(t, hub)
	clock = clock.Add(4 * time.Second)
	hub.Handle(Input{Event: "PostToolUse", TranscriptPath: transcript, ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"npm test","description":"Run tests"}`)})
	<-res4

	// 5. Stopped via StopAll
	res5 := requestInBackground(hub, permissionInput(transcript))
	waitForPermission(t, hub)
	clock = clock.Add(5 * time.Second)
	if stopped := hub.StopAll("Chrome on Mac"); stopped != 1 {
		t.Fatalf("StopAll = %d, want 1", stopped)
	}
	got5 := <-res5
	if !got5.answered || got5.decision.Behavior != "deny" {
		t.Fatalf("stopped decision = %+v", got5)
	}

	// 6. Cancelled via ctx.Done()
	ctx, cancel := context.WithCancel(context.Background())
	done6 := make(chan bool, 1)
	go func() {
		_, answered := hub.RequestPermission(ctx, permissionInput(transcript))
		done6 <- answered
	}()
	waitForPermission(t, hub)
	clock = clock.Add(1 * time.Second)
	cancel()
	<-done6

	entries, err := database.ApprovalHistory(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 6 {
		t.Fatalf("len(entries) = %d, want 6", len(entries))
	}

	// Newest first
	want := []struct {
		outcome    string
		answeredBy string
	}{
		{"withdrawn", ""},
		{"stopped", "Chrome on Mac"},
		{"withdrawn", "computer"},
		{"allowed_always", "Chrome on Android"},
		{"denied", "desktop notification"},
		{"allowed", "Safari on iPhone"},
	}
	for i, w := range want {
		if entries[i].Outcome != w.outcome || entries[i].AnsweredBy != w.answeredBy {
			t.Errorf("entry[%d] = (%q, %q), want (%q, %q)", i, entries[i].Outcome, entries[i].AnsweredBy, w.outcome, w.answeredBy)
		}
	}
}

func TestSummarizeToolInputNeverWholeFile(t *testing.T) {
	secretContent := strings.Repeat("super-secret-file-body-", 40)
	writeInput, _ := json.Marshal(map[string]any{
		"file_path": "/Users/me/app/src/main.go",
		"content":   secretContent,
	})
	summary := summarizeToolInput("Write", writeInput)
	if summary != "main.go" {
		t.Errorf("Write summary = %q, want %q", summary, "main.go")
	}
	if strings.Contains(summary, "super-secret") {
		t.Error("Write summary leaked file content")
	}

	longCmd := strings.Repeat("x", maxSummaryRunes+50)
	bashInput, _ := json.Marshal(map[string]any{"command": longCmd})
	bashSummary := summarizeToolInput("Bash", bashInput)
	if !strings.HasSuffix(bashSummary, "…") || len([]rune(bashSummary)) != maxSummaryRunes+1 {
		t.Errorf("Bash summary len=%d, suffix=%q", len([]rune(bashSummary)), bashSummary[len(bashSummary)-3:])
	}
}
