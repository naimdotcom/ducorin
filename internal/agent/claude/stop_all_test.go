package claude

import (
	"testing"

	"ducorin/internal/hooks"
)

func TestStopAllInterruptsAndStopsProcesses(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	if stopped := fixture.runner.StopAll(); stopped != 0 {
		t.Fatalf("StopAll with nothing running = %d, want 0", stopped)
	}

	if err := fixture.runner.Send(testProject, testSession, text("slow")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "working", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool {
			return a.ducorin && lastActivity(a) == hooks.StatusWorking
		})
	})

	if stopped := fixture.runner.StopAll(); stopped != 1 {
		t.Fatalf("StopAll = %d, want 1", stopped)
	}
	eventually(t, "process exited and idle", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool {
			return !a.ducorin && lastActivity(a) == hooks.StatusIdle
		})
	})
}

func TestStopAllKeepsQueuedMessagesUnsent(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	if err := fixture.runner.Send(testProject, testSession, text("slow")); err != nil {
		t.Fatal(err)
	}
	if err := fixture.runner.Send(testProject, testSession, text("queued")); err != nil {
		t.Fatal(err)
	}

	fixture.runner.StopAll()

	eventually(t, "process gone with the message still queued", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool {
			return !a.ducorin && a.queue.Paused && len(a.queue.Items) == 1
		})
	})
}
