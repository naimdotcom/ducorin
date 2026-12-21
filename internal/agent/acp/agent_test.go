package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ducorin/internal/agent"
	"ducorin/internal/agent/shared"
	"ducorin/internal/hooks"
	"ducorin/internal/sessions"
)

// The test binary doubles as the agent: started with this variable set, it speaks ACP and exits.
const fakeAgentVariable = "DUCORIN_FAKE_ACP_AGENT"

// The folder the fake agent says its outside chat was in.
const fakeFolderVariable = "DUCORIN_FAKE_ACP_FOLDER"

func TestMain(testingMain *testing.M) {
	if os.Getenv(fakeAgentVariable) != "" {
		runFakeAgent()
		return
	}
	os.Exit(testingMain.Run())
}

func runFakeAgent() {
	input := bufio.NewScanner(os.Stdin)
	input.Buffer(make([]byte, 64*1024), 1<<20)
	say := func(message map[string]any) {
		message["jsonrpc"] = "2.0"
		encoded, _ := json.Marshal(message)
		fmt.Println(string(encoded))
	}
	update := func(fields map[string]any) {
		say(map[string]any{"method": "session/update", "params": map[string]any{"sessionId": "fake-session", "update": fields}})
	}
	chunk := func(text string) {
		update(map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": text}})
	}
	setup := map[string]any{"sessionId": "fake-session", "configOptions": []map[string]any{
		{"id": "mode", "category": "mode", "currentValue": "yolo", "options": []map[string]any{{"value": "yolo", "name": "Yolo"}, {"value": "ask", "name": "Ask"}}},
		{"id": "model", "category": "model", "currentValue": "small", "options": []map[string]any{{"value": "small", "name": "Small"}, {"value": "large", "name": "Large"}}},
	}}
	var waitingPrompt json.RawMessage
	for input.Scan() {
		var message rpcMessage
		if json.Unmarshal(input.Bytes(), &message) != nil {
			continue
		}
		reply := func(result any) { say(map[string]any{"id": message.ID, "result": result}) }
		switch message.Method {
		case "initialize":
			reply(map[string]any{"protocolVersion": 1, "agentCapabilities": map[string]any{"loadSession": true, "sessionCapabilities": map[string]any{"list": map[string]any{}}}})
		case "session/list":
			reply(map[string]any{"sessions": []map[string]any{
				{"sessionId": "outside-1", "cwd": os.Getenv(fakeFolderVariable), "title": "From the terminal", "updatedAt": "2026-01-02T03:04:05Z"},
				{"sessionId": "empty", "cwd": os.Getenv(fakeFolderVariable), "title": ""},
				{"sessionId": "elsewhere", "cwd": "/", "title": "Other folder"},
			}})
		case "session/new":
			reply(setup)
		case "session/load":
			chunk("replayed history")
			if os.Getenv(fakeFolderVariable) != "" {
				update(map[string]any{"sessionUpdate": "user_message_chunk", "content": map[string]any{"type": "text", "text": "asked at the computer"}})
				update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "old-1", "kind": "execute", "title": "ls", "status": "pending"})
				chunk("answered there")
			}
			reply(setup)
		case "session/set_config_option":
			reply(map[string]any{})
		case "session/cancel":
			say(map[string]any{"id": waitingPrompt, "result": map[string]any{"stopReason": "cancelled"}})
		case "session/prompt":
			switch {
			case strings.Contains(string(message.Params), "crash"):
				fmt.Fprintln(os.Stderr, "out of quota")
				os.Exit(1)
			case strings.Contains(string(message.Params), "wait"):
				waitingPrompt = message.ID
			case strings.Contains(string(message.Params), "titled"):
				update(map[string]any{"sessionUpdate": "session_info_update", "title": "Named by the agent"})
				reply(map[string]any{"stopReason": "end_turn"})
			case strings.Contains(string(message.Params), "question"):
				update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "ask-call", "name": "ask_question", "kind": "other", "title": "Run ask_question", "status": "pending",
					"rawInput": map[string]any{"questions": []map[string]any{{"question": "Colour?", "options": []string{"Red", "Blue"}, "is_multi_select": false}}}})
				reply(map[string]any{"stopReason": "end_turn"})
			case strings.Contains(string(message.Params), "tool"):
				waitingPrompt = message.ID
				chunk("Let me check.")
				say(map[string]any{"id": "ask-1", "method": "session/request_permission", "params": map[string]any{
					"sessionId": "fake-session",
					"toolCall":  map[string]any{"toolCallId": "call-1", "kind": "execute", "title": "echo hi", "status": "pending"},
					"options":   []map[string]any{{"optionId": "yes", "kind": "allow_once"}, {"optionId": "no", "kind": "reject_once"}},
				}})
			default:
				chunk("Hello ")
				chunk("there.")
				reply(map[string]any{"stopReason": "end_turn"})
			}
		case "":
			// The answer to the permission request.
			status := "failed"
			if strings.Contains(string(message.Result), `"optionId":"yes"`) {
				status = "completed"
			}
			update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "call-1", "status": status,
				"content": []map[string]any{{"type": "content", "content": map[string]any{"type": "text", "text": "hi"}}}})
			say(map[string]any{"id": waitingPrompt, "result": map[string]any{"stopReason": "end_turn"}})
		}
	}
}

