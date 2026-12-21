package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"ducorin/internal/hooks"
	"ducorin/internal/notify"
	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

func TestHistoryAndStopAllEndpoints(t *testing.T) {
	dir := t.TempDir()
	database, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	if err := database.RecordApprovalHistory(store.ApprovalHistoryEntry{
		ProjectID:    "proj",
		ProjectName:  "app",
		SessionID:    "sess",
		ToolName:     "Bash",
		InputSummary: "go test ./...",
		Outcome:      "allowed",
		AnsweredBy:   "computer",
		AskedAt:      now,
		AnsweredAt:   now.Add(2 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	(&historyAPI{store: database}).register(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/history", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/history status = %d", rec.Code)
	}
	var entries []historyEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ToolName != "Bash" || entries[0].Agent != "claude" {
		t.Fatalf("entries = %+v", entries)
	}

	notifier, err := notify.New(database, func() time.Time { return now.Add(-time.Hour) })
	if err != nil {
		t.Fatal(err)
	}
	hub := hooks.NewHub(sessions.NewLibrary(filepath.Join(dir, "projects")), notifier)
	hub.SetStore(database)
	(&stopAllAPI{hub: hub}).register(mux)

	stopReq := httptest.NewRequest(http.MethodPost, "/api/stop-all", nil)
	stopRec := httptest.NewRecorder()
	mux.ServeHTTP(stopRec, stopReq)
	if stopRec.Code != http.StatusOK {
		t.Fatalf("POST /api/stop-all status = %d", stopRec.Code)
	}
}
