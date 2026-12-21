package server

import (
	"context"
	"net/http"
	"time"

	"ducorin/internal/speech"
)

const speechInstallTimeout = 5 * time.Minute

type speechAPI struct {
	speech *speech.Manager
}

func (api *speechAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/speech", api.handleStatus)
	mux.HandleFunc("POST /api/speech/install", api.handleInstall)
	mux.HandleFunc("GET /api/speech/files/{version}/{name}", api.handleFile)
}

func (api *speechAPI) handleStatus(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, request, api.speech.Status())
}

func (api *speechAPI) handleInstall(writer http.ResponseWriter, request *http.Request) {
	ctx, cancel := context.WithTimeout(request.Context(), speechInstallTimeout)
	defer cancel()

	status, err := api.speech.Install(ctx)
	if err != nil {
		writeMessage(writer, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(writer, request, status)
}

func (api *speechAPI) handleFile(writer http.ResponseWriter, request *http.Request) {
	spec, file, modTime, ok := api.speech.OpenFile(request.PathValue("version"), request.PathValue("name"))
	if !ok {
		http.NotFound(writer, request)
		return
	}
	defer file.Close()

	writer.Header().Set("Content-Type", spec.ContentType)
	writer.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(writer, request, spec.Name, modTime, file)
}
