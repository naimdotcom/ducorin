package server

import (
	"ducorin/internal/agent"
	"net/http"

	"ducorin/internal/auth"
	"ducorin/internal/hooks"
)

type stopAllAPI struct {
	auth   *auth.Auth
	hub    *hooks.Hub
	runner agent.Agent
}

func (api *stopAllAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/stop-all", api.handleStopAll)
}

func (api *stopAllAPI) handleStopAll(writer http.ResponseWriter, request *http.Request) {
	answeredBy := api.auth.DeviceName(request)
	denied := 0
	if api.hub != nil {
		denied = api.hub.StopAll(answeredBy)
	}
	stopped := 0
	if api.runner != nil {
		stopped = api.runner.StopAll()
	}
	writeJSON(writer, request, map[string]any{
		"ok":                true,
		"stoppedProcesses":  stopped,
		"deniedPermissions": denied,
	})
}
