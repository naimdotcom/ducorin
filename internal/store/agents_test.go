package store

import (
	"testing"
	"time"
)

func TestAgentRecordsCRUDAndOrder(t *testing.T) {
	database := openTestStore(t)
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	first := AgentRecord{
		ID:       "zeta",
		Manifest: `{"id":"zeta"}`,
		Enabled:  true,
		Removed:  false,
		AddedAt:  base,
	}
	sameTime := AgentRecord{
		ID:       "alpha",
		Manifest: `{"id":"alpha"}`,
		Enabled:  false,
		Removed:  true,
		AddedAt:  base,
	}
	later := AgentRecord{
		ID:       "beta",
		Manifest: `{"id":"beta"}`,
		Enabled:  true,
		Removed:  false,
		AddedAt:  base.Add(time.Minute),
	}

	for _, record := range []AgentRecord{later, first, sameTime} {
		if err := database.SaveAgentRecord(record); err != nil {
			t.Fatalf("SaveAgentRecord(%s) error: %v", record.ID, err)
		}
	}

	got, err := database.AgentRecords()
	if err != nil {
		t.Fatalf("AgentRecords() error: %v", err)
	}
	wantOrder := []string{"alpha", "zeta", "beta"}
	if len(got) != len(wantOrder) {
		t.Fatalf("len(AgentRecords()) = %d, want %d", len(got), len(wantOrder))
	}
	for i, wantID := range wantOrder {
		if got[i].ID != wantID {
			t.Errorf("got[%d].ID = %q, want %q", i, got[i].ID, wantID)
		}
	}
	if got[0].Enabled || !got[0].Removed || got[0].Manifest != `{"id":"alpha"}` {
		t.Errorf("unexpected alpha record: %+v", got[0])
	}

	// Upsert updates existing row.
	sameTime.Enabled = true
	sameTime.Removed = false
	sameTime.Manifest = `{"id":"alpha","v":2}`
	if err := database.SaveAgentRecord(sameTime); err != nil {
		t.Fatalf("SaveAgentRecord upsert error: %v", err)
	}
	got, err = database.AgentRecords()
	if err != nil {
		t.Fatalf("AgentRecords() after upsert error: %v", err)
	}
	if !got[0].Enabled || got[0].Removed || got[0].Manifest != `{"id":"alpha","v":2}` {
		t.Errorf("unexpected alpha record after upsert: %+v", got[0])
	}

	if err := database.DeleteAgentRecord("alpha"); err != nil {
		t.Fatalf("DeleteAgentRecord(alpha) error: %v", err)
	}
	got, err = database.AgentRecords()
	if err != nil {
		t.Fatalf("AgentRecords() after delete error: %v", err)
	}
	if len(got) != 2 || got[0].ID != "zeta" || got[1].ID != "beta" {
		t.Errorf("unexpected records after delete: %+v", got)
	}
}