type fakeAttention struct {
	mutex    sync.Mutex
	asked    []hooks.Input
	finished chan hooks.Input
	idle     chan struct{}
	problems chan string
}

func (attention *fakeAttention) HoldForPhone(_ context.Context, input hooks.Input) (hooks.Decision, bool) {
	attention.mutex.Lock()
	attention.asked = append(attention.asked, input)
	attention.mutex.Unlock()
	if input.ToolName == "AskUserQuestion" {
		return hooks.Decision{Behavior: "allow", UpdatedInput: json.RawMessage(`{"answers":{"Colour?":"Blue"}}`)}, true
	}
	return hooks.Decision{Behavior: "allow"}, true
}

func (attention *fakeAttention) Handle(input hooks.Input) { attention.finished <- input }

func (attention *fakeAttention) SetActivity(_, _ string, status hooks.Status) {
	if status == hooks.StatusIdle {
		select {
		case attention.idle <- struct{}{}:
		default:
		}
	}
}

func (attention *fakeAttention) SetProblem(_, _, message string) {
	if message != "" {
		attention.problems <- message
	}
}

func (attention *fakeAttention) SetDucorinProcess(string, string, bool) {}
func (attention *fakeAttention) SetRun(string, string, hooks.Run)       {}

const testProject = "-test-project"

func newFixture(t *testing.T) (*Agent, *fakeAttention, *sessions.Library) {
	t.Helper()
	folder, claudeRoot, chatsRoot := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(claudeRoot, testProject), 0o700); err != nil {
		t.Fatal(err)
	}
	line, _ := json.Marshal(map[string]any{"type": "user", "cwd": folder, "message": map[string]any{"content": "earlier"}})
	if err := os.WriteFile(filepath.Join(claudeRoot, testProject, "claude-chat.jsonl"), append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	library := sessions.NewLibrary(claudeRoot)
	library.AddRoot(chatsRoot)
	attention := &fakeAttention{finished: make(chan hooks.Input, 8), idle: make(chan struct{}, 8), problems: make(chan string, 8)}
	manifest := agent.Manifest{
		ID: "fake", Name: "Fake", Protocol: "acp",
		Command:     agent.Program{Name: os.Args[0]},
		Environment: agent.Environment{Set: map[string]string{fakeAgentVariable: "1"}},
		Features:    agent.Features{Resume: true, Modes: &agent.ChoiceFeature{From: "agent", NeverOffer: []string{"yolo"}}},
	}
	driver := New(manifest, shared.Host{Library: library, Attention: attention, ChatsRoot: chatsRoot, AllowedRoots: []string{folder}})
	t.Cleanup(func() { driver.StopAll() })
	return driver, attention, library
}

func receive[T any](t *testing.T, channel chan T) T {
	t.Helper()
	select {
	case value := <-channel:
		return value
	case <-time.After(15 * time.Second):
		t.Fatal("nothing arrived")
		panic("unreachable")
	}
}

