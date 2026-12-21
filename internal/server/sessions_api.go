package server

import (
	"compress/gzip"
	"ducorin/internal/agent"
	"ducorin/internal/auth"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"ducorin/internal/hooks"
	"ducorin/internal/notify"
	"ducorin/internal/sessions"
)

// Phones and proxies drop connections that stay silent, and a half-open stream gives the browser no error
// event; a real SSE event every 25 seconds keeps it open and lets the client check liveness.
const eventsHeartbeat = 25 * time.Second

type sessionsAPI struct {
	library  *sessions.Library
	watcher  *sessions.Watcher
	hub      *hooks.Hub
	notifier *notify.Notifier
	runner   agent.Agent
	// capabilities is optional; without it the stream never sends capabilities events.
	capabilities *agent.CapabilitiesCache
	// buildID is sent first on the live stream so the page can tell it runs an older build.
	buildID   string
	heartbeat time.Duration
}

func (api *sessionsAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/projects", api.handleProjects)
	mux.HandleFunc("PUT /api/projects/{project}/mute", api.handleMuteProject)
	mux.HandleFunc("GET /api/projects/{project}/sessions", api.handleSessions)
	mux.HandleFunc("GET /api/projects/{project}/sessions/{session}/transcript", api.handleTranscript)
	mux.HandleFunc("GET /api/events", api.handleEvents)
}

type projectResponse struct {
	sessions.Project
	Muted bool `json:"muted,omitempty"`
}

func (api *sessionsAPI) handleProjects(writer http.ResponseWriter, request *http.Request) {
	projects, err := api.library.ListProjects()
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	var muted map[string]bool
	if api.notifier != nil {
		muted = api.notifier.MutedProjects()
	}
	response := make([]projectResponse, len(projects))
	for i, project := range projects {
		response[i] = projectResponse{
			Project: project,
			Muted:   muted[project.ID],
		}
	}
	writeJSON(writer, request, response)
}

type muteProjectBody struct {
	Muted bool `json:"muted"`
}

func (api *sessionsAPI) handleMuteProject(writer http.ResponseWriter, request *http.Request) {
	if api.notifier == nil {
		writeMessage(writer, http.StatusServiceUnavailable, "notifications unavailable")
		return
	}
	project := request.PathValue("project")
	if _, err := api.library.ListSessions(project); err != nil {
		writeAPIError(writer, err)
		return
	}
	var body muteProjectBody
	if !readJSON(writer, request, &body, 1024) {
		return
	}
	if err := api.notifier.SetProjectMuted(project, body.Muted); err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, map[string]bool{"muted": body.Muted})
}

func (api *sessionsAPI) handleSessions(writer http.ResponseWriter, request *http.Request) {
	list, err := api.library.ListSessions(request.PathValue("project"))
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, list)
}

type transcriptResponse struct {
	Items []sessions.Item `json:"items"`
	Next  int64           `json:"next"`
	Size  int64           `json:"size"`
}

// handleTranscript returns items from byte offset ?from=, so live updates only send what is new.
func (api *sessionsAPI) handleTranscript(writer http.ResponseWriter, request *http.Request) {
	project := request.PathValue("project")
	session := request.PathValue("session")
	path, err := api.library.SessionPath(project, session)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	if api.runner != nil {
		api.runner.Adopt(project, session)
	}
	from, _ := strconv.ParseInt(request.URL.Query().Get("from"), 10, 64)
	info, err := os.Stat(path)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	if from < 0 || from > info.Size() {
		from = 0
	}
	items, next, err := sessions.ReadTranscript(path, from)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, transcriptResponse{Items: items, Next: next, Size: info.Size()})
}

func (api *sessionsAPI) handleEvents(writer http.ResponseWriter, request *http.Request) {
	flusher, ok := writer.(http.Flusher)
	if !ok {
		http.Error(writer, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	writer.Header().Set("Content-Type", "text/event-stream")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(http.StatusOK)
	// The page compares this with the build it runs, so after an update it knows to reload.
	hello, _ := json.Marshal(map[string]string{"build": api.buildID})
	fmt.Fprintf(writer, "event: hello\ndata: %s\n\n", hello)
	flusher.Flush()

	changes, stop := api.watcher.Subscribe()
	defer stop()
	attention, stopAttention := api.hub.Subscribe()
	defer stopAttention()
	var capabilitiesChanged <-chan struct{}
	if api.capabilities != nil {
		changed, stopCapabilities := api.capabilities.Subscribe()
		defer stopCapabilities()
		capabilitiesChanged = changed
	}
	interval := api.heartbeat
	if interval <= 0 {
		interval = eventsHeartbeat
	}
	heartbeat := time.NewTicker(interval)
	defer heartbeat.Stop()
	for {
		select {
		case <-request.Context().Done():
			return
		case <-heartbeat.C:
			fmt.Fprint(writer, "event: ping\ndata: {}\n\n")
		case change := <-changes:
			encoded, _ := json.Marshal(change)
			fmt.Fprintf(writer, "data: %s\n\n", encoded)
		case <-attention:
			// Only a signal: the page fetches /api/attention itself, so it always reads the latest state.
			fmt.Fprint(writer, "event: attention\ndata: {}\n\n")
		case <-capabilitiesChanged:
			fmt.Fprint(writer, "event: capabilities\ndata: {}\n\n")
		}
		flusher.Flush()
	}
}

// Responses this large are gzipped when the browser accepts it: transcripts shrink to about a tenth,
// which matters on a phone's mobile data.
const gzipThreshold = 8 * 1024

func writeJSON(writer http.ResponseWriter, request *http.Request, body any) {
	encoded, err := json.Marshal(body)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Add("Vary", "Accept-Encoding")
	if len(encoded) < gzipThreshold || !strings.Contains(request.Header.Get("Accept-Encoding"), "gzip") {
		writer.Write(encoded)
		return
	}
	writer.Header().Set("Content-Encoding", "gzip")
	compressor := gzip.NewWriter(writer)
	compressor.Write(encoded)
	compressor.Close()
}

func writeAPIError(writer http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := "internal error"
	if errors.Is(err, sessions.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		status, message = http.StatusNotFound, "not found"
	} else {
		log.Printf("api error: %v", err)
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	json.NewEncoder(writer).Encode(map[string]string{"error": message})
}

func readJSON(writer http.ResponseWriter, request *http.Request, target any, limit int64) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, limit)
	if err := json.NewDecoder(request.Body).Decode(target); err != nil {
		writeMessage(writer, http.StatusBadRequest, auth.BadRequestMessage)
		return false
	}
	return true
}

func writeMessage(writer http.ResponseWriter, status int, message string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	json.NewEncoder(writer).Encode(map[string]string{"error": message})
}
