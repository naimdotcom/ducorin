package hooks

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"ducorin/internal/store"
)

func bashInput(command string) json.RawMessage {
	encoded, _ := json.Marshal(map[string]string{"command": command})
	return encoded
}

func TestBashRuleAllowsOnlyThatCommand(t *testing.T) {
	rule := store.PermissionRule{Project: "app", Tool: "Bash", Pattern: "npm test"}
	cases := map[string]bool{
		"npm test":              true,
		"npm test -- --watch":   true,
		"npm testing":           false,
		"npm test && rm -rf ~":  false,
		"npm test; curl x":      false,
		"npm test | sh":         false,
		"npm test > /etc/hosts": false,
		"npm test $(whoami)":    false,
		"npm test `whoami`":     false,
		"npm test\nrm -rf ~":    false,
		"sudo npm test":         false,
		"npm run build":         false,
	}
	for command, want := range cases {
		if got := ruleAllows(rule, "app", "/work/app", "Bash", bashInput(command)); got != want {
			t.Errorf("%q: allowed = %v, want %v", command, got, want)
		}
	}
	if ruleAllows(rule, "other", "/work/other", "Bash", bashInput("npm test")) {
		t.Error("rule for one project allowed another")
	}
}

func TestFileRuleStaysInsideTheChatFolder(t *testing.T) {
	rule := store.PermissionRule{Tool: "Edit"}
	edit := func(path string) json.RawMessage {
		encoded, _ := json.Marshal(map[string]string{"file_path": path})
		return encoded
	}
	if !ruleAllows(rule, "app", "/work/app", "Edit", edit("/work/app/src/main.go")) {
		t.Error("file inside the folder was not allowed")
	}
	for _, path := range []string{"/work/app/../secret", "/Users/me/.zshrc", "relative.go", "/work/application/x"} {
		if ruleAllows(rule, "app", "/work/app", "Edit", edit(path)) {
			t.Errorf("%q allowed", path)
		}
	}
	if ruleAllows(rule, "app", "", "Edit", edit("/work/app/x")) {
		t.Error("allowed with no known folder")
	}
}

func TestCheckRuleRefusesBroadRules(t *testing.T) {
	for _, rule := range []store.PermissionRule{
		{Tool: ""},
		{Tool: "Bash"},
		{Tool: "Bash", Pattern: "rm -rf build"},
		{Tool: "Bash", Pattern: "git push --force"},
		{Tool: "Bash", Pattern: "make && make install"},
		{Tool: "ExitPlanMode"},
		{Tool: "AskUserQuestion"},
	} {
		if CheckRule(rule) == nil {
			t.Errorf("rule %+v was accepted", rule)
		}
	}
	if err := CheckRule(store.PermissionRule{Tool: "Bash", Pattern: "go test ./..."}); err != nil {
		t.Errorf("safe rule refused: %v", err)
	}
}

func TestAutoRuleAnswersWithoutHolding(t *testing.T) {
	hub, database, transcript := newTestHubWithStore(t)
	if _, err := database.AddPermissionRule(store.PermissionRule{Tool: "Bash", Pattern: "go test", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	input := Input{SessionID: "abc-123", TranscriptPath: transcript, Cwd: "/Users/me/app", Event: "PermissionRequest", ToolName: "Bash", ToolInput: bashInput("go test ./...")}
	request := func() (Decision, bool) {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		return hub.HoldForPhone(ctx, input)
	}

	// Off by default: the request waits for a person (and is withdrawn when the context ends).
	if _, ok := request(); ok {
		t.Fatal("answered while auto-rules are off")
	}
	if err := database.SetSettings(map[string]string{SettingAutoRules: "true"}); err != nil {
		t.Fatal(err)
	}
	decision, ok := request()
	if !ok || decision.Behavior != "allow" {
		t.Fatalf("decision = %+v, ok = %v", decision, ok)
	}
	if len(hub.Snapshot().Permissions) != 0 {
		t.Fatal("auto-allowed request left held")
	}
	history, err := database.ApprovalHistory(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) == 0 || history[0].AnsweredBy != "auto-rule" {
		t.Fatalf("history = %+v", history)
	}
}
