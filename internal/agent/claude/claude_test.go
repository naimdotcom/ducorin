package claude

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ducorin/internal/agent"
	"ducorin/internal/hooks"
	"ducorin/internal/sessions"
)

// The test binary doubles as a fake claude: run with this variable set, it speaks stream-json instead of testing.
const fakeVariable = "DUCORIN_FAKE_CLAUDE_LOG"

func TestMain(m *testing.M) {
	if logPath := os.Getenv(fakeVariable); logPath != "" {
		fakeClaude(logPath)
		return
	}
	os.Exit(m.Run())
}

// fakeClaude answers each user message with an init and a result. "tool" first asks to run Bash,
// "slow" waits for an interrupt, "crash" fails, "stream" streams a reply. It answers initialize and
// get_usage, and appends every other control request's subtype to the log's ".controls" file.
func fakeClaude(logPath string) {
	folder, _ := os.Getwd()
	os.WriteFile(logPath, []byte(folder+"\n"+strings.Join(os.Args[1:], " ")), 0o600)
	input := bufio.NewScanner(os.Stdin)
	output := json.NewEncoder(os.Stdout)
	next := func() map[string]any {
		if !input.Scan() {
			os.Exit(0)
		}
		var message map[string]any
		json.Unmarshal(input.Bytes(), &message)
		return message
	}
	for {
		message := next()
		if message["type"] == "control_request" {
			request := message["request"].(map[string]any)
			if request["subtype"] == "initialize" {
				output.Encode(map[string]any{"type": "control_response", "response": map[string]any{
					"subtype": "success", "request_id": message["request_id"], "response": map[string]any{
						"commands": []any{map[string]any{"name": "compact", "description": "Compact"}, map[string]any{"name": "heapdump"}, map[string]any{"name": "__internal"}},
						"models":   []any{map[string]any{"value": "opus", "displayName": "Opus", "supportsAutoMode": true}},
						"account":  map[string]any{"email": "someone@example.com"},
					}}})
				continue
			}
			if request["subtype"] == "get_usage" {
				output.Encode(map[string]any{"type": "control_response", "response": map[string]any{
					"subtype": "success", "request_id": message["request_id"], "response": map[string]any{"subscription_type": "max"},
				}})
				continue
			}
			controls, _ := os.OpenFile(logPath+".controls", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			encoded, _ := json.Marshal(request)
			fmt.Fprintln(controls, string(encoded))
			controls.Close()
			continue
		}
		if message["type"] != "user" {
			continue
		}
		text, _ := message["message"].(map[string]any)["content"].(string)
		output.Encode(map[string]any{"type": "system", "subtype": "init", "model": "claude-opus-4-8", "permissionMode": "plan"})
		switch text {
		case "tool":
			output.Encode(map[string]any{"type": "control_request", "request_id": "r1", "request": map[string]any{
				"subtype": "can_use_tool", "tool_name": "Bash", "input": map[string]any{"command": "ls"},
			}})
			answer := next()
			decision, _ := json.Marshal(answer["response"].(map[string]any)["response"])
			output.Encode(map[string]any{"type": "result", "subtype": "success", "result": string(decision)})
		case "slow":
			for request := next(); request["type"] != "control_request"; request = next() {
			}
			output.Encode(map[string]any{"type": "result", "subtype": "error_during_execution", "is_error": true})
		case "stream":
			output.Encode(map[string]any{"type": "stream_event", "parent_tool_use_id": nil, "event": map[string]any{
				"type": "message_start", "message": map[string]any{"usage": map[string]any{"input_tokens": 10, "cache_read_input_tokens": 1000, "cache_creation_input_tokens": 90}}}})
			output.Encode(map[string]any{"type": "stream_event", "parent_tool_use_id": nil, "event": map[string]any{
				"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": "Hel"}}})
			output.Encode(map[string]any{"type": "result", "subtype": "success", "result": "Hello", "modelUsage": map[string]any{
				"claude-opus-4-8": map[string]any{"contextWindow": 200000}, "claude-haiku-4-5": map[string]any{"contextWindow": 1000000}}})
		case "crash":
			fmt.Fprintln(os.Stderr, "boom")
			os.Exit(3)
		case "fail":
			output.Encode(map[string]any{"type": "result", "subtype": "error_during_execution", "is_error": true})
		default:
			output.Encode(map[string]any{"type": "result", "subtype": "success", "result": "ok"})
		}
	}
}

