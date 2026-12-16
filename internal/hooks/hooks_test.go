package hooks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tether/internal/notify"
	"tether/internal/sessions"
	"tether/internal/store"
)

const testHookURL = "http://127.0.0.1:7878/api/hook"

func TestInstallKeepsOtherSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	original := `{
  "model": "opus",
  "hooks": {
    "Stop": [{"hooks": [{"type": "command", "command": "say done && echo <ok>"}]}]
  },
  "zeta": true
}`
	os.WriteFile(path, []byte(original), 0o644)

	if err := Install(path, testHookURL); err != nil {
		t.Fatal(err)
	}
	installed, err := Installed(path, testHookURL)
	if err != nil || !installed {
		t.Fatalf("installed = %v, %v", installed, err)
	}
	data, _ := os.ReadFile(path)
	text := string(data)
	if !strings.Contains(text, `say done && echo <ok>`) {
		t.Errorf("other hook command changed:\n%s", text)
	}
	if strings.Index(text, `"model"`) > strings.Index(text, `"hooks"`) || strings.Index(text, `"hooks"`) > strings.Index(text, `"zeta"`) {
		t.Errorf("key order changed:\n%s", text)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, want unchanged 0644", info.Mode().Perm())
	}
	if backup, _ := os.ReadFile(path + ".tether-backup"); string(backup) != original {
		t.Error("backup missing or different")
	}

	// Installing twice must not add a second copy.
	Install(path, testHookURL)
	data, _ = os.ReadFile(path)
	if count := strings.Count(string(data), testHookURL); count != len(hookEvents) {
		t.Errorf("hook url appears %d times, want %d", count, len(hookEvents))
	}

	if err := Uninstall(path, testHookURL); err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	data, _ = os.ReadFile(path)
	json.Unmarshal(data, &settings)
	hooks := settings["hooks"].(map[string]any)
	if len(hooks) != 1 || hooks["Stop"] == nil || strings.Contains(string(data), testHookURL) {
		t.Errorf("uninstall should leave only the user's Stop hook:\n%s", data)
	}
}

func TestInstallCreatesMissingFileAndRefusesBrokenJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new", "settings.json")
	if err := Install(path, testHookURL); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("new file mode = %v, want 0600", info.Mode().Perm())
	}
	broken := filepath.Join(dir, "broken.json")
	os.WriteFile(broken, []byte(`{"model": `), 0o600)
	if err := Install(broken, testHookURL); err == nil {
		t.Error("broken settings should be refused")
	}
	if data, _ := os.ReadFile(broken); string(data) != `{"model": ` {
		t.Error("broken settings file was changed")
	}
}

func newTestHub(t *testing.T) (*Hub, string) {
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
	// No Mac pop-ups from tests.
	notifier.SetPreferences(notify.Preferences{Mac: false, Finished: true, AnswerFromPhone: true})
	root := filepath.Join(dir, "projects")
	return NewHub(sessions.NewLibrary(root), notifier), filepath.Join(root, "-Users-me-app", "abc-123.jsonl")
}

