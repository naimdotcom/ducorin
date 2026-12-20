package server

import (
	"errors"
	"net/http"
	"strings"

	"tether/internal/agent"
	"tether/internal/auth"
)

const (
	maxAddonBodyBytes  = 128 << 10
	maxToggleBodyBytes = 1024
)

type addonsAPI struct {
	catalog *agent.Catalog
	program func(agent.Manifest) (string, error)
	changed func()
}

func (api *addonsAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/addons", api.localOnly(api.handleList))
	mux.HandleFunc("POST /api/addons/check", api.localOnly(api.handleCheck))
	mux.HandleFunc("POST /api/addons", api.localOnly(api.handleAdd))
	mux.HandleFunc("PUT /api/addons/{id}", api.localOnly(api.handleSetEnabled))
	mux.HandleFunc("DELETE /api/addons/{id}", api.localOnly(api.handleRemove))
	mux.HandleFunc("POST /api/addons/{id}/restore", api.localOnly(api.handleRestore))
	mux.HandleFunc("GET /api/addons/prompt", api.localOnly(api.handlePrompt))
}

func (api *addonsAPI) localOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if !auth.IsDirectLocal(request) {
			writeMessage(writer, http.StatusForbidden, "only available on this computer")
			return
		}
		next(writer, request)
	}
}

type addonResponse struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	Protocol            string   `json:"protocol"`
	Builtin             bool     `json:"builtin"`
	Enabled             bool     `json:"enabled"`
	Removed             bool     `json:"removed"`
	Problem             string   `json:"problem,omitempty"`
	Installed           bool     `json:"installed"`
	ProgramPath         string   `json:"programPath,omitempty"`
	CommandLine         string   `json:"commandLine,omitempty"`
	InstallHelp         string   `json:"installHelp,omitempty"`
	Notes               string   `json:"notes,omitempty"`
	UnavailableFeatures []string `json:"unavailableFeatures,omitempty"`
}

type addonManifestRequest struct {
	Manifest string `json:"manifest"`
}

type addonEnabledRequest struct {
	Enabled bool `json:"enabled"`
}

func (api *addonsAPI) handleList(writer http.ResponseWriter, request *http.Request) {
	entries, err := api.catalog.Entries()
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	response := make([]addonResponse, len(entries))
	for i, entry := range entries {
		response[i] = api.toResponse(entry)
	}
	writeJSON(writer, request, response)
}

func (api *addonsAPI) handleCheck(writer http.ResponseWriter, request *http.Request) {
	var body addonManifestRequest
	if !readJSON(writer, request, &body, maxAddonBodyBytes) {
		return
	}
	manifest, err := api.catalog.Check([]byte(body.Manifest))
	if err != nil {
		writeMessage(writer, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(writer, request, api.toResponse(agent.Entry{Manifest: manifest}))
}

func (api *addonsAPI) handleAdd(writer http.ResponseWriter, request *http.Request) {
	var body addonManifestRequest
	if !readJSON(writer, request, &body, maxAddonBodyBytes) {
		return
	}
	manifest, err := api.catalog.Add([]byte(body.Manifest))
	if err != nil {
		if errors.Is(err, agent.ErrAddonExists) {
			writeMessage(writer, http.StatusConflict, err.Error())
			return
		}
		writeMessage(writer, http.StatusBadRequest, err.Error())
		return
	}
	api.notifyChanged()
	writeJSON(writer, request, api.toResponse(agent.Entry{
		Manifest: manifest,
		Enabled:  true,
	}))
}

func (api *addonsAPI) handleSetEnabled(writer http.ResponseWriter, request *http.Request) {
	var body addonEnabledRequest
	if !readJSON(writer, request, &body, maxToggleBodyBytes) {
		return
	}
	if err := api.catalog.SetEnabled(request.PathValue("id"), body.Enabled); err != nil {
		api.replyError(writer, err)
		return
	}
	api.notifyChanged()
	writeJSON(writer, request, map[string]bool{"ok": true})
}

func (api *addonsAPI) handleRemove(writer http.ResponseWriter, request *http.Request) {
	if err := api.catalog.Remove(request.PathValue("id")); err != nil {
		api.replyError(writer, err)
		return
	}
	api.notifyChanged()
	writeJSON(writer, request, map[string]bool{"ok": true})
}

func (api *addonsAPI) handleRestore(writer http.ResponseWriter, request *http.Request) {
	if err := api.catalog.Restore(request.PathValue("id")); err != nil {
		api.replyError(writer, err)
		return
	}
	api.notifyChanged()
	writeJSON(writer, request, map[string]bool{"ok": true})
}

func (api *addonsAPI) handlePrompt(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, request, map[string]string{"prompt": agent.Prompt()})
}

func (api *addonsAPI) toResponse(entry agent.Entry) addonResponse {
	manifest := entry.Manifest
	var installed bool
	var programPath string
	if api.program != nil && manifest.Command.Name != "" {
		if path, err := api.program(manifest); err == nil {
			installed = true
			programPath = path
		}
	}

	var commandLine string
	if manifest.Command.Name != "" {
		parts := make([]string, 0, 1+len(manifest.Command.Args))
		parts = append(parts, manifest.Command.Name)
		parts = append(parts, manifest.Command.Args...)
		commandLine = strings.Join(parts, " ")
	}

	return addonResponse{
		ID:                  manifest.ID,
		Name:                manifest.Name,
		Protocol:            manifest.Protocol,
		Builtin:             entry.Builtin,
		Enabled:             entry.Enabled,
		Removed:             entry.Removed,
		Problem:             entry.Problem,
		Installed:           installed,
		ProgramPath:         programPath,
		CommandLine:         commandLine,
		InstallHelp:         manifest.Command.InstallHelp,
		Notes:               manifest.Notes,
		UnavailableFeatures: manifest.UnavailableFeatures(),
	}
}

func (api *addonsAPI) notifyChanged() {
	if api.changed != nil {
		api.changed()
	}
}

func (api *addonsAPI) replyError(writer http.ResponseWriter, err error) {
	if errors.Is(err, agent.ErrAddonNotFound) {
		writeMessage(writer, http.StatusNotFound, err.Error())
		return
	}
	writeAPIError(writer, err)
}
