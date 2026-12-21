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

func newUpdateTestHub(t *testing.T) *hooks.Hub {
	t.Helper()
	dir := t.TempDir()
	database, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	notifier, err := notify.New(database, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return hooks.NewHub(sessions.NewLibrary(filepath.Join(dir, "projects")), notifier)
}

func TestRestartWhenIdleWaitsForBusyChats(t *testing.T) {
	hub := newUpdateTestHub(t)
	hub.SetDucorinProcess("app", "chat", true)
	hub.SetActivity("app", "chat", hooks.StatusWorking)
	quit := make(chan struct{}, 1)
	mux := http.NewServeMux()
	(&updateAPI{hub: hub, quit: func() { quit <- struct{}{} }}).register(mux)

	request := httptest.NewRequest(http.MethodPost, restartWhenIdlePath, nil)
	request.RemoteAddr = "127.0.0.1:5000"
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body)
	}
	var body map[string]int
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || body["busyChats"] != 1 {
		t.Fatalf("body = %s", recorder.Body)
	}

	select {
	case <-quit:
		t.Fatal("quit while a chat was working")
	case <-time.After(50 * time.Millisecond):
	}
	if !hub.Snapshot().UpdatePending {
		t.Fatal("page is not told an update waits")
	}

	hub.SetActivity("app", "chat", hooks.StatusIdle)
	select {
	case <-quit:
	case <-time.After(2 * time.Second):
		t.Fatal("did not quit once the chat finished")
	}
}

func TestRestartWhenIdleRefusesOtherDevices(t *testing.T) {
	hub := newUpdateTestHub(t)
	mux := http.NewServeMux()
	(&updateAPI{hub: hub, quit: func() { t.Error("quit from another device") }}).register(mux)
	request := httptest.NewRequest(http.MethodPost, restartWhenIdlePath, nil)
	request.RemoteAddr = "100.64.0.2:5000"
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d", recorder.Code)
	}
}