type fakeAttention struct {
	mutex    sync.Mutex
	activity []hooks.Status
	ducorin  bool
	problem  string
	asked    []hooks.Input
	decision hooks.Decision
	hold     chan struct{}
	run      hooks.Run
	runs     []hooks.Run
	queue    hooks.QueueState
}

func (attention *fakeAttention) SetQueue(project, session string, queue hooks.QueueState) {
	attention.mutex.Lock()
	attention.queue = queue
	attention.mutex.Unlock()
}

func (attention *fakeAttention) SetRun(project, session string, run hooks.Run) {
	attention.mutex.Lock()
	attention.run = run
	attention.runs = append(attention.runs, run)
	attention.mutex.Unlock()
}

func (attention *fakeAttention) HoldForPhone(ctx context.Context, input hooks.Input) (hooks.Decision, bool) {
	attention.mutex.Lock()
	attention.asked = append(attention.asked, input)
	hold := attention.hold
	attention.mutex.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return hooks.Decision{}, false
		}
	}
	return attention.decision, true
}

func (attention *fakeAttention) SetActivity(project, session string, status hooks.Status) {
	attention.mutex.Lock()
	attention.activity = append(attention.activity, status)
	attention.mutex.Unlock()
}

func (attention *fakeAttention) SetDucorinProcess(project, session string, running bool) {
	attention.mutex.Lock()
	attention.ducorin = running
	attention.mutex.Unlock()
}

func (attention *fakeAttention) SetProblem(project, session, message string) {
	attention.mutex.Lock()
	attention.problem = message
	attention.mutex.Unlock()
}

func (attention *fakeAttention) read(look func(*fakeAttention) bool) bool {
	attention.mutex.Lock()
	defer attention.mutex.Unlock()
	return look(attention)
}

func eventually(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

type fixture struct {
	runner    *Runner
	attention *fakeAttention
	folder    string
	logPath   string
}

const testProject, testSession = "-work-app", "abc-123"

// newFixture makes a sessions folder with one session that ran in a project folder under root.
func newFixture(t *testing.T, allowedRoot func(root string) string) fixture {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	folder := filepath.Join(root, "work", "app")
	os.MkdirAll(folder, 0o700)
	projects := filepath.Join(root, "projects")
	os.MkdirAll(filepath.Join(projects, testProject), 0o700)
	line, _ := json.Marshal(map[string]any{"type": "user", "cwd": folder, "message": map[string]any{"role": "user", "content": "hi"}})
	os.WriteFile(filepath.Join(projects, testProject, testSession+".jsonl"), append(line, '\n'), 0o600)

	logPath := filepath.Join(root, "fake.log")
	t.Setenv(fakeVariable, logPath)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	attention := &fakeAttention{decision: hooks.Decision{Behavior: "allow"}}
	runner := New(sessions.NewLibrary(projects), attention, []string{allowedRoot(root)}, executable)
	return fixture{runner: runner, attention: attention, folder: folder, logPath: logPath}
}

func text(value string) agent.Message { return agent.Message{Text: value} }

func insideRoot(root string) string { return filepath.Join(root, "work") }

func lastActivity(attention *fakeAttention) hooks.Status {
	if len(attention.activity) == 0 {
		return ""
	}
	return attention.activity[len(attention.activity)-1]
}

func TestSendResumesInTheProjectFolder(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	if err := fixture.runner.Send(testProject, testSession, text("hello")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the turn to end", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return a.ducorin && lastActivity(a) == hooks.StatusIdle })
	})
	logged, _ := os.ReadFile(fixture.logPath)
	folder, arguments, _ := strings.Cut(string(logged), "\n")
	if folder != fixture.folder {
		t.Errorf("ran in %q, want %q", folder, fixture.folder)
	}
	for _, want := range []string{"--resume=" + testSession, "--permission-prompt-tool stdio", "--input-format stream-json"} {
		if !strings.Contains(arguments, want) {
			t.Errorf("arguments %q lack %q", arguments, want)
		}
	}
	if strings.Contains(arguments, "dangerously") || strings.Contains(arguments, "bypassPermissions") {
		t.Errorf("arguments skip permission checks: %q", arguments)
	}
}

