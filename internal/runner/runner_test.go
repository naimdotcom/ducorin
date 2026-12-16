package runner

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

	"tether/internal/hooks"
	"tether/internal/sessions"
)

// The test binary doubles as a fake claude: run with this variable set, it speaks stream-json instead of testing.
const fakeVariable = "TETHER_FAKE_CLAUDE_LOG"

func TestMain(m *testing.M) {
	if logPath := os.Getenv(fakeVariable); logPath != "" {
		fakeClaude(logPath)
		return
	}
	os.Exit(m.Run())
}

// fakeClaude answers each user message with an init and a result. "tool" first asks to run Bash,
// "slow" waits for an interrupt, "crash" fails.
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
		if message["type"] != "user" {
			continue
		}
		text := message["message"].(map[string]any)["content"].(string)
		output.Encode(map[string]any{"type": "system", "subtype": "init"})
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
		case "crash":
			fmt.Fprintln(os.Stderr, "boom")
			os.Exit(3)
		default:
			output.Encode(map[string]any{"type": "result", "subtype": "success", "result": "ok"})
		}
	}
}

type fakeAttention struct {
	mutex    sync.Mutex
	activity []hooks.Status
	tether   bool
	problem  string
	asked    []hooks.Input
	decision hooks.Decision
}

func (attention *fakeAttention) HoldForPhone(ctx context.Context, input hooks.Input) (hooks.Decision, bool) {
	attention.mutex.Lock()
	attention.asked = append(attention.asked, input)
	attention.mutex.Unlock()
	return attention.decision, true
}

func (attention *fakeAttention) SetActivity(project, session string, status hooks.Status) {
	attention.mutex.Lock()
	attention.activity = append(attention.activity, status)
	attention.mutex.Unlock()
}

func (attention *fakeAttention) SetTetherProcess(project, session string, running bool) {
	attention.mutex.Lock()
	attention.tether = running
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

func insideRoot(root string) string { return filepath.Join(root, "work") }

func lastActivity(attention *fakeAttention) hooks.Status {
	if len(attention.activity) == 0 {
		return ""
	}
	return attention.activity[len(attention.activity)-1]
}

func TestSendResumesInTheProjectFolder(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	if err := fixture.runner.Send(testProject, testSession, "hello"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the turn to end", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return a.tether && lastActivity(a) == hooks.StatusIdle })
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
	if err := fixture.runner.Send(testProject, testSession, "tool"); err != nil {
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
	if err := fixture.runner.Interrupt(testProject, testSession); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("interrupt with nothing running = %v", err)
	}
	if err := fixture.runner.Send(testProject, testSession, "slow"); err != nil {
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
	if err := fixture.runner.Send(testProject, testSession, "crash"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the problem", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return !a.tether && strings.Contains(a.problem, "boom") })
	})
	// The next message starts a new process and clears the problem.
	if err := fixture.runner.Send(testProject, testSession, "hello"); err != nil {
		t.Fatal(err)
	}
	if fixture.attention.read(func(a *fakeAttention) bool { return a.problem != "" }) {
		t.Error("problem not cleared by the next message")
	}
}

func TestFolderOutsideAllowedRoots(t *testing.T) {
	fixture := newFixture(t, func(root string) string { return filepath.Join(root, "elsewhere") })
	os.MkdirAll(filepath.Join(filepath.Dir(fixture.logPath), "elsewhere"), 0o700)
	if err := fixture.runner.Send(testProject, testSession, "hello"); !errors.Is(err, ErrOutsideRoots) {
		t.Fatalf("send = %v, want ErrOutsideRoots", err)
	}
}

func TestUnknownSession(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	for _, session := range []string{"missing", "../abc-123", "-abc"} {
		if err := fixture.runner.Send(testProject, session, "hello"); !errors.Is(err, sessions.ErrNotFound) {
			t.Errorf("send to %q = %v, want ErrNotFound", session, err)
		}
	}
	if err := fixture.runner.Send(testProject, testSession, "  \n"); !errors.Is(err, ErrEmptyMessage) {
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
