package server

import (
	"errors"
	"net/http"

	"tether/internal/runner"
)

// A message is typed or dictated on a phone; this is far more than that needs.
const maxMessageBodyBytes = 256 << 10

type runnerAPI struct {
	runner *runner.Runner
}

func (api *runnerAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/projects/{project}/sessions/{session}/messages", api.handleSend)
	mux.HandleFunc("POST /api/projects/{project}/sessions/{session}/interrupt", api.handleInterrupt)
}

type sendRequest struct {
	Text string `json:"text"`
}

func (api *runnerAPI) handleSend(writer http.ResponseWriter, request *http.Request) {
	var body sendRequest
	if !readJSON(writer, request, &body, maxMessageBodyBytes) {
		return
	}
	err := api.runner.Send(request.PathValue("project"), request.PathValue("session"), body.Text)
	api.reply(writer, request, err)
}

func (api *runnerAPI) handleInterrupt(writer http.ResponseWriter, request *http.Request) {
	err := api.runner.Interrupt(request.PathValue("project"), request.PathValue("session"))
	api.reply(writer, request, err)
}

func (api *runnerAPI) reply(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case err == nil:
		writeJSON(writer, request, map[string]bool{"ok": true})
	case errors.Is(err, runner.ErrEmptyMessage):
		writeMessage(writer, http.StatusBadRequest, err.Error())
	case errors.Is(err, runner.ErrOutsideRoots):
		writeMessage(writer, http.StatusForbidden, err.Error())
	case errors.Is(err, runner.ErrFolderMissing):
		writeMessage(writer, http.StatusNotFound, err.Error())
	case errors.Is(err, runner.ErrNotRunning), errors.Is(err, runner.ErrStopping), errors.Is(err, runner.ErrStopped):
		writeMessage(writer, http.StatusConflict, err.Error())
	case errors.Is(err, runner.ErrClaudeNotFound):
		writeMessage(writer, http.StatusServiceUnavailable, err.Error())
	default:
		writeAPIError(writer, err)
	}
}