func TestToolRequestGoesToThePhone(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	if err := fixture.runner.Send(testProject, testSession, text("tool")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the tool request", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return len(a.asked) == 1 && lastActivity(a) == hooks.StatusIdle })
	})
	asked := fixture.attention.asked[0]
	if asked.ToolName != "Bash" || asked.SessionID != testSession || !strings.HasSuffix(asked.TranscriptPath, testSession+".jsonl") {
		t.Errorf("asked %+v", asked)
	}
}

func TestInterrupt(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	if err := fixture.runner.Interrupt(testProject, testSession); !errors.Is(err, agent.ErrNotRunning) {
		t.Fatalf("interrupt with nothing running = %v", err)
	}
	if err := fixture.runner.Send(testProject, testSession, text("slow")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "working", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return lastActivity(a) == hooks.StatusWorking })
	})
	if err := fixture.runner.Interrupt(testProject, testSession); err != nil {
		t.Fatal(err)
	}
	eventually(t, "idle after the interrupt", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return lastActivity(a) == hooks.StatusIdle })
	})
}

func TestCrashIsReported(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	if err := fixture.runner.Send(testProject, testSession, text("crash")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the problem", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return !a.ducorin && strings.Contains(a.problem, "boom") })
	})
	// The next message starts a new process and clears the problem.
	if err := fixture.runner.Send(testProject, testSession, text("hello")); err != nil {
		t.Fatal(err)
	}
	if fixture.attention.read(func(a *fakeAttention) bool { return a.problem != "" }) {
		t.Error("problem not cleared by the next message")
	}
}

func TestFolderOutsideAllowedRoots(t *testing.T) {
	fixture := newFixture(t, func(root string) string { return filepath.Join(root, "elsewhere") })
	os.MkdirAll(filepath.Join(filepath.Dir(fixture.logPath), "elsewhere"), 0o700)
	if err := fixture.runner.Send(testProject, testSession, text("hello")); !errors.Is(err, agent.ErrOutsideRoots) {
		t.Fatalf("send = %v, want ErrOutsideRoots", err)
	}
}

func TestUnknownSession(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	for _, session := range []string{"missing", "../abc-123", "-abc"} {
		if err := fixture.runner.Send(testProject, session, text("hello")); !errors.Is(err, sessions.ErrNotFound) {
			t.Errorf("send to %q = %v, want ErrNotFound", session, err)
		}
	}
	if err := fixture.runner.Send(testProject, testSession, text("  \n")); !errors.Is(err, agent.ErrEmptyMessage) {
		t.Errorf("empty send = %v", err)
	}
}

func TestNextState(t *testing.T) {
	cases := []struct {
		from     state
		happened event
		want     state
	}{
		{stateIdle, eventTurnStarted, stateWorking},
		{stateWorking, eventTurnEnded, stateIdle},
		{stateWorking, eventStop, stateStopping},
		{stateStopping, eventTurnStarted, stateStopping},
	}
	for _, each := range cases {
		if got := nextState(each.from, each.happened); got != each.want {
			t.Errorf("%s + %d = %s, want %s", each.from, each.happened, got, each.want)
		}
	}
}

func TestChildEnvironmentEntrypoint(t *testing.T) {
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "sdk-cli")
	env := childEnvironment("/usr/bin")
	if len(env) == 0 || env[len(env)-1] != "CLAUDE_CODE_ENTRYPOINT=ducorin" {
		t.Fatalf("env = %v, want last entry CLAUDE_CODE_ENTRYPOINT=ducorin", env)
	}
	count := 0
	for _, entry := range env {
		if strings.HasPrefix(entry, "CLAUDE_CODE_ENTRYPOINT=") {
			count++
		}
	}
	if count != 1 {
		t.Errorf("CLAUDE_CODE_ENTRYPOINT count = %d, want 1", count)
	}
}

func TestChildEnvironmentReplacesCaseInsensitivePath(t *testing.T) {
	t.Setenv("Path", "/old/windows/path")
	env := childEnvironment("/new/path")
	pathCount := 0
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, "PATH") {
			pathCount++
			if entry != "PATH=/new/path" {
				t.Errorf("unexpected PATH entry %q", entry)
			}
		}
	}
	if pathCount != 1 {
		t.Errorf("PATH entry count = %d, want 1", pathCount)
	}
}
