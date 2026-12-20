package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"tether/internal/auth"
	"tether/internal/hooks"
)

// hookPath receives every Claude Code hook event (configured as an "http" hook in Claude Code's settings).
const hookPath = "/api/hook"

// Hook input carries the tool call, and a Write can carry a whole file.
const maxHookBodyBytes = 32 << 20

// A reply carries typed answers to up to four questions.
const maxReplyBodyBytes = 64 << 10

type hooksAPI struct {
	hub          *hooks.Hub
	auth         *auth.Auth
	settingsPath string
	hookURL      string
}

func (api *hooksAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("POST "+hookPath, api.handleHook)
	mux.HandleFunc("GET /api/attention", api.handleAttention)
	mux.HandleFunc("POST /api/permissions/{id}", api.handleAnswer)
	mux.HandleFunc("PUT /api/permissions/{id}/draft", api.handleSaveDraft)
	mux.HandleFunc("GET /api/claude-connection", api.handleConnectionStatus)
	mux.HandleFunc("POST /api/claude-connection", api.handleConnect)
	mux.HandleFunc("DELETE /api/claude-connection", api.handleDisconnect)
}

type permissionOutput struct {
	HookSpecificOutput struct {
		HookEventName string         `json:"hookEventName"`
		Decision      hooks.Decision `json:"decision"`
	} `json:"hookSpecificOutput"`
}

// handleHook answers Claude Code. An empty 200 means "no opinion": Claude Code carries on as usual.
func (api *hooksAPI) handleHook(writer http.ResponseWriter, request *http.Request) {
	if !auth.IsDirectLocal(request) || len(request.Header.Values("Origin")) > 0 {
		writeMessage(writer, http.StatusForbidden, "only Claude Code on this computer can send hook events")
		return
	}
	var input hooks.Input
	if !readJSON(writer, request, &input, maxHookBodyBytes) {
		return
	}
	if input.Event != "PermissionRequest" {
		api.hub.Handle(input)
		writer.WriteHeader(http.StatusOK)
		return
	}
	decision, answered := api.hub.RequestPermission(request.Context(), input)
	if !answered {
		writer.WriteHeader(http.StatusOK)
		return
	}
	var output permissionOutput
	output.HookSpecificOutput.HookEventName = "PermissionRequest"
	output.HookSpecificOutput.Decision = decision
	writer.Header().Set("Content-Type", "application/json")
	json.NewEncoder(writer).Encode(output)
}

func (api *hooksAPI) handleAttention(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, request, api.hub.Snapshot())
}

func (api *hooksAPI) handleAnswer(writer http.ResponseWriter, request *http.Request) {
	var reply hooks.Reply
	if !readJSON(writer, request, &reply, maxReplyBodyBytes) {
		return
	}
	if err := api.hub.AnswerAs(request.PathValue("id"), reply, api.auth.DeviceName(request)); err != nil {
		if errors.Is(err, hooks.ErrNoSuchPermission) {
			writeMessage(writer, http.StatusGone, err.Error())
			return
		}
		var replyError hooks.ReplyError
		if errors.As(err, &replyError) {
			writeMessage(writer, http.StatusBadRequest, replyError.Error())
			return
		}
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, map[string]bool{"ok": true})
}

func (api *hooksAPI) handleSaveDraft(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Answers map[string]string `json:"answers"`
	}
	if !readJSON(writer, request, &body, maxReplyBodyBytes) {
		return
	}
	if err := api.hub.SaveDraft(request.PathValue("id"), body.Answers); err != nil {
		if errors.Is(err, hooks.ErrNoSuchPermission) {
			writeMessage(writer, http.StatusGone, err.Error())
			return
		}
		var replyError hooks.ReplyError
		if errors.As(err, &replyError) {
			writeMessage(writer, http.StatusBadRequest, replyError.Error())
			return
		}
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, map[string]bool{"ok": true})
}

type connectionStatus struct {
	Connected    bool   `json:"connected"`
	SettingsPath string `json:"settingsPath"`
	Error        string `json:"error,omitempty"`
}

func (api *hooksAPI) status() connectionStatus {
	connected, err := hooks.Installed(api.settingsPath, api.hookURL)
	status := connectionStatus{Connected: connected, SettingsPath: api.settingsPath}
	if err != nil {
		status.Error = err.Error()
	}
	return status
}

func (api *hooksAPI) handleConnectionStatus(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, request, api.status())
}

// Changing Claude Code's settings is for the Mac's owner at the Mac, not for a signed-in phone.
func (api *hooksAPI) handleConnect(writer http.ResponseWriter, request *http.Request) {
	api.changeConnection(writer, request, hooks.Install)
}

func (api *hooksAPI) handleDisconnect(writer http.ResponseWriter, request *http.Request) {
	api.changeConnection(writer, request, hooks.Uninstall)
}

func (api *hooksAPI) changeConnection(writer http.ResponseWriter, request *http.Request, change func(settingsPath, hookURL string) error) {
	if !auth.IsDirectLocal(request) {
		writeMessage(writer, http.StatusForbidden, "only available on this computer")
		return
	}
	if err := change(api.settingsPath, api.hookURL); err != nil {
		log.Printf("claude code settings: %v", err)
		writeMessage(writer, http.StatusConflict, err.Error())
		return
	}
	writeJSON(writer, request, api.status())
}
