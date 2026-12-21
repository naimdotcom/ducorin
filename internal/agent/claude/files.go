package claude

import (
	"bytes"
	"context"
	"ducorin/internal/agent"
	"io/fs"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxFileMatches = 50
	// A folder that is not a git repository is walked; this stops the walk in a huge one.
	maxWalkedFiles = 20000
	// The list is kept briefly, so typing after @ doesn't list the folder on every key.
	fileListLifetime = 15 * time.Second
	fileListTimeout  = 10 * time.Second
)

// Folders that are never worth mentioning with @ when there is no .gitignore to say so.
var skippedFolders = map[string]bool{".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true, ".next": true}

type cachedFiles struct {
	files []string
	at    time.Time
}

// Files lists up to maxFileMatches files in a project's folder whose path contains query, best first.
func (runner *Runner) Files(project, query string) ([]string, error) {
	if err := runner.setup(); err != nil {
		return nil, err
	}
	folder, err := runner.projectFolder(project)
	if err != nil {
		return nil, err
	}
	runner.filesMutex.Lock()
	cached, ok := runner.files[folder]
	if !ok || time.Since(cached.at) > fileListLifetime {
		cached = cachedFiles{files: runner.listFiles(folder), at: time.Now()}
		runner.files[folder] = cached
	}
	runner.filesMutex.Unlock()
	return matchFiles(cached.files, query, maxFileMatches), nil
}

// listFiles uses git so .gitignore is respected, and walks the folder when it is not a repository.
func (runner *Runner) listFiles(folder string) []string {
	ctx, cancel := context.WithTimeout(context.Background(), fileListTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, "git", "-C", folder, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	command.Env = runner.environment
	agent.HideConsoleWindow(command)
	if output, err := command.Output(); err == nil {
		var files []string
		for _, name := range bytes.Split(output, []byte{0}) {
			if len(name) > 0 {
				files = append(files, string(name))
			}
		}
		return files
	}
	var files []string
	filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if len(files) >= maxWalkedFiles {
			return filepath.SkipAll
		}
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if path != folder && (skippedFolders[entry.Name()] || strings.HasPrefix(entry.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() {
			relative, _ := filepath.Rel(folder, path)
			files = append(files, filepath.ToSlash(relative))
		}
		return nil
	})
	return files
}

// matchFiles ranks a file name that starts with the query first, then a name containing it, then a
// path containing it; shorter paths first within each.
func matchFiles(files []string, query string, limit int) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	type match struct {
		path string
		rank int
	}
	var matches []match
	for _, path := range files {
		lower := strings.ToLower(path)
		name := lower[strings.LastIndex(lower, "/")+1:]
		switch {
		case query == "" || strings.HasPrefix(name, query):
			matches = append(matches, match{path, 0})
		case strings.Contains(name, query):
			matches = append(matches, match{path, 1})
		case strings.Contains(lower, query):
			matches = append(matches, match{path, 2})
		}
	}
	sort.SliceStable(matches, func(a, b int) bool {
		if matches[a].rank != matches[b].rank {
			return matches[a].rank < matches[b].rank
		}
		return len(matches[a].path) < len(matches[b].path)
	})
	result := make([]string, 0, min(limit, len(matches)))
	for index := 0; index < len(matches) && index < limit; index++ {
		result = append(result, matches[index].path)
	}
	return result
}
