package server

import (
	"errors"
	"net/http"

	"tether/internal/runner"
)

// A message can carry up to four phone photos as base64; the phone shrinks them first, so this is plenty.
const maxMessageBodyBytes = 32 << 20

const maxSettingsBodyBytes = 4 << 10

type runnerAPI struct {
	runner RunnerService
}

func (api *runnerAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/projects/{project}/sessions", api.handleNewSession)
	mux.HandleFunc("POST /api/projects/{project}/sessions/{session}/messages", api.handleSend)
	mux.HandleFunc("POST /api/projects/{project}/sessions/{session}/interrupt", api.handleInterrupt)
	mux.HandleFunc("DELETE /api/projects/{project}/sessions/{session}/queue/{item}", api.handleRemoveQueued)
	mux.HandleFunc("DELETE /api/projects/{project}/sessions/{session}/queue", api.handleClearQueue)
	mux.HandleFunc("POST /api/projects/{project}/sessions/{session}/queue/next", api.handleSendNext)
	mux.HandleFunc("PUT /api/projects/{project}/sessions/{session}/settings", api.handleSettings)
	mux.HandleFunc("GET /api/projects/{project}/capabilities", api.handleCapabilities)
	mux.HandleFunc("GET /api/projects/{project}/files", api.handleFiles)
}

type newSessionRequest struct {
	runner.Message
	Settings runner.Settings `json:"settings"`
}

func (api *runnerAPI) handleNewSession(writer http.ResponseWriter, request *http.Request) {
	var body newSessionRequest
	if !readJSON(writer, request, &body, maxMessageBodyBytes) {
		return
	}
	session, err := api.runner.NewSession(request.PathValue("project"), body.Settings, body.Message)
	if err != nil {
		api.reply(writer, request, err)
		return
	}
	writeJSON(writer, request, map[string]string{"sessionId": session})
}

func (api *runnerAPI) handleSend(writer http.ResponseWriter, request *http.Request) {
	var body runner.Message
	if !readJSON(writer, request, &body, maxMessageBodyBytes) {
		return
	}
	err := api.runner.Send(request.PathValue("project"), request.PathValue("session"), body)
	api.reply(writer, request, err)
}

func (api *runnerAPI) handleInterrupt(writer http.ResponseWriter, request *http.Request) {
	err := api.runner.Interrupt(request.PathValue("project"), request.PathValue("session"))
	api.reply(writer, request, err)
}

func (api *runnerAPI) handleRemoveQueued(writer http.ResponseWriter, request *http.Request) {
	err := api.runner.RemoveQueued(request.PathValue("project"), request.PathValue("session"), request.PathValue("item"))
	api.reply(writer, request, err)
}

func (api *runnerAPI) handleClearQueue(writer http.ResponseWriter, request *http.Request) {
	api.runner.ClearQueue(request.PathValue("project"), request.PathValue("session"))
	api.reply(writer, request, nil)
}

func (api *runnerAPI) handleSendNext(writer http.ResponseWriter, request *http.Request) {
	err := api.runner.SendNext(request.PathValue("project"), request.PathValue("session"))
	api.reply(writer, request, err)
}

func (api *runnerAPI) handleSettings(writer http.ResponseWriter, request *http.Request) {
	var body runner.Settings
	if !readJSON(writer, request, &body, maxSettingsBodyBytes) {
		return
	}
	err := api.runner.Configure(request.PathValue("project"), request.PathValue("session"), body)
	api.reply(writer, request, err)
}

func (api *runnerAPI) handleCapabilities(writer http.ResponseWriter, request *http.Request) {
	capabilities, err := api.runner.Capabilities(request.PathValue("project"))
	if err != nil {
		api.reply(writer, request, err)
		return
	}
	writeJSON(writer, request, capabilities)
}

func (api *runnerAPI) handleFiles(writer http.ResponseWriter, request *http.Request) {
	files, err := api.runner.Files(request.PathValue("project"), request.URL.Query().Get("q"))
	if err != nil {
		api.reply(writer, request, err)
		return
	}
	writeJSON(writer, request, files)
}

func (api *runnerAPI) reply(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case err == nil:
		writeJSON(writer, request, map[string]bool{"ok": true})
	case errors.Is(err, runner.ErrEmptyMessage), errors.Is(err, runner.ErrInvalidImage), errors.Is(err, runner.ErrInvalidSettings):
		writeMessage(writer, http.StatusBadRequest, err.Error())
	case errors.Is(err, runner.ErrOutsideRoots):
		writeMessage(writer, http.StatusForbidden, err.Error())
	case errors.Is(err, runner.ErrFolderMissing), errors.Is(err, runner.ErrQueueItemNotFound):
		writeMessage(writer, http.StatusNotFound, err.Error())
	case errors.Is(err, runner.ErrNotRunning), errors.Is(err, runner.ErrStopping), errors.Is(err, runner.ErrStopped), errors.Is(err, runner.ErrQueueEmpty):
		writeMessage(writer, http.StatusConflict, err.Error())
	case errors.Is(err, runner.ErrClaudeNotFound):
		writeMessage(writer, http.StatusServiceUnavailable, err.Error())
	default:
		writeAPIError(writer, err)
	}
}
