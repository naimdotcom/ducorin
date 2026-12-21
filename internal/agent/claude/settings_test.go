package claude

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ducorin/internal/agent"
	"ducorin/internal/hooks"
	"ducorin/internal/sessions"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNewSessionStartsWithItsSettings(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	session, err := fixture.runner.NewSession(testProject, agent.Settings{Model: "opus", Mode: "acceptEdits", Effort: "high"}, text("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if !uuidPattern.MatchString(session) {
		t.Errorf("session ID %q is not a UUID", session)
	}
	// The fake reports plan mode and a full model ID in its init message.
	eventually(t, "the init report", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return a.run.Mode == "plan" && a.run.ActiveModel == "claude-opus-4-8" })
	})
	logged, _ := os.ReadFile(fixture.logPath)
	_, arguments, _ := strings.Cut(string(logged), "\n")
	for _, want := range []string{"--session-id=" + session, "--model=opus", "--permission-mode=acceptEdits", "--effort=high", "--include-partial-messages"} {
		if !strings.Contains(arguments, want) {
			t.Errorf("arguments %q lack %q", arguments, want)
		}
	}
	if strings.Contains(arguments, "--resume") {
		t.Errorf("a new session resumed: %q", arguments)
	}
}

func TestConfigureRunningSessionSendsControlRequests(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	if err := fixture.runner.Send(testProject, testSession, text("hello")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the turn to end", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return a.ducorin && lastActivity(a) == hooks.StatusIdle })
	})
	if err := fixture.runner.Configure(testProject, testSession, agent.Settings{Model: "haiku", Mode: "acceptEdits", Effort: "max"}); err != nil {
		t.Fatal(err)
	}
	var controls []string
	eventually(t, "three control requests", func() bool {
		logged, _ := os.ReadFile(fixture.logPath + ".controls")
		controls = strings.Split(strings.TrimSpace(string(logged)), "\n")
		return len(controls) == 3
	})
	for _, want := range []string{`"model":"haiku"`, `"mode":"acceptEdits"`, `"effortLevel":"max"`} {
		if !slices.ContainsFunc(controls, func(line string) bool { return strings.Contains(line, want) }) {
			t.Errorf("control requests %q lack %s", controls, want)
		}
	}
}

func TestConfigureRefusesUnsafeOrUnknown(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	for _, settings := range []agent.Settings{{Mode: "bypassPermissions"}, {Mode: "dontAsk"}, {Model: "--dangerously-skip-permissions"}, {Effort: "huge"}} {
		if err := fixture.runner.Configure(testProject, testSession, settings); !errors.Is(err, agent.ErrInvalidSettings) {
			t.Errorf("configure %+v = %v, want ErrInvalidSettings", settings, err)
		}
	}
	if err := fixture.runner.Configure(testProject, "missing", agent.Settings{}); !errors.Is(err, sessions.ErrNotFound) {
		t.Errorf("configure unknown session = %v", err)
	}
	if _, err := fixture.runner.NewSession(testProject, agent.Settings{Mode: "bypassPermissions"}, text("hi")); !errors.Is(err, agent.ErrInvalidSettings) {
		t.Errorf("new session with bypass = %v", err)
	}
}

func TestConfigureStoppedSessionAppliesAtNextStart(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	if err := fixture.runner.Configure(testProject, testSession, agent.Settings{Model: "sonnet", Effort: "low"}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.runner.Send(testProject, testSession, text("hello")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the turn to end", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return a.ducorin && lastActivity(a) == hooks.StatusIdle })
	})
	logged, _ := os.ReadFile(fixture.logPath)
	if !strings.Contains(string(logged), "--model=sonnet") || !strings.Contains(string(logged), "--effort=low") {
		t.Errorf("arguments %q lack the stored settings", logged)
	}
}

func TestStreamReportsContextAndPreview(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	if err := fixture.runner.Send(testProject, testSession, text("stream")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the context report", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool {
			return a.run.ContextUsed == 1100 && a.run.ContextWindow == 200000 && a.run.Preview == ""
		})
	})
	previewed := fixture.attention.read(func(a *fakeAttention) bool {
		return slices.ContainsFunc(a.runs, func(run hooks.Run) bool { return run.Preview == "Hel" })
	})
	if !previewed {
		t.Error("the typing preview never reached the phone")
	}
}

func TestCapabilitiesLeaveOutAccountAndTerminalCommands(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	capabilities, err := fixture.runner.Capabilities(testProject)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(capabilities)
	if strings.Contains(string(encoded), "someone@example.com") {
		t.Errorf("capabilities carry the account: %s", encoded)
	}
	if len(capabilities.Commands) != 1 || capabilities.Commands[0].Name != "compact" {
		t.Errorf("commands = %+v, want only compact", capabilities.Commands)
	}
	if len(capabilities.Models) != 1 || capabilities.Models[0].Value != "opus" || !capabilities.Models[0].SupportsAutoMode {
		t.Errorf("models = %+v", capabilities.Models)
	}
}

func TestFilesSkipDependenciesAndRankNames(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	for _, name := range []string{"src/App.tsx", "src/apple/notes.md", "node_modules/app/index.js", "README.md"} {
		path := filepath.Join(fixture.folder, name)
		os.MkdirAll(filepath.Dir(path), 0o700)
		os.WriteFile(path, nil, 0o600)
	}
	files, err := fixture.runner.Files(testProject, "app")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"src/App.tsx", "src/apple/notes.md"}
	if !slices.Equal(files, want) {
		t.Errorf("files = %q, want %q", files, want)
	}
}

func TestMessageValidation(t *testing.T) {
	picture := agent.Image{MediaType: "image/png", Data: "iVBORw0KGgo="}
	cases := []struct {
		message agent.Message
		want    error
	}{
		{agent.Message{Images: []agent.Image{picture}}, nil},
		{agent.Message{Text: "look", Images: []agent.Image{{MediaType: "image/svg+xml", Data: "PHN2Zz4="}}}, agent.ErrInvalidImage},
		{agent.Message{Text: "look", Images: []agent.Image{{MediaType: "image/png", Data: "not base64!"}}}, agent.ErrInvalidImage},
		{agent.Message{Text: "look", Images: []agent.Image{picture, picture, picture, picture, picture}}, agent.ErrInvalidImage},
		{agent.Message{Text: " "}, agent.ErrEmptyMessage},
	}
	for _, each := range cases {
		if err := each.message.Validate(); !errors.Is(err, each.want) {
			t.Errorf("validate %+v = %v, want %v", each.message, err, each.want)
		}
	}
	encoded, _ := json.Marshal(newUserMessage(agent.Message{Text: "what is this?", Images: []agent.Image{picture}}))
	if !strings.Contains(string(encoded), `"content":[{"type":"image","source":{"type":"base64","media_type":"image/png"`) ||
		!strings.Contains(string(encoded), `{"type":"text","text":"what is this?"}`) {
		t.Errorf("message with a picture = %s", encoded)
	}
}
