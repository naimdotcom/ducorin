package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ducorin/internal/notify"
	"ducorin/internal/sessions"
	"ducorin/internal/store"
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
	if backup, _ := os.ReadFile(path + ".ducorin-backup"); string(backup) != original {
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

func TestInstallAndUninstallAcrossPortChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	original := `{
  "hooks": {
    "Stop": [{"hooks": [{"type": "http", "url": "http://127.0.0.1:3000/other"}]}]
  }
}`
	os.WriteFile(path, []byte(original), 0o600)

	if err := Install(path, "http://127.0.0.1:7878/api/hook"); err != nil {
		t.Fatal(err)
	}
	if installed, err := Installed(path, "http://127.0.0.1:8080/api/hook"); err != nil || installed {
		t.Fatalf("Installed on new port = %v, %v; want false", installed, err)
	}
	if err := Install(path, "http://127.0.0.1:8080/api/hook"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	text := string(data)
	if strings.Contains(text, ":7878/") {
		t.Errorf("old port hook was not replaced:\n%s", text)
	}
	if count := strings.Count(text, "http://127.0.0.1:8080/api/hook"); count != len(hookEvents) {
		t.Errorf("new port hook appears %d times, want %d", count, len(hookEvents))
	}
	if !strings.Contains(text, "http://127.0.0.1:3000/other") {
		t.Errorf("unrelated http hook was removed:\n%s", text)
	}

	if err := Uninstall(path, "http://127.0.0.1:9090/api/hook"); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	text = string(data)
	if strings.Contains(text, "/api/hook") {
		t.Errorf("uninstall on different port left Ducorin hooks behind:\n%s", text)
	}
	if !strings.Contains(text, "http://127.0.0.1:3000/other") {
		t.Errorf("uninstall removed unrelated http hook:\n%s", text)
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

type requestResult struct {
	decision Decision
	answered bool
}

func requestInBackground(hub *Hub, input Input) chan requestResult {
	result := make(chan requestResult, 1)
	go func() {
		decision, answered := hub.RequestPermission(context.Background(), input)
		result <- requestResult{decision, answered}
	}()
	return result
}

func TestPermissionAnsweredFromPhone(t *testing.T) {
	for _, choice := range []Choice{ChoiceAllow, ChoiceDeny} {
		hub, transcript := newTestHub(t)
		result := requestInBackground(hub, permissionInput(transcript))
		permission := waitForPermission(t, hub)
		if permission.Project != "-Users-me-app" || permission.Session != "abc-123" || permission.ProjectName != "app" {
			t.Errorf("permission = %+v", permission)
		}
		if status := hub.Snapshot().Sessions["-Users-me-app/abc-123"]; status != StatusNeedsYou {
			t.Errorf("status = %q, want needs_you", status)
		}
		if err := hub.Answer(permission.ID, Reply{Choice: choice, Message: "use make test"}); err != nil {
			t.Fatal(err)
		}
		got := <-result
		if !got.answered || got.decision.Behavior != string(choice) {
			t.Errorf("%s: got %+v", choice, got)
		}
		if choice == ChoiceDeny && !strings.Contains(got.decision.Message, "use make test") {
			t.Errorf("deny message = %q, want the user's words", got.decision.Message)
		}
		if err := hub.Answer(permission.ID, Reply{Choice: ChoiceAllow}); err != ErrNoSuchPermission {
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

func TestAllowAlwaysSendsBackOnlyOfferedSuggestions(t *testing.T) {
	hub, transcript := newTestHub(t)
	input := permissionInput(transcript)
	offered := `{"type":"addRules","rules":[{"toolName":"Bash","ruleContent":"npm test"}],"behavior":"allow","destination":"localSettings"}`
	input.PermissionSuggestions = []json.RawMessage{
		json.RawMessage(offered),
		json.RawMessage(`{"type":"setMode","mode":"bypassPermissions","destination":"session"}`),
	}
	result := requestInBackground(hub, input)
	permission := waitForPermission(t, hub)
	if len(permission.Suggestions) != 1 || permission.Suggestions[0].Label != "Yes, and don't ask again for Bash(npm test) in this project" {
		t.Fatalf("suggestions = %+v, want only the rule, with bypass dropped", permission.Suggestions)
	}
	var replyError ReplyError
	if err := hub.Answer(permission.ID, Reply{Choice: ChoiceAllowAlways, Suggestion: 1}); !errors.As(err, &replyError) {
		t.Fatalf("unknown suggestion: err = %v, want ReplyError", err)
	}
	if err := hub.Answer(permission.ID, Reply{Choice: ChoiceAllowAlways, Suggestion: 0}); err != nil {
		t.Fatal(err)
	}
	got := <-result
	if got.decision.Behavior != "allow" || len(got.decision.UpdatedPermissions) != 1 || string(got.decision.UpdatedPermissions[0]) != offered {
		t.Errorf("decision = %+v", got.decision)
	}
}

func TestQuestionAnsweredFromPhone(t *testing.T) {
	hub, transcript := newTestHub(t)
	input := permissionInput(transcript)
	input.ToolName = "AskUserQuestion"
	input.ToolInput = json.RawMessage(`{"questions":[` +
		`{"question":"Which framework?","header":"Framework","options":[{"label":"React"},{"label":"Vue"}],"multiSelect":false},` +
		`{"question":"Which extras?","header":"Extras","options":[{"label":"Tests"},{"label":"Docs"}],"multiSelect":true}]}`)
	result := requestInBackground(hub, input)
	permission := waitForPermission(t, hub)

	var replyError ReplyError
	if err := hub.Answer(permission.ID, Reply{Choice: ChoiceAllow, Answers: map[string]string{"Which framework?": "Vue"}}); !errors.As(err, &replyError) {
		t.Fatalf("missing answer: err = %v, want ReplyError", err)
	}
	answers := map[string]string{"Which framework?": "Vue", "Which extras?": "Tests, Docs"}
	if err := hub.Answer(permission.ID, Reply{Choice: ChoiceAllow, Answers: answers}); err != nil {
		t.Fatal(err)
	}
	got := <-result
	var updated struct {
		Questions []json.RawMessage `json:"questions"`
		Answers   map[string]string `json:"answers"`
	}
	json.Unmarshal(got.decision.UpdatedInput, &updated)
	if got.decision.Behavior != "allow" || len(updated.Questions) != 2 || updated.Answers["Which extras?"] != "Tests, Docs" {
		t.Errorf("decision = %+v, updated input = %s", got.decision, got.decision.UpdatedInput)
	}
}

func TestPermissionNotHeldWhenOffOrOutsideSessions(t *testing.T) {
	hub, transcript := newTestHub(t)
	outside := permissionInput("/tmp/elsewhere/x.jsonl")
	if _, answered := hub.RequestPermission(context.Background(), outside); answered {
		t.Error("transcript outside the sessions folder must not be held")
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

func TestUseElsewhereIsRemembered(t *testing.T) {
	hub, transcript := newTestHub(t)
	const key = "-Users-me-app/abc-123"
	hub.Handle(Input{Event: "UserPromptSubmit", TranscriptPath: transcript})
	if _, ok := hub.Snapshot().Elsewhere[key]; !ok {
		t.Fatal("a prompt from VS Code was not remembered")
	}

	// Events from Ducorin's own process are not use elsewhere.
	hub, transcript = newTestHub(t)
	hub.SetDucorinProcess("-Users-me-app", "abc-123", true)
	hub.Handle(Input{Event: "UserPromptSubmit", TranscriptPath: transcript})
	snapshot := hub.Snapshot()
	if _, ok := snapshot.Elsewhere[key]; ok {
		t.Error("Ducorin's own prompt counted as use elsewhere")
	}
	if !snapshot.Ducorin[key] {
		t.Error("Ducorin process not listed")
	}
}

func TestHoldForPhoneIgnoresThePreference(t *testing.T) {
	hub, transcript := newTestHub(t)
	hub.notifier.SetPreferences(notify.Preferences{AnswerFromPhone: false})
	if _, answered := hub.RequestPermission(context.Background(), permissionInput(transcript)); answered {
		t.Fatal("hook request held although answering from the phone is off")
	}
	result := make(chan requestResult, 1)
	go func() {
		decision, answered := hub.HoldForPhone(context.Background(), permissionInput(transcript))
		result <- requestResult{decision, answered}
	}()
	permission := waitForPermission(t, hub)
	if err := hub.Answer(permission.ID, Reply{Choice: ChoiceAllow}); err != nil {
		t.Fatal(err)
	}
	if got := <-result; !got.answered || got.decision.Behavior != "allow" {
		t.Errorf("got %+v", got)
	}
}

func TestStaleExternalActivityExpires(t *testing.T) {
	hub, transcript := newTestHub(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	hub.now = func() time.Time { return now }
	const key = "-Users-me-app/abc-123"

	hub.Handle(Input{Event: "UserPromptSubmit", TranscriptPath: transcript})
	if got := hub.Snapshot().Sessions[key]; got != StatusWorking {
		t.Fatalf("status = %q, want working", got)
	}

	now = now.Add(externalActivityTimeout + time.Second)
	if _, ok := hub.Snapshot().Sessions[key]; ok {
		t.Error("stale external working status did not expire")
	}

	// A held permission keeps the session in needs_you even past externalActivityTimeout.
	hub.Handle(Input{Event: "UserPromptSubmit", TranscriptPath: transcript})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.RequestPermission(ctx, permissionInput(transcript))
	waitForPermission(t, hub)

	now = now.Add(externalActivityTimeout + time.Second)
	if got := hub.Snapshot().Sessions[key]; got != StatusNeedsYou {
		t.Errorf("status with held permission = %q, want needs_you", got)
	}

	// A Ducorin-managed process does not expire on externalActivityTimeout while running.
	hub, _ = newTestHub(t)
	hub.now = func() time.Time { return now }
	hub.SetDucorinProcess("-Users-me-app", "abc-123", true)
	hub.SetActivity("-Users-me-app", "abc-123", StatusWorking)

	now = now.Add(externalActivityTimeout + time.Second)
	if got := hub.Snapshot().Sessions[key]; got != StatusWorking {
		t.Errorf("ducorin process status = %q, want working", got)
	}
}

func TestExitPlanModeWithdrawnWithDifferentInput(t *testing.T) {
	hub, transcript := newTestHub(t)
	result := requestInBackground(hub, Input{
		Event:          "PermissionRequest",
		TranscriptPath: transcript,
		Cwd:            "/Users/me/app",
		ToolName:       "ExitPlanMode",
		ToolInput:      json.RawMessage(`{"plan":"initial plan"}`),
	})
	waitForPermission(t, hub)

	hub.Handle(Input{
		Event:          "PostToolUse",
		TranscriptPath: transcript,
		ToolName:       "ExitPlanMode",
		ToolInput:      json.RawMessage(`{"plan":"edited plan"}`),
	})
	if got := <-result; got.answered {
		t.Error("ExitPlanMode answered at the Mac with different input must return no decision")
	}
	if len(hub.Snapshot().Permissions) != 0 {
		t.Error("ExitPlanMode permission still listed after PostToolUse")
	}
}

func TestRepeatedIdenticalPermissionReplacesOldCard(t *testing.T) {
	hub, transcript := newTestHub(t)
	input := Input{
		Event:          "PermissionRequest",
		TranscriptPath: transcript,
		Cwd:            "/Users/me/app",
		ToolName:       "ExitPlanMode",
		ToolInput:      json.RawMessage(`{"plan":"same plan"}`),
	}
	firstResult := requestInBackground(hub, input)
	first := waitForPermission(t, hub)

	secondResult := requestInBackground(hub, input)
	if got := <-firstResult; got.answered {
		t.Error("replaced permission must return no decision")
	}
	second := waitForPermission(t, hub)
	if len(hub.Snapshot().Permissions) != 1 {
		t.Fatalf("permissions = %d, want 1", len(hub.Snapshot().Permissions))
	}
	if second.ID == first.ID {
		t.Error("expected a new permission ID after replacement")
	}
	if err := hub.Answer(second.ID, Reply{Choice: ChoiceAllow}); err != nil {
		t.Fatal(err)
	}
	if got := <-secondResult; !got.answered || got.decision.Behavior != "allow" {
		t.Errorf("second request: got %+v", got)
	}
}

func TestQuestionDraftIsKeptUntilAnswered(t *testing.T) {
	hub, transcript := newTestHub(t)
	if err := os.MkdirAll(filepath.Dir(transcript), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(transcript, []byte(`{"type":"ai-title","aiTitle":"Plan the admin backend"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	question := permissionInput(transcript)
	question.ToolName = "AskUserQuestion"
	question.ToolInput = json.RawMessage(`{"questions":[{"question":"Which framework?","header":"Framework","options":[{"label":"React"},{"label":"Vue"}],"multiSelect":false}]}`)
	result := requestInBackground(hub, question)
	permission := waitForPermission(t, hub)
	if permission.Agent != "claude" {
		t.Errorf("agent = %q, want claude for a chat with no recorded agent", permission.Agent)
	}
	if permission.SessionTitle != "Plan the admin backend" {
		t.Errorf("session title = %q, want the chat's title", permission.SessionTitle)
	}

	if err := hub.SaveDraft(permission.ID, map[string]string{"Which framework?": "Vue"}); err != nil {
		t.Fatal(err)
	}
	if draft := hub.Snapshot().Permissions[0].DraftAnswers; draft["Which framework?"] != "Vue" {
		t.Fatalf("draft = %v, want the saved answer", draft)
	}
	if err := hub.Answer(permission.ID, Reply{Choice: ChoiceAllow, Answers: map[string]string{"Which framework?": "Vue"}}); err != nil {
		t.Fatal(err)
	}
	<-result
	if err := hub.SaveDraft(permission.ID, map[string]string{}); err != ErrNoSuchPermission {
		t.Errorf("draft after answer: err = %v, want ErrNoSuchPermission", err)
	}
}

func TestDraftRefusedForCommands(t *testing.T) {
	hub, transcript := newTestHub(t)
	result := requestInBackground(hub, permissionInput(transcript))
	permission := waitForPermission(t, hub)
	var replyError ReplyError
	if err := hub.SaveDraft(permission.ID, map[string]string{"x": "y"}); !errors.As(err, &replyError) {
		t.Fatalf("draft on a command: err = %v, want ReplyError", err)
	}
	hub.Answer(permission.ID, Reply{Choice: ChoiceDeny})
	<-result
}
