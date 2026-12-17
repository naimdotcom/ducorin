package server

import (
	"errors"
	"net/http"

	"tether/internal/git"
)

const maxCommitBodyBytes = 1 << 20

type gitAPI struct {
	git GitService
}

func (api *gitAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/projects/{project}/git/status", api.handleStatus)
	mux.HandleFunc("GET /api/projects/{project}/git/diff", api.handleDiff)
	mux.HandleFunc("POST /api/projects/{project}/git/commit", api.handleCommit)
	mux.HandleFunc("POST /api/projects/{project}/git/message", api.handleMessage)
}

func (api *gitAPI) handleStatus(writer http.ResponseWriter, request *http.Request) {
	status, err := api.git.Status(request.PathValue("project"))
	if err != nil {
		api.writeError(writer, err)
		return
	}
	writeJSON(writer, request, status)
}

func (api *gitAPI) handleDiff(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	diff, err := api.git.Diff(request.PathValue("project"), query.Get("repo"), query.Get("path"))
	if err != nil {
		api.writeError(writer, err)
		return
	}
	writeJSON(writer, request, diff)
}

type commitRequest struct {
	Repo    string   `json:"repo"`
	Message string   `json:"message"`
	Files   []string `json:"files"`
}

func (api *gitAPI) handleCommit(writer http.ResponseWriter, request *http.Request) {
	var body commitRequest
	if !readJSON(writer, request, &body, maxCommitBodyBytes) {
		return
	}
	result, err := api.git.Commit(request.PathValue("project"), body.Repo, body.Message, body.Files)
	if err != nil {
		api.writeError(writer, err)
		return
	}
	writeJSON(writer, request, result)
}

type messageRequest struct {
	Repo  string   `json:"repo"`
	Files []string `json:"files"`
}

func (api *gitAPI) handleMessage(writer http.ResponseWriter, request *http.Request) {
	var body messageRequest
	if !readJSON(writer, request, &body, maxCommitBodyBytes) {
		return
	}
	result, err := api.git.SuggestMessage(request.Context(), request.PathValue("project"), body.Repo, body.Files)
	if err != nil {
		api.writeError(writer, err)
		return
	}
	writeJSON(writer, request, result)
}

func (api *gitAPI) writeError(writer http.ResponseWriter, err error) {
	var cmdErr *git.CommandError
	switch {
	case errors.Is(err, git.ErrInvalidRepo), errors.Is(err, git.ErrInvalidPath), errors.Is(err, git.ErrEmptyMessage), errors.Is(err, git.ErrNoFiles):
		writeMessage(writer, http.StatusBadRequest, err.Error())
	case errors.Is(err, git.ErrOutsideRoots):
		writeMessage(writer, http.StatusForbidden, err.Error())
	case errors.Is(err, git.ErrFolderMissing):
		writeMessage(writer, http.StatusNotFound, err.Error())
	case errors.Is(err, git.ErrNotRepo):
		writeMessage(writer, http.StatusConflict, err.Error())
	case errors.As(err, &cmdErr):
		writeMessage(writer, http.StatusUnprocessableEntity, cmdErr.Message)
	default:
		writeAPIError(writer, err)
	}
}
