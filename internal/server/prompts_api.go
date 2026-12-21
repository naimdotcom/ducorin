package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"ducorin/internal/store"
)

const maxPromptBodyBytes = 64 << 10

type promptsAPI struct {
	store *store.Store
}

func (api *promptsAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/prompts", api.handleList)
	mux.HandleFunc("POST /api/prompts", api.handleCreate)
	mux.HandleFunc("PUT /api/prompts/{id}", api.handleUpdate)
	mux.HandleFunc("DELETE /api/prompts/{id}", api.handleDelete)
}

type promptRequest struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (api *promptsAPI) handleList(writer http.ResponseWriter, request *http.Request) {
	prompts, err := api.store.ListPrompts()
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, prompts)
}

func (api *promptsAPI) handleCreate(writer http.ResponseWriter, request *http.Request) {
	var body promptRequest
	if !readJSON(writer, request, &body, maxPromptBodyBytes) {
		return
	}
	prompt, err := api.store.CreatePrompt(body.Title, body.Body, time.Now())
	if err != nil {
		api.replyError(writer, err)
		return
	}
	writeJSON(writer, request, prompt)
}

func (api *promptsAPI) handleUpdate(writer http.ResponseWriter, request *http.Request) {
	id, err := strconv.ParseInt(request.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeMessage(writer, http.StatusBadRequest, "invalid prompt id")
		return
	}
	var body promptRequest
	if !readJSON(writer, request, &body, maxPromptBodyBytes) {
		return
	}
	prompt, err := api.store.UpdatePrompt(id, body.Title, body.Body, time.Now())
	if err != nil {
		api.replyError(writer, err)
		return
	}
	writeJSON(writer, request, prompt)
}

func (api *promptsAPI) handleDelete(writer http.ResponseWriter, request *http.Request) {
	id, err := strconv.ParseInt(request.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeMessage(writer, http.StatusBadRequest, "invalid prompt id")
		return
	}
	if err := api.store.DeletePrompt(id); err != nil {
		api.replyError(writer, err)
		return
	}
	writeJSON(writer, request, map[string]bool{"ok": true})
}

func (api *promptsAPI) replyError(writer http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrEmptyPromptTitle), errors.Is(err, store.ErrEmptyPromptBody):
		writeMessage(writer, http.StatusBadRequest, err.Error())
	case errors.Is(err, store.ErrPromptNotFound):
		writeMessage(writer, http.StatusNotFound, err.Error())
	default:
		writeAPIError(writer, err)
	}
}
