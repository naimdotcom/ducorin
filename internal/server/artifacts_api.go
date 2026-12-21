package server

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"ducorin/internal/agent"
	"ducorin/internal/store"
)

const (
	SettingArtifactsEnabled          = "artifacts.enabled"
	SettingArtifactsAllowHTMLScripts = "artifacts.allowHtmlScripts"
	maxArtifactBytes                 = 512 * 1024
)

type ArtifactSettings struct {
	Enabled          bool `json:"enabled"`
	AllowHTMLScripts bool `json:"allowHtmlScripts"`
}

type ArtifactContent struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Kind      string `json:"kind"`
	Content   string `json:"content"`
	Size      int64  `json:"size"`
	Truncated bool   `json:"truncated"`
}

type artifactsAPI struct {
	store        *store.Store
	allowedRoots []string
	brainRoot    string // e.g. ~/.gemini/antigravity-cli/brain
}

func defaultBrainRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".gemini", "antigravity-cli", "brain")
}

func (api *artifactsAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/artifacts/settings", api.handleGetSettings)
	mux.HandleFunc("PUT /api/artifacts/settings", api.handlePutSettings)
	mux.HandleFunc("GET /api/artifacts/read", api.handleRead)
}

func (api *artifactsAPI) loadSettings() ArtifactSettings {
	settings := ArtifactSettings{Enabled: true, AllowHTMLScripts: false}
	if api.store == nil {
		return settings
	}
	if raw, ok, err := api.store.Setting(SettingArtifactsEnabled); err == nil && ok {
		settings.Enabled = raw != "false"
	}
	if raw, ok, err := api.store.Setting(SettingArtifactsAllowHTMLScripts); err == nil && ok {
		settings.AllowHTMLScripts = raw == "true"
	}
	return settings
}

func (api *artifactsAPI) handleGetSettings(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, request, api.loadSettings())
}

func (api *artifactsAPI) handlePutSettings(writer http.ResponseWriter, request *http.Request) {
	if api.store == nil {
		writeMessage(writer, http.StatusNotImplemented, "settings storage is unavailable")
		return
	}
	var body ArtifactSettings
	if !readJSON(writer, request, &body, 4<<10) {
		return
	}
	enabledVal := "false"
	if body.Enabled {
		enabledVal = "true"
	}
	scriptsVal := "false"
	if body.AllowHTMLScripts {
		scriptsVal = "true"
	}
	if err := api.store.SetSettings(map[string]string{
		SettingArtifactsEnabled:          enabledVal,
		SettingArtifactsAllowHTMLScripts: scriptsVal,
	}); err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, body)
}

func (api *artifactsAPI) handleRead(writer http.ResponseWriter, request *http.Request) {
	if !api.loadSettings().Enabled {
		writeMessage(writer, http.StatusForbidden, "artifact viewer is turned off in Settings")
		return
	}
	rawPath := strings.TrimSpace(request.URL.Query().Get("path"))
	if rawPath == "" || strings.ContainsRune(rawPath, 0) {
		writeMessage(writer, http.StatusBadRequest, "invalid path")
		return
	}
	if !filepath.IsAbs(rawPath) {
		writeMessage(writer, http.StatusBadRequest, "path must be absolute")
		return
	}

	ext := strings.ToLower(filepath.Ext(rawPath))
	var kind string
	switch ext {
	case ".md":
		kind = "md"
	case ".html":
		kind = "html"
	default:
		writeMessage(writer, http.StatusForbidden, "only .md and .html artifacts can be viewed")
		return
	}

	realPath, err := filepath.EvalSymlinks(rawPath)
	if err != nil {
		if os.IsNotExist(err) {
			writeMessage(writer, http.StatusNotFound, "artifact file not found")
			return
		}
		writeMessage(writer, http.StatusForbidden, "cannot access artifact file")
		return
	}
	// Re-check extension after symlink resolution.
	resolvedExt := strings.ToLower(filepath.Ext(realPath))
	if resolvedExt != ext {
		writeMessage(writer, http.StatusForbidden, "only .md and .html artifacts can be viewed")
		return
	}

	if !api.isAllowedArtifactPath(realPath) {
		writeMessage(writer, http.StatusForbidden, "artifact is outside allowed folders")
		return
	}

	info, err := os.Stat(realPath)
	if err != nil || !info.Mode().IsRegular() {
		writeMessage(writer, http.StatusForbidden, "not a regular file")
		return
	}

	file, err := os.Open(realPath)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	defer file.Close()

	buf := make([]byte, maxArtifactBytes+1)
	n, err := file.Read(buf)
	if err != nil && n == 0 {
		writeAPIError(writer, err)
		return
	}
	data := buf[:n]
	truncated := len(data) > maxArtifactBytes
	if truncated {
		data = data[:maxArtifactBytes]
	}
	if bytes.IndexByte(data, 0) >= 0 {
		writeMessage(writer, http.StatusUnsupportedMediaType, "binary files cannot be previewed")
		return
	}

	writeJSON(writer, request, ArtifactContent{
		Name:      filepath.Base(realPath),
		Path:      realPath,
		Kind:      kind,
		Content:   string(data),
		Size:      info.Size(),
		Truncated: truncated,
	})
}

func (api *artifactsAPI) isAllowedArtifactPath(realPath string) bool {
	if _, err := agent.AllowedFolder(realPath, api.allowedRoots); err == nil {
		return true
	}
	if api.brainRoot == "" {
		return false
	}
	realBrain, err := filepath.EvalSymlinks(api.brainRoot)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(realBrain, realPath)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return false
	}
	// Restrict to files directly inside brain/<conversation-id>/<file>.md|html.
	parts := strings.Split(filepath.ToSlash(rel), "/")
	return len(parts) == 2 && parts[0] != "" && parts[1] != ""
}
