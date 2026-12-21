package server

import (
	"context"
	"errors"
	"net/http"

	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

type organizeAPI struct {
	library *sessions.Library
}

func (api *organizeAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/search", api.handleSearch)
	mux.HandleFunc("PUT /api/projects/{project}/sessions/{session}/metadata", api.handleChatMetadata)
}

func (api *organizeAPI) handleSearch(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query().Get("q")
	project := request.URL.Query().Get("project")
	var (
		results []sessions.SearchResult
		err     error
	)
	if project != "" {
		results, err = api.library.SearchProject(request.Context(), project, query)
	} else {
		results, err = api.library.Search(request.Context(), query)
	}
	if errors.Is(err, context.Canceled) || request.Context().Err() != nil {
		return
	}
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, results)
}

type chatMetadataRequest struct {
	Title    *string `json:"title"`
	Pinned   *bool   `json:"pinned"`
	Archived *bool   `json:"archived"`
}

func (api *organizeAPI) handleChatMetadata(writer http.ResponseWriter, request *http.Request) {
	var body chatMetadataRequest
	if !readJSON(writer, request, &body, maxSettingsBodyBytes) {
		return
	}
	meta, err := api.library.UpdateChatMetadata(
		request.PathValue("project"),
		request.PathValue("session"),
		store.ChatMetadataUpdate{
			Title:    body.Title,
			Pinned:   body.Pinned,
			Archived: body.Archived,
		},
	)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, map[string]any{
		"title":    meta.Title,
		"pinned":   meta.Pinned,
		"archived": meta.Archived,
	})
}
