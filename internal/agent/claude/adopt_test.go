package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ducorin/internal/agent"
	"ducorin/internal/hooks"
	"ducorin/internal/store"
)

func writeTranscript(t *testing.T, fixture fixture, lines ...string) {
	t.Helper()
	path := filepath.Join(fixture.runner.library.Root(), testProject, testSession+".jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func openTestDB(t *testing.T) *store.Store {
	t.Helper()
	database, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func TestAdoptNothingSavedAdoptsTranscript(t *testing.T) {
	f := newFixture(t, insideRoot)
	writeTranscript(t, f,
		`{"type":"user","cwd":"`+f.folder+`","permissionMode":"plan","message":{"role":"user","content":"hi"}}`,
		`{"type":"assistant","timestamp":"2026-12-16T17:01:52.375Z","entrypoint":"claude-vscode","effort":"medium","requestedModel":"claude-sonnet-5-5","message":{"model":"claude-sonnet-5-5"}}`,
	)

	f.runner.Adopt(testProject, testSession)
	got := f.attention.read(func(a *fakeAttention) bool {
		return a.run.Model == "claude-sonnet-5-5" && a.run.Mode == "plan" && a.run.Effort == "medium" && a.run.ActiveModel == "claude-sonnet-5-5"
	})
	if !got {
		t.Fatalf("adopted run = %+v", f.attention.run)
	}

	if err := f.runner.Send(testProject, testSession, text("hello")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the turn to end", func() bool {
		return f.attention.read(func(a *fakeAttention) bool { return a.ducorin && lastActivity(a) == hooks.StatusIdle })
	})
	logged, _ := os.ReadFile(f.logPath)
	for _, want := range []string{"--model=claude-sonnet-5-5", "--permission-mode=plan", "--effort=medium"} {
		if !strings.Contains(string(logged), want) {
			t.Errorf("arguments %q lack %q", logged, want)
		}
	}
}

func TestAdoptSavedPlusNewerDucorinTurnSavedWins(t *testing.T) {
	f := newFixture(t, insideRoot)
	f.runner.SetStore(openTestDB(t))
	if err := f.runner.Configure(testProject, testSession, agent.Settings{Model: "opus", Mode: "acceptEdits", Effort: "high"}); err != nil {
		t.Fatal(err)
	}

	newer := time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano)
	writeTranscript(t, f,
		`{"type":"user","cwd":"`+f.folder+`","permissionMode":"plan","message":{"role":"user","content":"hi"}}`,
		`{"type":"assistant","timestamp":"`+newer+`","entrypoint":"ducorin","effort":"low","requestedModel":"claude-sonnet-5-5","message":{"model":"claude-sonnet-5-5"}}`,
	)

	f.runner.Adopt(testProject, testSession)
	ok := f.attention.read(func(a *fakeAttention) bool {
		return a.run.Model == "opus" && a.run.Mode == "acceptEdits" && a.run.Effort == "high"
	})
	if !ok {
		t.Fatalf("saved settings should win over newer ducorin turn, got %+v", f.attention.run)
	}
}

func TestAdoptSavedPlusNewerVSCodeTurnTranscriptWins(t *testing.T) {
	f := newFixture(t, insideRoot)
	f.runner.SetStore(openTestDB(t))
	if err := f.runner.Configure(testProject, testSession, agent.Settings{Model: "opus", Mode: "acceptEdits", Effort: "high"}); err != nil {
		t.Fatal(err)
	}

	newer := time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano)
	writeTranscript(t, f,
		`{"type":"user","cwd":"`+f.folder+`","permissionMode":"plan","message":{"role":"user","content":"hi"}}`,
		`{"type":"assistant","timestamp":"`+newer+`","entrypoint":"claude-vscode","effort":"medium","requestedModel":"claude-sonnet-5-5","message":{"model":"claude-sonnet-5-5"}}`,
	)

	f.runner.Adopt(testProject, testSession)
	ok := f.attention.read(func(a *fakeAttention) bool {
		return a.run.Model == "claude-sonnet-5-5" && a.run.Mode == "plan" && a.run.Effort == "medium"
	})
	if !ok {
		t.Fatalf("newer vscode turn should win, got %+v", f.attention.run)
	}
}

func TestAdoptSavedAllDefaultPlusOlderTurnsStaysDefault(t *testing.T) {
	f := newFixture(t, insideRoot)
	writeTranscript(t, f,
		`{"type":"user","cwd":"`+f.folder+`","permissionMode":"plan","message":{"role":"user","content":"hi"}}`,
		`{"type":"assistant","timestamp":"2020-01-01T00:00:00Z","entrypoint":"claude-vscode","effort":"high","requestedModel":"claude-sonnet-5-5","message":{"model":"claude-sonnet-5-5"}}`,
	)
	f.runner.SetStore(openTestDB(t))
	if err := f.runner.Configure(testProject, testSession, agent.Settings{}); err != nil {
		t.Fatal(err)
	}

	f.runner.Adopt(testProject, testSession)
	ok := f.attention.read(func(a *fakeAttention) bool {
		return a.run.Model == "" && a.run.Mode == "" && a.run.Effort == "" && a.run.ActiveModel == "claude-sonnet-5-5"
	})
	if !ok {
		t.Fatalf("explicit default should stick over older turns, got %+v", f.attention.run)
	}
}

