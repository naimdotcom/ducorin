package server

import (
	"net/http"

	"ducorin/internal/theme"
)

type themesAPI struct {
	folder string
}

func (api *themesAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/themes", api.handleList)
}

type themesResponse struct {
	Folder string        `json:"folder"`
	Themes []theme.Entry `json:"themes"`
}

// The folder is read on every request so a file dropped in shows up on the next visit to Settings.
func (api *themesAPI) handleList(writer http.ResponseWriter, request *http.Request) {
	response := themesResponse{Folder: api.folder, Themes: []theme.Entry{}}
	if api.folder != "" {
		entries, err := theme.Load(api.folder)
		if err != nil {
			writeAPIError(writer, err)
			return
		}
		response.Themes = entries
	}
	writeJSON(writer, request, response)
}
