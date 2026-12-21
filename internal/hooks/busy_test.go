package hooks

import "testing"

func TestBusyChatsCountsOnlyChatsDucorinRuns(t *testing.T) {
	hub, _ := newTestHub(t)
	if busy := hub.BusyChats(); busy != 0 {
		t.Fatalf("empty hub busy = %d", busy)
	}

	hub.SetDucorinProcess("app", "working", true)
	hub.SetActivity("app", "working", StatusWorking)
	hub.SetDucorinProcess("app", "idle", true)
	hub.SetActivity("app", "idle", StatusIdle)
	hub.SetDucorinProcess("app", "queued", true)
	hub.SetActivity("app", "queued", StatusIdle)
	hub.SetQueue("app", "queued", QueueState{Items: []QueueItem{{ID: "1", Text: "next"}}})
	hub.SetDucorinProcess("app", "paused", true)
	hub.SetQueue("app", "paused", QueueState{Paused: true, Items: []QueueItem{{ID: "2", Text: "later"}}})
	// A Claude Code in a terminal: Ducorin quitting does not stop it.
	hub.SetActivity("app", "terminal", StatusWorking)

	if busy := hub.BusyChats(); busy != 2 {
		t.Fatalf("busy = %d, want 2 (working + queued)", busy)
	}
	hub.SetActivity("app", "working", StatusIdle)
	hub.SetQueue("app", "queued", QueueState{})
	if busy := hub.BusyChats(); busy != 0 {
		t.Fatalf("busy after finishing = %d", busy)
	}
}

func TestUpdatePendingIsInSnapshot(t *testing.T) {
	hub, _ := newTestHub(t)
	if hub.Snapshot().UpdatePending {
		t.Fatal("update pending before it was set")
	}
	hub.SetUpdatePending(true)
	if !hub.Snapshot().UpdatePending {
		t.Fatal("update pending missing from snapshot")
	}
}

func TestOnlyPlainRequestsAreYesOrNo(t *testing.T) {
	for toolName, want := range map[string]bool{"Bash": true, "Edit": true, "ExitPlanMode": false, "AskUserQuestion": false} {
		if got := isYesOrNo(toolName); got != want {
			t.Errorf("isYesOrNo(%q) = %v, want %v", toolName, got, want)
		}
	}
}
