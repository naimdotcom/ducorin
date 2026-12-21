package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ducorin/internal/agent"
	"ducorin/internal/hooks"
	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

func TestConfigurePersistsAcrossRunnerRestart(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	dbPath := filepath.Join(t.TempDir(), "ducorin.db")
	database, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	fixture.runner.SetStore(database)
	if err := fixture.runner.Configure(testProject, testSession, agent.Settings{Model: "sonnet", Mode: "acceptEdits", Effort: "high"}); err != nil {
		t.Fatal(err)
	}

	// Setting a stopped session updates the UI immediately without starting a process.
	got := fixture.attention.read(func(a *fakeAttention) bool {
		return a.run.Model == "sonnet" && a.run.Mode == "acceptEdits" && a.run.Effort == "high" && !a.ducorin
	})
	if !got {
		t.Fatalf("attention run = %+v, want sonnet/acceptEdits/high without running process", fixture.attention.run)
	}

	// Recreate the runner with the same database (simulating an app restart).
	projectsDir := filepath.Join(filepath.Dir(fixture.logPath), "projects")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	restartedAttention := &fakeAttention{decision: hooks.Decision{Behavior: "allow"}}
	restartedRunner := New(sessions.NewLibrary(projectsDir), restartedAttention, []string{filepath.Dir(fixture.folder)}, executable)
	restartedRunner.SetStore(database)

	reloaded := restartedAttention.read(func(a *fakeAttention) bool {
		return a.run == hooks.Run{Model: "sonnet", Mode: "acceptEdits", Effort: "high"}
	})
	if !reloaded {
		t.Fatalf("restarted attention run = %+v, want only persisted model/mode/effort", restartedAttention.run)
	}

	// Sending a message on the recreated runner starts Claude with the persisted settings.
	if err := restartedRunner.Send(testProject, testSession, text("hello")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the turn to end", func() bool {
		return restartedAttention.read(func(a *fakeAttention) bool { return a.ducorin && lastActivity(a) == hooks.StatusIdle })
	})
	logged, _ := os.ReadFile(fixture.logPath)
	for _, want := range []string{"--model=sonnet", "--permission-mode=acceptEdits", "--effort=high"} {
		if !strings.Contains(string(logged), want) {
			t.Errorf("arguments %q lack %q", logged, want)
		}
	}
}

func TestNewSessionPersistsAcrossRunnerRestart(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	dbPath := filepath.Join(t.TempDir(), "ducorin.db")
	database, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	fixture.runner.SetStore(database)
	sessionID, err := fixture.runner.NewSession(testProject, agent.Settings{Model: "opus", Mode: "acceptEdits", Effort: "medium"}, text("hello"))
	if err != nil {
		t.Fatal(err)
	}
	// fakeClaude reports permissionMode "plan" in its init message, which is an offered mode.
	eventually(t, "the init report", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return a.run.Mode == "plan" && a.run.ActiveModel == "claude-opus-4-8" })
	})

	projectsDir := filepath.Join(filepath.Dir(fixture.logPath), "projects")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	restartedAttention := &fakeAttention{decision: hooks.Decision{Behavior: "allow"}}
	restartedRunner := New(sessions.NewLibrary(projectsDir), restartedAttention, []string{filepath.Dir(fixture.folder)}, executable)
	restartedRunner.SetStore(database)

	reloaded := restartedAttention.read(func(a *fakeAttention) bool {
		return a.run == hooks.Run{Model: "opus", Mode: "plan", Effort: "medium"}
	})
	if !reloaded {
		t.Fatalf("restarted attention run for %s = %+v, want opus/plan/medium without live state", sessionID, restartedAttention.run)
	}
}

func TestUnofferedReportedModeIsNotPersisted(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	dbPath := filepath.Join(t.TempDir(), "ducorin.db")
	database, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	fixture.runner.SetStore(database)
	if err := fixture.runner.Configure(testProject, testSession, agent.Settings{Model: "opus", Mode: "plan", Effort: "high"}); err != nil {
		t.Fatal(err)
	}

	proc := &process{project: testProject, session: testSession, state: stateIdle}
	// bypassPermissions is not offered by Ducorin, so it must not overwrite the stored mode.
	fixture.runner.handle(proc, []byte(`{"type":"system","subtype":"init","model":"claude-opus-4-8","permissionMode":"bypassPermissions"}`))

	projectsDir := filepath.Join(filepath.Dir(fixture.logPath), "projects")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	restartedAttention := &fakeAttention{decision: hooks.Decision{Behavior: "allow"}}
	restartedRunner := New(sessions.NewLibrary(projectsDir), restartedAttention, []string{filepath.Dir(fixture.folder)}, executable)
	restartedRunner.SetStore(database)

	reloaded := restartedAttention.read(func(a *fakeAttention) bool {
		return a.run == hooks.Run{Model: "opus", Mode: "plan", Effort: "high"}
	})
	if !reloaded {
		t.Fatalf("restarted attention run = %+v, want plan mode preserved", restartedAttention.run)
	}
}

func TestChoosingDefaultsPersistsOverEarlierChoice(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	dbPath := filepath.Join(t.TempDir(), "ducorin.db")
	database, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	fixture.runner.SetStore(database)
	if err := fixture.runner.Configure(testProject, testSession, agent.Settings{Model: "opus", Mode: "plan", Effort: "high"}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.runner.Configure(testProject, testSession, agent.Settings{}); err != nil {
		t.Fatal(err)
	}

	projectsDir := filepath.Join(filepath.Dir(fixture.logPath), "projects")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	restartedAttention := &fakeAttention{decision: hooks.Decision{Behavior: "allow"}}
	restartedRunner := New(sessions.NewLibrary(projectsDir), restartedAttention, []string{filepath.Dir(fixture.folder)}, executable)
	restartedRunner.SetStore(database)

	if len(restartedAttention.runs) != 1 || restartedAttention.runs[0] != (hooks.Run{}) {
		t.Fatalf("restarted attention runs = %+v, want the explicit default choice", restartedAttention.runs)
	}
}
