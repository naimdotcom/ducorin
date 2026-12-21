package server

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"ducorin/internal/agent"
	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

// A message can carry up to four phone photos as base64; the phone shrinks them first, so this is plenty.
const maxMessageBodyBytes = 32 << 20

const maxSettingsBodyBytes = 4 << 10

const artifactDirName = ".ducorin-artifacts"

const artifactPromptHint = "\n\n(Note: If you create any .md plan/artifact or .html file, save it inside " + artifactDirName + "/ in this project folder so Ducorin can preview it on mobile without committing or pushing it to git.)"

type runnerAPI struct {
	runner  agent.Agent
	store   *store.Store
	library *sessions.Library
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
	mux.HandleFunc("GET /api/projects/{project}/outside-chats", api.handleOutsideChats)
	mux.HandleFunc("POST /api/projects/{project}/outside-chats", api.handleImport)
}

type newSessionRequest struct {
	agent.Message
	Settings agent.Settings `json:"settings"`
}

func (api *runnerAPI) handleNewSession(writer http.ResponseWriter, request *http.Request) {
	var body newSessionRequest
	if !readJSON(writer, request, &body, maxMessageBodyBytes) {
		return
	}
	project := request.PathValue("project")
	if api.artifactsEnabled() {
		if api.library != nil {
			if folder, err := api.library.ProjectPath(project); err == nil && folder != "" {
				ensureGitInfoExclude(folder, artifactDirName+"/")
			}
		}
		if strings.TrimSpace(body.Text) != "" && !strings.Contains(body.Text, artifactDirName) {
			body.Text += artifactPromptHint
		}
	}
	session, err := api.runner.NewSession(project, body.Settings, body.Message)
	if err != nil {
		api.reply(writer, request, err)
		return
	}
	writeJSON(writer, request, map[string]string{"sessionId": session})
}

func (api *runnerAPI) artifactsEnabled() bool {
	if api.store == nil {
		return true
	}
	raw, ok, err := api.store.Setting(SettingArtifactsEnabled)
	if err != nil || !ok {
		return true
	}
	return raw != "false"
}

// ensureGitInfoExclude keeps .ducorin-artifacts/ untracked locally without modifying the repo's .gitignore.
func ensureGitInfoExclude(projectFolder, pattern string) {
	excludePath := filepath.Join(projectFolder, ".git", "info", "exclude")
	existing, err := os.ReadFile(excludePath)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(existing), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == pattern || trimmed == strings.TrimSuffix(pattern, "/") {
			return
		}
	}
	prefix := ""
	if len(existing) > 0 && !bytesEndsWithNewline(existing) {
		prefix = "\n"
	}
	file, err := os.OpenFile(excludePath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = file.WriteString(prefix + pattern + "\n")
}

func bytesEndsWithNewline(data []byte) bool {
	return len(data) > 0 && data[len(data)-1] == '\n'
}

func (api *runnerAPI) handleSend(writer http.ResponseWriter, request *http.Request) {
	var body agent.Message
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
	var body agent.Settings
	if !readJSON(writer, request, &body, maxSettingsBodyBytes) {
		return
	}
	err := api.runner.Configure(request.PathValue("project"), request.PathValue("session"), body)
	api.reply(writer, request, err)
}

func (api *runnerAPI) handleCapabilities(writer http.ResponseWriter, request *http.Request) {
	project := request.PathValue("project")
	var capabilities agent.Capabilities
	var err error
	if several, ok := api.runner.(agent.Multi); ok && request.URL.Query().Has("agent") {
		capabilities, err = several.CapabilitiesOf(request.URL.Query().Get("agent"), project)
	} else {
		capabilities, err = api.runner.Capabilities(project)
	}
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

func (api *runnerAPI) handleOutsideChats(writer http.ResponseWriter, request *http.Request) {
	chats := []agent.OutsideChat{}
	if several, ok := api.runner.(agent.Importers); ok {
		chats = several.OutsideChats(request.PathValue("project"))
	}
	writeJSON(writer, request, chats)
}

func (api *runnerAPI) handleImport(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Agent string `json:"agent"`
		ID    string `json:"id"`
	}
	if !readJSON(writer, request, &body, maxSettingsBodyBytes) {
		return
	}
	several, ok := api.runner.(agent.Importers)
	if !ok {
		writeMessage(writer, http.StatusNotFound, "there are no outside chats")
		return
	}
	session, err := several.Import(body.Agent, request.PathValue("project"), body.ID)
	if err != nil {
		api.reply(writer, request, err)
		return
	}
	writeJSON(writer, request, map[string]string{"sessionId": session})
}

func (api *runnerAPI) reply(writer http.ResponseWriter, request *http.Request, err error) {
	var refusal agent.Refusal
	switch {
	case err == nil:
		writeJSON(writer, request, map[string]bool{"ok": true})
	case errors.Is(err, agent.ErrEmptyMessage), errors.Is(err, agent.ErrInvalidImage), errors.Is(err, agent.ErrInvalidSettings):
		writeMessage(writer, http.StatusBadRequest, err.Error())
	case errors.Is(err, agent.ErrOutsideRoots):
		writeMessage(writer, http.StatusForbidden, err.Error())
	case errors.Is(err, agent.ErrFolderMissing), errors.Is(err, agent.ErrQueueItemNotFound):
		writeMessage(writer, http.StatusNotFound, err.Error())
	case errors.Is(err, agent.ErrNotRunning), errors.Is(err, agent.ErrStopping), errors.Is(err, agent.ErrStopped), errors.Is(err, agent.ErrQueueEmpty):
		writeMessage(writer, http.StatusConflict, err.Error())
	case errors.Is(err, agent.ErrNotInstalled):
		writeMessage(writer, http.StatusServiceUnavailable, err.Error())
	case errors.As(err, &refusal):
		writeMessage(writer, http.StatusConflict, refusal.Error())
	default:
		writeAPIError(writer, err)
	}
}
