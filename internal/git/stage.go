package git

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (service *Service) Stage(project, repoName string, files []string) (CommandResult, error) {
	folder, unique, err := service.resolveRepoFiles(project, repoName, files)
	if err != nil {
		return CommandResult{}, err
	}
	args := append([]string{"add", "--"}, unique...)
	out, err := runGit(folder, writeTimeout, false, args...)
	if err != nil {
		return CommandResult{}, err
	}
	return CommandResult{Output: strings.TrimSpace(string(out))}, nil
}

func (service *Service) Unstage(project, repoName string, files []string) (CommandResult, error) {
	folder, unique, err := service.resolveRepoFiles(project, repoName, files)
	if err != nil {
		return CommandResult{}, err
	}

	var args []string
	if hasHead(folder) {
		args = append([]string{"restore", "--staged", "--"}, unique...)
	} else {
		args = append([]string{"rm", "--cached", "-r", "--"}, unique...)
	}
	out, err := runGit(folder, writeTimeout, false, args...)
	if err != nil {
		return CommandResult{}, err
	}
	return CommandResult{Output: strings.TrimSpace(string(out))}, nil
}

func (service *Service) Discard(project, repoName string, files []string) (CommandResult, error) {
	folder, unique, err := service.resolveRepoFiles(project, repoName, files)
	if err != nil {
		return CommandResult{}, err
	}

	status, err := statusInFolder(folder)
	if err != nil {
		return CommandResult{}, err
	}

	var tracked []string
	var untracked []string
	for _, file := range unique {
		entry, ok := findFile(status.Files, file)
		if !ok {
			return CommandResult{}, fmt.Errorf("%w: %s", ErrInvalidPath, file)
		}
		if entry.Status == "untracked" {
			untracked = append(untracked, entry.Path)
		} else {
			tracked = append(tracked, entry.Path)
			if entry.Status == "renamed" && entry.OldPath != "" {
				tracked = append(tracked, entry.OldPath)
			}
		}
	}

	for _, rel := range untracked {
		fullPath := filepath.Join(folder, filepath.FromSlash(rel))
		if err := os.Remove(fullPath); err != nil && !os.IsNotExist(err) {
			return CommandResult{}, err
		}
	}

	if len(tracked) == 0 {
		return CommandResult{}, nil
	}

	var args []string
	if hasHead(folder) {
		args = append([]string{"restore", "--source=HEAD", "--staged", "--worktree", "--"}, tracked...)
	} else {
		args = append([]string{"rm", "-f", "--"}, tracked...)
	}
	out, err := runGit(folder, writeTimeout, false, args...)
	if err != nil {
		return CommandResult{}, err
	}
	return CommandResult{Output: strings.TrimSpace(string(out))}, nil
}

func (service *Service) resolveRepoFiles(project, repoName string, files []string) (string, []string, error) {
	folder, err := service.resolveRepo(project, repoName)
	if err != nil {
		return "", nil, err
	}
	unique := uniqueNonEmpty(files)
	if len(unique) == 0 {
		return "", nil, ErrNoFiles
	}
	for _, file := range unique {
		if !isSafeRelPath(file) {
			return "", nil, fmt.Errorf("%w: %s", ErrInvalidPath, file)
		}
	}
	return folder, unique, nil
}
