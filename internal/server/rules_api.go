package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ducorin/internal/hooks"
	"ducorin/internal/store"
)

const maxRuleBodyBytes = 8 << 10

type rulesAPI struct {
	store *store.Store
}

func (api *rulesAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/permission-rules", api.handleList)
	mux.HandleFunc("PUT /api/permission-rules/enabled", api.handleSetEnabled)
	mux.HandleFunc("POST /api/permission-rules", api.handleAdd)
	mux.HandleFunc("DELETE /api/permission-rules/{id}", api.handleDelete)
}

type permissionRules struct {
	// Enabled is the master switch; it is off until the user turns it on.
	Enabled bool                   `json:"enabled"`
	Rules   []store.PermissionRule `json:"rules"`
}

func (api *rulesAPI) handleList(writer http.ResponseWriter, request *http.Request) {
	enabled, _, err := api.store.Setting(hooks.SettingAutoRules)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	rules, err := api.store.PermissionRules()
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, permissionRules{Enabled: enabled == "true", Rules: rules})
}

func (api *rulesAPI) handleSetEnabled(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if !readJSON(writer, request, &body, maxRuleBodyBytes) {
		return
	}
	if err := api.store.SetSettings(map[string]string{hooks.SettingAutoRules: strconv.FormatBool(body.Enabled)}); err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, map[string]bool{"enabled": body.Enabled})
}

func (api *rulesAPI) handleAdd(writer http.ResponseWriter, request *http.Request) {
	var rule store.PermissionRule
	if !readJSON(writer, request, &rule, maxRuleBodyBytes) {
		return
	}
	rule.Tool = strings.TrimSpace(rule.Tool)
	rule.Pattern = strings.TrimSpace(rule.Pattern)
	rule.CreatedAt = time.Now()
	if err := hooks.CheckRule(rule); err != nil {
		var unsafe hooks.ErrUnsafeRule
		if errors.As(err, &unsafe) {
			writeMessage(writer, http.StatusBadRequest, unsafe.Error())
			return
		}
		writeAPIError(writer, err)
		return
	}
	saved, err := api.store.AddPermissionRule(rule)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, saved)
}

func (api *rulesAPI) handleDelete(writer http.ResponseWriter, request *http.Request) {
	id, err := strconv.ParseInt(request.PathValue("id"), 10, 64)
	if err != nil {
		writeMessage(writer, http.StatusBadRequest, "invalid rule id")
		return
	}
	if err := api.store.DeletePermissionRule(id); err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, map[string]bool{"ok": true})
}