func TestAdoptRestartKeepsBehaviour(t *testing.T) {
	f := newFixture(t, insideRoot)
	db := openTestDB(t)
	f.runner.SetStore(db)
	if err := f.runner.Configure(testProject, testSession, agent.Settings{}); err != nil {
		t.Fatal(err)
	}

	writeTranscript(t, f,
		`{"type":"user","cwd":"`+f.folder+`","permissionMode":"plan","message":{"role":"user","content":"hi"}}`,
		`{"type":"assistant","timestamp":"2020-01-01T00:00:00Z","entrypoint":"claude-vscode","effort":"high","requestedModel":"claude-sonnet-5-5","message":{"model":"claude-sonnet-5-5"}}`,
	)

	attention2 := &fakeAttention{decision: hooks.Decision{Behavior: "allow"}}
	runner2 := New(f.runner.library, attention2, f.runner.allowedRoots, f.runner.claudePath)
	runner2.SetStore(db)
	runner2.Adopt(testProject, testSession)

	ok := attention2.read(func(a *fakeAttention) bool {
		return a.run.Model == "" && a.run.Mode == "" && a.run.Effort == "" && a.run.ActiveModel == "claude-sonnet-5-5"
	})
	if !ok {
		t.Fatalf("after restart, explicit default should still stick, got %+v", attention2.run)
	}

	newer := time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano)
	writeTranscript(t, f,
		`{"type":"user","cwd":"`+f.folder+`","permissionMode":"auto","message":{"role":"user","content":"hi"}}`,
		`{"type":"assistant","timestamp":"`+newer+`","entrypoint":"claude-vscode","effort":"low","requestedModel":"claude-opus-4-8","message":{"model":"claude-opus-4-8"}}`,
	)
	runner2.Adopt(testProject, testSession)
	ok = attention2.read(func(a *fakeAttention) bool {
		return a.run.Model == "claude-opus-4-8" && a.run.Mode == "auto" && a.run.Effort == "low"
	})
	if !ok {
		t.Fatalf("after restart, newer vscode turn should adopt, got %+v", attention2.run)
	}
}

func TestAdoptUnofferedModeNotAdopted(t *testing.T) {
	f := newFixture(t, insideRoot)
	writeTranscript(t, f,
		`{"type":"user","cwd":"`+f.folder+`","permissionMode":"bypassPermissions","message":{"role":"user","content":"hi"}}`,
		`{"type":"assistant","timestamp":"2026-12-16T17:01:52.375Z","entrypoint":"cli","effort":"medium","requestedModel":"claude-sonnet-5-5","message":{"model":"claude-sonnet-5-5"}}`,
	)

	f.runner.Adopt(testProject, testSession)
	ok := f.attention.read(func(a *fakeAttention) bool {
		return a.run.Model == "claude-sonnet-5-5" && a.run.Mode == "" && a.run.Effort == "medium"
	})
	if !ok {
		t.Fatalf("bypassPermissions must not be adopted, got %+v", f.attention.run)
	}
}

func TestSavedSettingsOfAnotherAgentsChatAreNotLoaded(t *testing.T) {
	f := newFixture(t, insideRoot)
	const otherSession = "other-agent-chat"
	header := `{"type":"agent-session","agent":"antigravity","agentSession":"x","cwd":"` + f.folder + `"}` + "\n"
	path := filepath.Join(filepath.Dir(filepath.Dir(f.folder)), "projects", testProject, otherSession+".jsonl")
	if err := os.WriteFile(path, []byte(header), 0o600); err != nil {
		t.Fatal(err)
	}
	db := openTestDB(t)
	if err := db.SetChatRunSettings(testProject, otherSession, "gemini-helium", "auto", "medium", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := db.SetChatRunSettings(testProject, testSession, "claude-sonnet-5-5", "plan", "low", time.Now()); err != nil {
		t.Fatal(err)
	}
	f.runner.SetStore(db)
	f.runner.mutex.Lock()
	_, loadedOther := f.runner.runs[testProject+"/"+otherSession]
	own := f.runner.runs[testProject+"/"+testSession]
	f.runner.mutex.Unlock()
	if loadedOther {
		t.Fatal("another agent's chat settings were loaded as a Claude run")
	}
	if own.Model != "claude-sonnet-5-5" {
		t.Fatalf("Claude's own chat settings were not loaded: %+v", own)
	}
}
