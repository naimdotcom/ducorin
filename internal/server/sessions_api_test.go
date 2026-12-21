package server

import (
	"bufio"
	"context"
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

func TestEventsHeartbeatIsObservableEvent(t *testing.T) {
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
	projectsRoot := filepath.Join(dir, "projects")
	watcher, err := sessions.Watch(projectsRoot)
	if err != nil {
		t.Fatal(err)
	}
	api := &sessionsAPI{
		library:   sessions.NewLibrary(projectsRoot),
		watcher:   watcher,
		hub:       hooks.NewHub(sessions.NewLibrary(projectsRoot), notifier),
		heartbeat: 10 * time.Millisecond,
	}

	server := httptest.NewServer(http.HandlerFunc(api.handleEvents))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	scanner := bufio.NewScanner(response.Body)
	var sawEvent, sawData bool
	for scanner.Scan() {
		switch scanner.Text() {
		case "event: ping":
			sawEvent = true
		case "data: {}":
			sawData = true
		case "":
			if sawEvent && sawData {
				return
			}
			sawEvent, sawData = false, false
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("reading stream: %v", err)
	}
	t.Fatal("stream ended without an observable ping event")
}

func TestEventsStartWithTheBuild(t *testing.T) {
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
	projectsRoot := filepath.Join(dir, "projects")
	watcher, err := sessions.Watch(projectsRoot)
	if err != nil {
		t.Fatal(err)
	}
	api := &sessionsAPI{watcher: watcher, hub: hooks.NewHub(sessions.NewLibrary(projectsRoot), notifier), buildID: "abc123"}
	server := httptest.NewServer(http.HandlerFunc(api.handleEvents))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	scanner := bufio.NewScanner(response.Body)
	var lines []string
	for len(lines) < 2 && scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if len(lines) != 2 || lines[0] != "event: hello" || lines[1] != `data: {"build":"abc123"}` {
		t.Fatalf("first lines = %q", lines)
	}
}