func chatItems(t *testing.T, library *sessions.Library, session string) []sessions.Item {
	t.Helper()
	path, err := library.SessionPath(testProject, session)
	if err != nil {
		t.Fatal(err)
	}
	items, _, err := sessions.ReadTranscript(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func kinds(items []sessions.Item) string {
	var found []string
	for _, item := range items {
		found = append(found, item.Kind)
	}
	return strings.Join(found, " ")
}

func TestChatWithApprovalAndReopen(t *testing.T) {
	driver, attention, library := newFixture(t)
	session, err := driver.NewSession(testProject, agent.Settings{Model: "large"}, agent.Message{Text: "use a tool"})
	if err != nil {
		t.Fatal(err)
	}
	finished := receive(t, attention.finished)
	if project, id, ok := library.SessionKey(finished.TranscriptPath); !ok || project != testProject || id != session {
		t.Fatalf("the finished chat is not recognised: %s", finished.TranscriptPath)
	}
	items := chatItems(t, library, session)
	if got, want := kinds(items), "user assistant tool_use tool_result"; got != want {
		t.Fatalf("items = %q, want %q", got, want)
	}
	if len(attention.asked) != 1 || attention.asked[0].ToolName != "Bash" || !strings.Contains(string(attention.asked[0].ToolInput), "echo hi") {
		t.Fatalf("asked = %+v", attention.asked)
	}
	if items[3].IsError {
		t.Fatal("the allowed tool is shown as failed")
	}
	// The agent started in a mode Ducorin never offers, so another one was chosen.
	if chat := driver.live(testProject + "/" + session); chat.options[categoryMode].CurrentValue != "ask" || chat.run.ActiveModel != "Large" {
		t.Fatalf("mode = %q, model = %q", chat.options[categoryMode].CurrentValue, chat.run.ActiveModel)
	}
	if owner, _ := library.SessionAgent(testProject, session); owner != "fake" {
		t.Fatalf("owner = %q", owner)
	}

	driver.StopAll()
	for driver.live(testProject+"/"+session) != nil {
		time.Sleep(10 * time.Millisecond)
	}
	if err := driver.Send(testProject, session, agent.Message{Text: "again"}); err != nil {
		t.Fatal(err)
	}
	receive(t, attention.finished)
	items = chatItems(t, library, session)
	if got, want := kinds(items), "user assistant tool_use tool_result user assistant"; got != want {
		t.Fatalf("items after reopening = %q, want %q", got, want)
	}
	if items[5].Text != "Hello there." {
		t.Fatalf("reply = %q", items[5].Text)
	}
}

func TestAskQuestionIsHeldAndAnsweredAsTheNextMessage(t *testing.T) {
	driver, attention, library := newFixture(t)
	session, err := driver.NewSession(testProject, agent.Settings{}, agent.Message{Text: "ask me a question"})
	if err != nil {
		t.Fatal(err)
	}
	receive(t, attention.finished)
	if len(attention.asked) != 1 || attention.asked[0].ToolName != "AskUserQuestion" {
		t.Fatalf("asked = %+v", attention.asked)
	}
	if !strings.Contains(string(attention.asked[0].ToolInput), `"label":"Blue"`) {
		t.Fatalf("the question was not shown with its options: %s", attention.asked[0].ToolInput)
	}
	var answers []string
	for _, item := range chatItems(t, library, session) {
		if item.Kind == "user" {
			answers = append(answers, item.Text)
		}
	}
	if len(answers) != 2 || !strings.Contains(answers[1], "Colour? Blue") {
		t.Fatalf("user messages = %q", answers)
	}
}

func TestAgentTitleReplacesFirstPrompt(t *testing.T) {
	driver, attention, library := newFixture(t)
	session, err := driver.NewSession(testProject, agent.Settings{}, agent.Message{Text: "make a titled chat please"})
	if err != nil {
		t.Fatal(err)
	}
	receive(t, attention.finished)
	if title := library.SessionTitle(testProject, session); title != "Named by the agent" {
		t.Fatalf("title = %q", title)
	}
}

func TestBusyStopAndCrash(t *testing.T) {
	driver, attention, _ := newFixture(t)
	session, err := driver.NewSession(testProject, agent.Settings{}, agent.Message{Text: "wait"})
	if err != nil {
		t.Fatal(err)
	}
	if err := driver.Send(testProject, session, agent.Message{Text: "more"}); err != errBusy {
		t.Fatalf("second message: %v", err)
	}
	if err := driver.Interrupt(testProject, session); err != nil {
		t.Fatal(err)
	}
	receive(t, attention.idle)
	select {
	case finished := <-attention.finished:
		t.Fatalf("a stopped turn was announced as finished: %+v", finished)
	default:
	}
	for driver.live(testProject + "/" + session).isWorking() {
		time.Sleep(10 * time.Millisecond)
	}
	if err := driver.Send(testProject, session, agent.Message{Text: "crash"}); err != nil {
		t.Fatal(err)
	}
	for {
		if problem := receive(t, attention.problems); strings.Contains(problem, "out of quota") {
			return
		}
	}
}

func TestRefusedSettingsAndFolders(t *testing.T) {
	driver, _, library := newFixture(t)
	if _, err := driver.NewSession(testProject, agent.Settings{Mode: "yolo"}, agent.Message{Text: "hi"}); err != agent.ErrInvalidSettings {
		t.Fatalf("forbidden mode: %v", err)
	}
	if _, err := driver.NewSession(testProject, agent.Settings{Model: "huge"}, agent.Message{Text: "hi"}); err != agent.ErrInvalidSettings {
		t.Fatalf("unknown model: %v", err)
	}
	driver.host.AllowedRoots = []string{t.TempDir()}
	if _, err := driver.NewSession(testProject, agent.Settings{}, agent.Message{Text: "hi"}); err != agent.ErrOutsideRoots {
		t.Fatalf("folder outside the allowed roots: %v", err)
	}
	listed, err := library.ListSessions(testProject)
	if err != nil || len(listed) != 1 {
		t.Fatalf("refused chats left files behind: %v %v", listed, err)
	}
}

func TestCapabilities(t *testing.T) {
	driver, _, _ := newFixture(t)
	capabilities, err := driver.Capabilities(testProject)
	if err != nil {
		t.Fatal(err)
	}
	if len(capabilities.Models) != 2 || len(capabilities.Modes) != 1 || capabilities.Modes[0].ID != "ask" {
		t.Fatalf("capabilities = %+v", capabilities)
	}
}

func TestModesThatSkipApprovalsStayHiddenWithoutBeingListed(t *testing.T) {
	for _, mode := range []string{"agent-full-access", "YOLO", "bypassPermissions", "dangerously-skip"} {
		if !agent.ForbiddenMode(mode, nil) {
			t.Errorf("%q would be offered", mode)
		}
	}
	for _, mode := range []string{"read-only", "workspace-write", "agent", "auto", "plan", "accept-edits"} {
		if agent.ForbiddenMode(mode, nil) {
			t.Errorf("%q would be hidden", mode)
		}
	}
}

func TestOutsideChatsAreListedAndImported(t *testing.T) {
	driver, _, library := newFixture(t)
	folder, err := driver.host.ProjectFolder(testProject)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeFolderVariable, folder)
	outside, err := driver.OutsideChats(testProject)
	if err != nil || len(outside) != 1 || outside[0].ID != "outside-1" {
		t.Fatalf("OutsideChats() = %+v, %v", outside, err)
	}
	if _, err := driver.Import(testProject, "elsewhere"); err != errNotOnChat {
		t.Fatalf("Import() of another folder's chat = %v", err)
	}
	id, err := driver.Import(testProject, "outside-1")
	if err != nil {
		t.Fatal(err)
	}
	path, err := library.SessionPath(testProject, id)
	if err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(path)
	for _, want := range []string{`"imported":true`, "asked at the computer", "answered there", `"tool_result"`} {
		if !strings.Contains(string(saved), want) {
			t.Errorf("transcript lacks %s: %s", want, saved)
		}
	}
	if strings.Index(string(saved), "asked at the computer") > strings.Index(string(saved), "answered there") {
		t.Error("the question is saved after its answer")
	}
	sessions, err := library.ListSessions(testProject)
	if err != nil {
		t.Fatal(err)
	}
	for _, session := range sessions {
		if session.ID == id && (session.Title != "From the terminal" || session.Source != "Computer" || session.Agent != "fake") {
			t.Errorf("session = %+v", session)
		}
	}
	if left, _ := driver.OutsideChats(testProject); len(left) != 0 {
		t.Errorf("still listed outside: %+v", left)
	}
}
