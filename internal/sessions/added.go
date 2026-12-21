package sessions

import (
	"errors"
	"log"
	"path/filepath"
	"regexp"
	"time"
)

var notInFolderID = regexp.MustCompile(`[^A-Za-z0-9]`)

// folderID names a folder the way Claude Code does, so its later chats join the same project.
func folderID(path string) string {
	return notInFolderID.ReplaceAllString(path, "-")
}

// added are the folders added in Ducorin, keyed by project ID.
func (library *Library) added() map[string]Project {
	projects := map[string]Project{}
	if library.store == nil {
		return projects
	}
	saved, err := library.store.AddedProjects()
	if err != nil {
		log.Printf("read added projects: %v", err)
	}
	for _, each := range saved {
		id := folderID(each.Path)
		projects[id] = Project{ID: id, Path: each.Path, Name: filepath.Base(each.Path), LastActive: each.AddedAt, Agents: []string{}}
	}
	return projects
}

// AddProject keeps a folder in the project list and returns its ID; a folder already listed keeps the one it has.
func (library *Library) AddProject(path string) (string, error) {
	projects, err := library.ListProjects()
	if err != nil {
		return "", err
	}
	for _, project := range projects {
		if project.Path == path {
			return project.ID, nil
		}
	}
	if library.store == nil {
		return "", errors.New("projects cannot be saved")
	}
	return folderID(path), library.store.AddProject(path, time.Now())
}
