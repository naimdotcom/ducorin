package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"ducorin/internal/git"
	"ducorin/internal/store"
)

const maxCommitBodyBytes = 1 << 20

type gitAPI struct {
	git   GitService
	store *store.Store
}

func (api *gitAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/git/commit-message-settings", api.handleGetCommitMessageSettings)
	mux.HandleFunc("PUT /api/git/commit-message-settings", api.handlePutCommitMessageSettings)
	mux.HandleFunc("GET /api/projects/{project}/git/status", api.handleStatus)
	mux.HandleFunc("GET /api/projects/{project}/git/diff", api.handleDiff)
	mux.HandleFunc("POST /api/projects/{project}/git/commit", api.handleCommit)
	mux.HandleFunc("POST /api/projects/{project}/git/message", api.handleMessage)
	mux.HandleFunc("GET /api/projects/{project}/git/branches", api.handleBranches)
	mux.HandleFunc("POST /api/projects/{project}/git/checkout", api.handleCheckout)
	mux.HandleFunc("POST /api/projects/{project}/git/sync", api.handleSync)
	mux.HandleFunc("GET /api/projects/{project}/git/log", api.handleLog)
	mux.HandleFunc("GET /api/projects/{project}/git/commit", api.handleCommitDetail)
	mux.HandleFunc("POST /api/projects/{project}/git/stage", api.handleStage)
	mux.HandleFunc("POST /api/projects/{project}/git/unstage", api.handleUnstage)
	mux.HandleFunc("POST /api/projects/{project}/git/discard", api.handleDiscard)
	mux.HandleFunc("POST /api/projects/{project}/git/stash", api.handleStash)
}

func (api *gitAPI) handleGetCommitMessageSettings(writer http.ResponseWriter, request *http.Request) {
	var out git.CommitMessageSettings
	if api.store != nil {
		out.Agent, _, _ = api.store.Setting(git.SettingCommitMsgAgent)
		out.Model, _, _ = api.store.Setting(git.SettingCommitMsgModel)
	}
	writeJSON(writer, request, out)
}

func (api *gitAPI) handlePutCommitMessageSettings(writer http.ResponseWriter, request *http.Request) {
	if api.store == nil {
		writeMessage(writer, http.StatusNotImplemented, "settings storage is unavailable")
		return
	}
	var body git.CommitMessageSettings
	if !readJSON(writer, request, &body, 4<<10) {
		return
	}
	body.Agent = strings.TrimSpace(body.Agent)
	body.Model = strings.TrimSpace(body.Model)
	if len(body.Agent) > 128 || len(body.Model) > 128 {
		writeMessage(writer, http.StatusBadRequest, "agent or model name is too long")
		return
	}
	if err := api.store.SetSettings(map[string]string{
		git.SettingCommitMsgAgent: body.Agent,
		git.SettingCommitMsgModel: body.Model,
	}); err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, body)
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

func (api *gitAPI) handleBranches(writer http.ResponseWriter, request *http.Request) {
	result, err := api.git.Branches(request.PathValue("project"), request.URL.Query().Get("repo"))
	if err != nil {
		api.writeError(writer, err)
		return
	}
	writeJSON(writer, request, result)
}

type checkoutRequest struct {
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
	Create bool   `json:"create"`
}

func (api *gitAPI) handleCheckout(writer http.ResponseWriter, request *http.Request) {
	var body checkoutRequest
	if !readJSON(writer, request, &body, maxCommitBodyBytes) {
		return
	}
	result, err := api.git.Checkout(request.PathValue("project"), body.Repo, body.Branch, body.Create)
	if err != nil {
		api.writeError(writer, err)
		return
	}
	writeJSON(writer, request, result)
}

type syncRequest struct {
	Repo   string `json:"repo"`
	Action string `json:"action"`
}

func (api *gitAPI) handleSync(writer http.ResponseWriter, request *http.Request) {
	var body syncRequest
	if !readJSON(writer, request, &body, maxCommitBodyBytes) {
		return
	}
	result, err := api.git.Sync(request.PathValue("project"), body.Repo, body.Action)
	if err != nil {
		api.writeError(writer, err)
		return
	}
	writeJSON(writer, request, result)
}

func (api *gitAPI) handleLog(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	var limit, skip int
	if raw := query.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			writeMessage(writer, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = parsed
	}
	if raw := query.Get("skip"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			writeMessage(writer, http.StatusBadRequest, "invalid skip")
			return
		}
		skip = parsed
	}
	result, err := api.git.Log(request.PathValue("project"), query.Get("repo"), limit, skip)
	if err != nil {
		api.writeError(writer, err)
		return
	}
	writeJSON(writer, request, result)
}

func (api *gitAPI) handleCommitDetail(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	result, err := api.git.CommitDetail(request.PathValue("project"), query.Get("repo"), query.Get("hash"))
	if err != nil {
		api.writeError(writer, err)
		return
	}
	writeJSON(writer, request, result)
}

type filesRequest struct {
	Repo  string   `json:"repo"`
	Files []string `json:"files"`
}

func (api *gitAPI) handleStage(writer http.ResponseWriter, request *http.Request) {
	api.handleFilesAction(writer, request, api.git.Stage)
}

func (api *gitAPI) handleUnstage(writer http.ResponseWriter, request *http.Request) {
	api.handleFilesAction(writer, request, api.git.Unstage)
}

func (api *gitAPI) handleDiscard(writer http.ResponseWriter, request *http.Request) {
	api.handleFilesAction(writer, request, api.git.Discard)
}

func (api *gitAPI) handleFilesAction(writer http.ResponseWriter, request *http.Request, action func(string, string, []string) (git.CommandResult, error)) {
	var body filesRequest
	if !readJSON(writer, request, &body, maxCommitBodyBytes) {
		return
	}
	result, err := action(request.PathValue("project"), body.Repo, body.Files)
	if err != nil {
		api.writeError(writer, err)
		return
	}
	writeJSON(writer, request, result)
}

type stashRequest struct {
	Repo    string `json:"repo"`
	Action  string `json:"action"`
	Message string `json:"message"`
}

func (api *gitAPI) handleStash(writer http.ResponseWriter, request *http.Request) {
	var body stashRequest
	if !readJSON(writer, request, &body, maxCommitBodyBytes) {
		return
	}
	result, err := api.git.Stash(request.PathValue("project"), body.Repo, body.Action, body.Message)
	if err != nil {
		api.writeError(writer, err)
		return
	}
	writeJSON(writer, request, result)
}

func (api *gitAPI) writeError(writer http.ResponseWriter, err error) {
	var cmdErr *git.CommandError
	switch {
	case errors.Is(err, git.ErrInvalidRepo),
		errors.Is(err, git.ErrInvalidPath),
		errors.Is(err, git.ErrInvalidBranch),
		errors.Is(err, git.ErrInvalidHash),
		errors.Is(err, git.ErrInvalidAction),
		errors.Is(err, git.ErrEmptyMessage),
		errors.Is(err, git.ErrNoFiles):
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
