package store

import (
	"testing"
	"time"
)

func TestChatRunSettingsRoundTrip(t *testing.T) {
	database := openTestStore(t)
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

	if err := database.SetChatRunSettings("proj-1", "sess-1", "opus", "plan", "high", now); err != nil {
		t.Fatal(err)
	}
	if err := database.SetChatRunSettings("proj-1", "sess-2", "sonnet", "", "", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	all, err := database.AllChatRunSettings()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("got %d entries, want 2", len(all))
	}

	// Updating overwrites the existing row.
	if err := database.SetChatRunSettings("proj-1", "sess-1", "haiku", "acceptEdits", "low", now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	// Clearing all fields stores an all-empty row so an explicit choice of Default sticks.
	clearTime := now.Add(3 * time.Minute)
	if err := database.SetChatRunSettings("proj-1", "sess-2", "", "", "", clearTime); err != nil {
		t.Fatal(err)
	}

	all, err = database.AllChatRunSettings()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("got %d entries after update/clear, want 2", len(all))
	}
	bySession := map[string]ChatRunSettings{}
	for _, entry := range all {
		bySession[entry.SessionID] = entry
	}
	got := bySession["sess-1"]
	if got.ProjectID != "proj-1" || got.Model != "haiku" || got.Mode != "acceptEdits" || got.Effort != "low" {
		t.Fatalf("unexpected sess-1 entry: %+v", got)
	}
	cleared := bySession["sess-2"]
	if cleared.ProjectID != "proj-1" || cleared.Model != "" || cleared.Mode != "" || cleared.Effort != "" || !cleared.UpdatedAt.Equal(clearTime) {
		t.Fatalf("unexpected sess-2 cleared entry: %+v", cleared)
	}
}
