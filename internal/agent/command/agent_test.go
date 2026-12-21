package command

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"ducorin/internal/agent"
	"ducorin/internal/agent/shared"
	"ducorin/internal/hooks"
	"ducorin/internal/sessions"
)

// The test binary doubles as the CLI: started with this variable set, it answers and exits.
const fakeCLIVariable = "DUCORIN_FAKE_CLI"

func TestMain(testingMain *testing.M) {
	if os.Getenv(fakeCLIVariable) == "" {
		os.Exit(testingMain.Run())
	}
	input, _ := io.ReadAll(os.Stdin)
	said := strings.Join(os.Args[1:], " ") + string(input)
	switch {
	case strings.Contains(said, "crash"):
		fmt.Fprintln(os.Stderr, "out of quota")
		os.Exit(1)
	case strings.Contains(said, "wait"):
		fmt.Println("started")
		time.Sleep(time.Minute)
	default:
		fmt.Printf("\x1b[32mgot\x1b[0m %s\n", said)
	}
}

type fakeAttention struct {
	finished chan hooks.Input
	problems chan string
}

func (attention fakeAttention) HoldForPhone(context.Context, hooks.Input) (hooks.Decision, bool) {
	return hooks.Decision{}, false
}
func (attention fakeAttention) Handle(input hooks.Input) { attention.finished <- input }
func (attention fakeAttention) SetProblem(_, _, message string) {
	if message != "" {
		attention.problems <- message
	}
}
func (attention fakeAttention) SetActivity(string, string, hooks.Status) {}
func (attention fakeAttention) SetDucorinProcess(string, string, bool)   {}
func (attention fakeAttention) SetRun(string, string, hooks.Run)         {}

const testProject = "-test-project"

func newFixture(t *testing.T, resume bool, args ...string) (*Agent, fakeAttention, *sessions.Library) {
	t.Helper()
	folder, chats := t.TempDir(), t.TempDir()
	library := sessions.NewLibrary(t.TempDir())
	library.AddRoot(chats)
	// A project is known from a chat that was recorded in its folder.
	seed := shared.Transcript{Path: chats + "/" + testProject + "/seed.jsonl", Cwd: folder}
	if err := os.MkdirAll(chats+"/"+testProject, 0o700); err != nil {
		t.Fatal(err)
	}
	seed.Message("user", "seed")
	manifest := agent.Manifest{
		ID: "tool", Name: "Tool", Protocol: "command",
		Command:     agent.Program{Name: os.Args[0], Args: args},
		Environment: agent.Environment{Set: map[string]string{fakeCLIVariable: "1"}},
		Features: agent.Features{Resume: resume, Models: &agent.ChoiceFeature{From: "file", Choices: []agent.Choice{
			{ID: "small", Label: "Small"}, {ID: "large", Label: "Large"},
		}}},
	}
	attention := fakeAttention{finished: make(chan hooks.Input, 4), problems: make(chan string, 4)}
	driver := New(manifest, shared.Host{Library: library, Attention: attention, ChatsRoot: chats, AllowedRoots: []string{folder}})
	t.Cleanup(func() { driver.StopAll() })
	return driver, attention, library
}

func waitFor[T any](t *testing.T, values chan T) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(10 * time.Second):
		t.Fatal("nothing arrived")
		panic("unreachable")
	}
}

func TestMessageBecomesArgumentsAndTheReplyIsSaved(t *testing.T) {
	driver, attention, library := newFixture(t, true, "{session}", "{model}", "{prompt}")
	id, err := driver.NewSession(testProject, agent.Settings{}, agent.Message{Text: "-hello {model}"})
	if err != nil {
		t.Fatal(err)
	}
	finished := waitFor(t, attention.finished)
	// The first model is the default, a leading dash is kept from being an option, and the message is not expanded.
	want := "got " + id + " small  -hello {model}"
	if finished.LastAssistantMessage != want {
		t.Fatalf("reply = %q, want %q", finished.LastAssistantMessage, want)
	}
	if owner, _ := library.SessionAgent(testProject, id); owner != "tool" {
		t.Fatalf("chat belongs to %q", owner)
	}
	if err := driver.Send(testProject, id, agent.Message{Text: "again"}); err != nil {
		t.Fatal(err)
	}
	if reply := waitFor(t, attention.finished).LastAssistantMessage; !strings.Contains(reply, id+" small again") {
		t.Fatalf("second reply = %q", reply)
	}
	saved, err := os.ReadFile(finished.TranscriptPath)
	if err != nil || !strings.Contains(string(saved), "got "+id) {
		t.Fatalf("transcript = %s, %v", saved, err)
	}
}

func TestMessageGoesToStandardInputAndChatsThatCannotResumeSaySo(t *testing.T) {
	driver, attention, _ := newFixture(t, false, "run")
	id, err := driver.NewSession(testProject, agent.Settings{}, agent.Message{Text: "from stdin"})
	if err != nil {
		t.Fatal(err)
	}
	if reply := waitFor(t, attention.finished).LastAssistantMessage; reply != "got runfrom stdin" {
		t.Fatalf("reply = %q", reply)
	}
	if err := driver.Send(testProject, id, agent.Message{Text: "again"}); err != errNoResume {
		t.Fatalf("Send() = %v", err)
	}
}

func TestBusyStopAndCrash(t *testing.T) {
	driver, attention, _ := newFixture(t, true, "{session}")
	id, err := driver.NewSession(testProject, agent.Settings{}, agent.Message{Text: "wait"})
	if err != nil {
		t.Fatal(err)
	}
	if err := driver.Send(testProject, id, agent.Message{Text: "more"}); err != errBusy {
		t.Fatalf("Send() while busy = %v", err)
	}
	if err := driver.Interrupt(testProject, id); err != nil {
		t.Fatal(err)
	}
	if stopped := driver.StopAll(); stopped > 1 {
		t.Fatalf("stopped %d", stopped)
	}
	if err := driver.Send(testProject, id, agent.Message{Text: "crash"}); err != nil {
		t.Fatal(err)
	}
	if problem := waitFor(t, attention.problems); problem != "Tool: out of quota" {
		t.Fatalf("problem = %q", problem)
	}
}

func TestUnknownChoicesAreRefused(t *testing.T) {
	driver, _, _ := newFixture(t, false, "{model}")
	if _, err := driver.NewSession(testProject, agent.Settings{Model: "--evil"}, agent.Message{Text: "hi"}); err != agent.ErrInvalidSettings {
		t.Fatalf("NewSession() = %v", err)
	}
	if err := driver.Configure(testProject, "any", agent.Settings{Mode: "yolo"}); err != agent.ErrInvalidSettings {
		t.Fatalf("Configure() = %v", err)
	}
	capabilities, err := driver.Capabilities(testProject)
	if err != nil || !slices.EqualFunc(capabilities.Models, []string{"small", "large"}, func(model agent.Model, id string) bool { return model.Value == id }) {
		t.Fatalf("Capabilities() = %+v, %v", capabilities, err)
	}
}
