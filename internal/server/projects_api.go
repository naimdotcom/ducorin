package server

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"ducorin/internal/agent"
	"ducorin/internal/sessions"
)

const maxProjectBodyBytes = 8 << 10

type projectsAPI struct {
	library      *sessions.Library
	allowedRoots []string
}

func (api *projectsAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/folders", api.handleFolders)
	mux.HandleFunc("POST /api/projects", api.handleAdd)
}

type folder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type folderList struct {
	// Path is the folder listed, "" for the list of allowed folders.
	Path    string   `json:"path"`
	Parent  string   `json:"parent"`
	Folders []folder `json:"folders"`
}

// handleFolders lists the folders inside ?path=, and never anything outside the allowed ones.
func (api *projectsAPI) handleFolders(writer http.ResponseWriter, request *http.Request) {
	list := folderList{Folders: []folder{}}
	wanted := request.URL.Query().Get("path")
	if wanted == "" {
		for _, root := range api.allowedRoots {
			if real, err := agent.AllowedFolder(root, api.allowedRoots); err == nil {
				list.Folders = append(list.Folders, folder{Name: filepath.Base(real), Path: real})
			}
		}
		writeJSON(writer, request, list)
		return
	}
	real, err := agent.AllowedFolder(wanted, api.allowedRoots)
	if err != nil {
		replyFolderError(writer, err)
		return
	}
	entries, err := os.ReadDir(real)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	list.Path = real
	if parent, err := agent.AllowedFolder(filepath.Dir(real), api.allowedRoots); err == nil {
		list.Parent = parent
	}
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			list.Folders = append(list.Folders, folder{Name: entry.Name(), Path: filepath.Join(real, entry.Name())})
		}
	}
	writeJSON(writer, request, list)
}

func (api *projectsAPI) handleAdd(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if !readJSON(writer, request, &body, maxProjectBodyBytes) {
		return
	}
	real, err := agent.AllowedFolder(body.Path, api.allowedRoots)
	if err != nil {
		replyFolderError(writer, err)
		return
	}
	if info, err := os.Stat(real); err != nil || !info.IsDir() {
		writeMessage(writer, http.StatusBadRequest, "this is not a folder")
		return
	}
	id, err := api.library.AddProject(real)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, map[string]string{"projectId": id})
}

func replyFolderError(writer http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, agent.ErrOutsideRoots):
		writeMessage(writer, http.StatusForbidden, "this folder is outside the folders Ducorin may use (allowedRoots in Ducorin's config.json)")
	case errors.Is(err, agent.ErrFolderMissing):
		writeMessage(writer, http.StatusNotFound, "this folder does not exist")
	default:
		writeAPIError(writer, err)
	}
}
