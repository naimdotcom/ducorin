package store

import (
	"fmt"
	"testing"
	"time"
)

func TestApprovalHistoryOrderAndCap(t *testing.T) {
	database := openTestStore(t)
	base := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

	for i := range 1005 {
		asked := base.Add(time.Duration(i) * time.Second)
		err := database.RecordApprovalHistory(ApprovalHistoryEntry{
			ProjectID:    "proj-1",
			ProjectName:  "app",
			SessionID:    "sess-1",
			ToolName:     "Bash",
			InputSummary: fmt.Sprintf("echo %d", i),
			Outcome:      "allowed",
			AnsweredBy:   "Chrome on Android",
			AskedAt:      asked,
			AnsweredAt:   asked.Add(1500 * time.Millisecond),
		})
		if err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
	}

	entries, err := database.ApprovalHistory(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != maxApprovalHistoryRows {
		t.Fatalf("len(entries) = %d, want %d", len(entries), maxApprovalHistoryRows)
	}
	if entries[0].InputSummary != "echo 1004" {
		t.Errorf("newest = %q, want %q", entries[0].InputSummary, "echo 1004")
	}
	if entries[len(entries)-1].InputSummary != "echo 5" {
		t.Errorf("oldest kept = %q, want %q", entries[len(entries)-1].InputSummary, "echo 5")
	}
}
