package claude

import (
	"errors"
	"testing"

	"ducorin/internal/agent"
	"ducorin/internal/hooks"
)

func TestQueueAutoSendsOnTurnEndAndAllowsRemove(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	hold := make(chan struct{})
	fixture.attention.hold = hold

	if err := fixture.runner.Send(testProject, testSession, text("tool")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "tool request to block", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return len(a.asked) == 1 })
	})

	if err := fixture.runner.Send(testProject, testSession, text("second")); err != nil {
		t.Fatal(err)
	}
	if err := fixture.runner.Send(testProject, testSession, text("third")); err != nil {
		t.Fatal(err)
	}

	var secondID, thirdID string
	eventually(t, "two queued items", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool {
			if len(a.queue.Items) != 2 || a.queue.Paused {
				return false
			}
			secondID = a.queue.Items[0].ID
			thirdID = a.queue.Items[1].ID
			return a.queue.Items[0].Text == "second" && a.queue.Items[1].Text == "third"
		})
	})

	if err := fixture.runner.RemoveQueued(testProject, testSession, thirdID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.runner.RemoveQueued(testProject, testSession, "missing"); !errors.Is(err, agent.ErrQueueItemNotFound) {
		t.Fatalf("remove missing = %v, want ErrQueueItemNotFound", err)
	}
	if !fixture.attention.read(func(a *fakeAttention) bool {
		return len(a.queue.Items) == 1 && a.queue.Items[0].ID == secondID
	}) {
		t.Fatalf("unexpected queue after remove: %+v", fixture.attention.queue)
	}

	close(hold)
	eventually(t, "queued message to run and finish", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool {
			return len(a.queue.Items) == 0 && lastActivity(a) == hooks.StatusIdle
		})
	})
}

func TestQueuePausesOnInterruptAndResumesWithSendNext(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	if err := fixture.runner.Send(testProject, testSession, text("slow")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "working", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return lastActivity(a) == hooks.StatusWorking })
	})

	if err := fixture.runner.Send(testProject, testSession, text("after-stop")); err != nil {
		t.Fatal(err)
	}
	if err := fixture.runner.Interrupt(testProject, testSession); err != nil {
		t.Fatal(err)
	}
	eventually(t, "idle with paused queue", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool {
			return lastActivity(a) == hooks.StatusIdle && a.queue.Paused && len(a.queue.Items) == 1
		})
	})

	if err := fixture.runner.SendNext(testProject, testSession); err != nil {
		t.Fatal(err)
	}
	eventually(t, "resumed item to finish", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool {
			return len(a.queue.Items) == 0 && lastActivity(a) == hooks.StatusIdle
		})
	})
}

func TestQueuePausesOnErrorAndClearDropsIt(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	hold := make(chan struct{})
	fixture.attention.hold = hold

	if err := fixture.runner.Send(testProject, testSession, text("tool")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "tool request to block", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return len(a.asked) == 1 })
	})

	if err := fixture.runner.Send(testProject, testSession, text("fail")); err != nil {
		t.Fatal(err)
	}
	if err := fixture.runner.Send(testProject, testSession, text("after-fail")); err != nil {
		t.Fatal(err)
	}
	close(hold)

	eventually(t, "queue paused after error result", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool {
			return lastActivity(a) == hooks.StatusIdle && a.queue.Paused && len(a.queue.Items) == 1 && a.queue.Items[0].Text == "after-fail"
		})
	})

	fixture.runner.ClearQueue(testProject, testSession)
	if !fixture.attention.read(func(a *fakeAttention) bool { return len(a.queue.Items) == 0 && !a.queue.Paused }) {
		t.Fatalf("queue not cleared: %+v", fixture.attention.queue)
	}
	if err := fixture.runner.SendNext(testProject, testSession); !errors.Is(err, agent.ErrQueueEmpty) {
		t.Fatalf("SendNext on empty queue = %v, want ErrQueueEmpty", err)
	}
}

func TestQueuePausesOnProcessCrashAndResumesOnSendNext(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	hold := make(chan struct{})
	fixture.attention.hold = hold

	if err := fixture.runner.Send(testProject, testSession, text("tool")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "tool request to block", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool { return len(a.asked) == 1 })
	})

	if err := fixture.runner.Send(testProject, testSession, text("crash")); err != nil {
		t.Fatal(err)
	}
	if err := fixture.runner.Send(testProject, testSession, text("after-crash")); err != nil {
		t.Fatal(err)
	}
	close(hold)

	eventually(t, "process crash pauses remaining queue", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool {
			return !a.ducorin && a.queue.Paused && len(a.queue.Items) == 1 && a.queue.Items[0].Text == "after-crash"
		})
	})

	if err := fixture.runner.SendNext(testProject, testSession); err != nil {
		t.Fatal(err)
	}
	eventually(t, "restarted process finishes queued item", func() bool {
		return fixture.attention.read(func(a *fakeAttention) bool {
			return a.ducorin && len(a.queue.Items) == 0 && lastActivity(a) == hooks.StatusIdle
		})
	})
}
