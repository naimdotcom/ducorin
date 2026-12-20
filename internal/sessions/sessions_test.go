package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sampleSession = `{"type":"session-owner","sessionId":"s1"}
{"type":"user","uuid":"u1","cwd":"/Users/me/My Project","entrypoint":"claude-vscode","message":{"role":"user","content":"<ide_opened_file>The user opened main.go</ide_opened_file>Fix the bug please"}}
{"type":"assistant","uuid":"a1","message":{"model":"claude-x","content":[{"type":"thinking","thinking":""}]},"thinkingDurationMs":4200}
{"type":"assistant","uuid":"a2","message":{"content":[{"type":"tool_use","id":"t1","name":"Edit","input":{"file_path":"/x/main.go"}}]}}
{"type":"user","uuid":"u2","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]},"toolUseResult":{"structuredPatch":[{"oldStart":1,"oldLines":1,"newStart":1,"newLines":1,"lines":["-old","+new"]}]}}
{"type":"user","uuid":"u3","isMeta":true,"message":{"content":"hidden context"}}
{"type":"api-request-blob","hash":"abc"}
{"type":"brand-new-type","uuid":"n1"}
{"type":"ai-title","aiTitle":"Fix the parser bug"}
`

func writeSession(t *testing.T, root, project, session, content string) string {
	t.Helper()
	dir := filepath.Join(root, project)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, session+".jsonl")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadTranscript(t *testing.T) {
	path := writeSession(t, t.TempDir(), "-Users-me-My-Project", "s1", sampleSession)
	items, next, err := ReadTranscript(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if next != int64(len(sampleSession)) {
		t.Fatalf("next = %d, want %d", next, len(sampleSession))
	}

	var kinds []string
	for _, item := range items {
		kinds = append(kinds, item.Kind)
	}
	want := "user,thinking,tool_use,tool_result,raw"
	if got := strings.Join(kinds, ","); got != want {
		t.Fatalf("kinds = %s, want %s", got, want)
	}

	prompt := items[0]
	if prompt.Text != "Fix the bug please" || len(prompt.Chips) != 1 || prompt.Chips[0].Tag != "ide_opened_file" {
		t.Fatalf("prompt not split into text and chip: %+v", prompt)
	}
	if items[1].DurationMs != 4200 {
		t.Fatalf("thinking duration = %d", items[1].DurationMs)
	}
	if items[3].ToolUseID != "t1" || len(items[3].Patch) != 1 {
		t.Fatalf("tool result not linked or patch missing: %+v", items[3])
	}
	if items[4].Label != "brand-new-type" {
		t.Fatalf("unknown record should become a raw item, got %+v", items[4])
	}
}

func TestReadTranscriptSkipsUnfinishedLine(t *testing.T) {
	complete := `{"type":"user","uuid":"u1","message":{"content":"first"}}` + "\n"
	path := writeSession(t, t.TempDir(), "p", "s", complete+`{"type":"user","uuid":"u2","mess`)
	items, next, err := ReadTranscript(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || next != int64(len(complete)) {
		t.Fatalf("got %d items, next %d; the half-written line must wait for the next read", len(items), next)
	}
}

func TestListProjectsAndSessions(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, "-Users-me-My-Project", "s1", sampleSession)
	library := NewLibrary(root)

	projects, err := library.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || projects[0].Path != "/Users/me/My Project" || projects[0].Name != "My Project" {
		t.Fatalf("project path should come from cwd, got %+v", projects)
	}

	sessions, err := library.ListSessions("-Users-me-My-Project")
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].Title != "Fix the parser bug" || sessions[0].Source != "VS Code" {
		t.Fatalf("unexpected session summary: %+v", sessions)
	}
}

func TestSessionPathRefusesEscapes(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, "project", "good", "{}\n")
	outside := filepath.Join(t.TempDir(), "secret.jsonl")
	os.WriteFile(outside, []byte("{}\n"), 0o600)
	os.Symlink(outside, filepath.Join(root, "project", "linked.jsonl"))
	library := NewLibrary(root)

	if _, err := library.SessionPath("project", "good"); err != nil {
		t.Fatalf("good session refused: %v", err)
	}
	for _, attempt := range [][2]string{
		{"..", "good"}, {".", "good"}, {"project", ".."}, {"project", "../project/good"},
		{"project/../project", "good"}, {"project", "linked"},
	} {
		if _, err := library.SessionPath(attempt[0], attempt[1]); err == nil {
			t.Errorf("SessionPath(%q, %q) should be refused", attempt[0], attempt[1])
		}
	}
}

func TestSessionKey(t *testing.T) {
	root := filepath.Join(t.TempDir(), "projects")
	library := NewLibrary(root)
	project, session, ok := library.SessionKey(filepath.Join(root, "-Users-me-app", "abc-123.jsonl"))
	if !ok || project != "-Users-me-app" || session != "abc-123" {
		t.Errorf("got %q %q %v", project, session, ok)
	}
	for _, path := range []string{
		filepath.Join(root, "..", "x", "abc.jsonl"),
		filepath.Join(root, "p", "abc", "subagents", "agent.jsonl"),
		filepath.Join(root, "p", "abc.txt"),
		filepath.Join(root, "abc.jsonl"),
		"/etc/passwd",
		"",
	} {
		if _, _, ok := library.SessionKey(path); ok {
			t.Errorf("%q accepted", path)
		}
	}
}

func TestListProjectsNamesAgentsNewestFirst(t *testing.T) {
	root := t.TempDir()
	project := "-Users-me-My-Project"
	claudePath := writeSession(t, root, project, "claude-chat", sampleSession)
	writeSession(t, root, project, "codex-chat", `{"type":"agent-session","agent":"codex","agentSession":"c1","cwd":"/Users/me/My Project"}`+"\n")
	writeSession(t, root, project, "codex-again", `{"type":"agent-session","agent":"codex","agentSession":"c2","cwd":"/Users/me/My Project"}`+"\n")
	older := time.Now().Add(-time.Hour)
	if err := os.Chtimes(claudePath, older, older); err != nil {
		t.Fatal(err)
	}

	projects, err := NewLibrary(root).ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || strings.Join(projects[0].Agents, ",") != "codex,claude" {
		t.Fatalf("agents should be listed once each, newest first, got %+v", projects)
	}
}