func permissionInput(transcript string) Input {
	return Input{Event: "PermissionRequest", TranscriptPath: transcript, Cwd: "/Users/me/app", ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"npm test","description":"Run tests"}`)}
}

func waitForPermission(t *testing.T, hub *Hub) Permission {
	t.Helper()
	signal, stop := hub.Subscribe()
	defer stop()
	for {
		if snapshot := hub.Snapshot(); len(snapshot.Permissions) > 0 {
			return snapshot.Permissions[0]
		}
		select {
		case <-signal:
		case <-time.After(2 * time.Second):
			t.Fatal("permission request never arrived")
		}
	}
}

func TestPermissionAnsweredFromPhone(t *testing.T) {
	for _, allow := range []bool{true, false} {
		hub, transcript := newTestHub(t)
		result := make(chan [2]bool)
		go func() {
			allowed, answered := hub.RequestPermission(context.Background(), permissionInput(transcript))
			result <- [2]bool{allowed, answered}
		}()
		permission := waitForPermission(t, hub)
		if permission.Project != "-Users-me-app" || permission.Session != "abc-123" || permission.ProjectName != "app" {
			t.Errorf("permission = %+v", permission)
		}
		if status := hub.Snapshot().Sessions["-Users-me-app/abc-123"]; status != StatusNeedsYou {
			t.Errorf("status = %q, want needs_you", status)
		}
		if err := hub.Answer(permission.ID, allow); err != nil {
			t.Fatal(err)
		}
		if got := <-result; got != [2]bool{allow, true} {
			t.Errorf("allow=%v: got %v", allow, got)
		}
		if err := hub.Answer(permission.ID, true); err != ErrNoSuchPermission {
			t.Errorf("second answer: %v", err)
		}
	}
}

func TestPermissionWithdrawnWhenAnsweredAtMac(t *testing.T) {
	hub, transcript := newTestHub(t)
	result := make(chan bool)
	go func() {
		_, answered := hub.RequestPermission(context.Background(), permissionInput(transcript))
		result <- answered
	}()
	waitForPermission(t, hub)

	// Another tool's result must not withdraw it; the same call's result must.
	hub.Handle(Input{Event: "PostToolUse", TranscriptPath: transcript, ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"ls"}`)})
	if len(hub.Snapshot().Permissions) != 1 {
		t.Fatal("withdrawn by an unrelated tool call")
	}
	hub.Handle(Input{Event: "PostToolUse", TranscriptPath: transcript, ToolName: "Bash", ToolInput: json.RawMessage(`{"description":"Run tests","command":"npm test"}`)})
	if answered := <-result; answered {
		t.Error("a request answered at the Mac must return no decision")
	}
	if status := hub.Snapshot().Sessions["-Users-me-app/abc-123"]; status != StatusWorking {
		t.Errorf("status = %q, want working", status)
	}
}

func TestPermissionGivenUpByClaude(t *testing.T) {
	hub, transcript := newTestHub(t)
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan bool)
	go func() {
		_, answered := hub.RequestPermission(ctx, permissionInput(transcript))
		result <- answered
	}()
	waitForPermission(t, hub)
	cancel()
	if <-result {
		t.Error("cancelled request must return no decision")
	}
	if len(hub.Snapshot().Permissions) != 0 {
		t.Error("cancelled request still listed")
	}
}

func TestPermissionNotHeldWhenOffOrOutsideSessions(t *testing.T) {
	hub, transcript := newTestHub(t)
	outside := permissionInput("/tmp/elsewhere/x.jsonl")
	if _, answered := hub.RequestPermission(context.Background(), outside); answered {
		t.Error("transcript outside the sessions folder must not be held")
	}
	question := permissionInput(transcript)
	question.ToolName = "AskUserQuestion"
	if _, answered := hub.RequestPermission(context.Background(), question); answered {
		t.Error("AskUserQuestion must stay at the Mac")
	}
	hub.notifier.SetPreferences(notify.Preferences{AnswerFromPhone: false})
	if _, answered := hub.RequestPermission(context.Background(), permissionInput(transcript)); answered {
		t.Error("must not hold when answering from the phone is off")
	}
}

func TestSessionStatusFollowsEvents(t *testing.T) {
	hub, transcript := newTestHub(t)
	key := "-Users-me-app/abc-123"
	steps := []struct {
		input Input
		want  Status
	}{
		{Input{Event: "UserPromptSubmit"}, StatusWorking},
		{Input{Event: "Notification", NotificationType: "permission_prompt"}, StatusNeedsYou},
		{Input{Event: "PostToolUse", ToolName: "Bash"}, StatusWorking},
		{Input{Event: "Stop", LastAssistantMessage: "All done"}, StatusIdle},
	}
	for _, step := range steps {
		step.input.TranscriptPath = transcript
		hub.Handle(step.input)
		if got := hub.Snapshot().Sessions[key]; got != step.want {
			t.Errorf("after %s/%s: status %q, want %q", step.input.Event, step.input.NotificationType, got, step.want)
		}
	}
	hub.Handle(Input{Event: "SessionEnd", TranscriptPath: transcript})
	if _, ok := hub.Snapshot().Sessions[key]; ok {
		t.Error("ended session still listed")
	}
}
