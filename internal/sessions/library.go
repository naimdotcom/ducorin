package sessions

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"tether/internal/store"
)

const (
	maxTitleLength = 120
	// Enough to find cwd, title and first prompt in any real file without reading multi-megabyte sessions fully.
	maxSummaryRead = 16 << 20
)

// Library reads Claude Code's session files from ~/.claude/projects. It only ever reads.
type Library struct {
	root          string
	store         *store.Store
	hiddenFolders []string

	mutex      sync.Mutex
	summaries  map[string]cachedSummary // keyed by file path
	usageCache map[string]cachedUsageFile
}

type cachedSummary struct {
	size    int64
	modTime time.Time
	read    int64 // bytes summarized so far; a growing file is continued from here
	summary fileSummary
}

type fileSummary struct {
	cwd        string
	title      string
	firstText  string
	entrypoint string
}

type Project struct {
	ID           string    `json:"id"`
	Path         string    `json:"path"`
	Name         string    `json:"name"`
	LastActive   time.Time `json:"lastActive"`
	SessionCount int       `json:"sessionCount"`
}

type Session struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	CustomTitle string    `json:"customTitle,omitempty"`
	Source      string    `json:"source"`
	LastActive  time.Time `json:"lastActive"`
	Size        int64     `json:"size"`
	Pinned      bool      `json:"pinned,omitempty"`
	Archived    bool      `json:"archived,omitempty"`
}

var ErrNotFound = errors.New("not found")

func NewLibrary(root string) *Library {
	return &Library{root: root, summaries: map[string]cachedSummary{}, usageCache: map[string]cachedUsageFile{}}
}

func (library *Library) SetStore(database *store.Store) {
	library.store = database
}

// SetHiddenFolders configures folder paths or names to exclude from project listings and usage analytics.
// An entry containing a path separator matches that folder path and anything inside it;
// a plain name matches a project's folder name (filepath.Base).
func (library *Library) SetHiddenFolders(folders []string) {
	library.hiddenFolders = append([]string(nil), folders...)
}

func (library *Library) isHiddenFolder(path, name string) bool {
	if len(library.hiddenFolders) == 0 {
		return false
	}
	cleanPath := ""
	if path != "" {
		cleanPath = filepath.Clean(path)
	}
	for _, hidden := range library.hiddenFolders {
		if hidden == "" {
			continue
		}
		if strings.ContainsAny(hidden, `/\`) {
			if cleanPath != "" && (cleanPath == hidden || strings.HasPrefix(cleanPath, hidden+string(filepath.Separator))) {
				return true
			}
			continue
		}
		if name == hidden {
			return true
		}
	}
	return false
}

func DefaultRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "projects"), nil
}

func (library *Library) Root() string {
	return library.root
}

// Project and session IDs come from the URL, so only plain names are accepted: no separators, no "." or "..".
// Claude Code's folder names start with "-" (e.g. "-Users-me-project"), which is allowed.
var safeNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func isSafeName(name string) bool {
	return safeNamePattern.MatchString(name) && !strings.Contains(name, "..") && name != "."
}

func (library *Library) projectDir(projectID string) (string, error) {
	if !isSafeName(projectID) {
		return "", ErrNotFound
	}
	dir := filepath.Join(library.root, projectID)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return "", ErrNotFound
	}
	return dir, nil
}

// SessionKey turns a transcript path from a Claude Code hook into the project and session IDs the
// API uses; ok is false for anything outside the sessions folder.
func (library *Library) SessionKey(transcriptPath string) (projectID, sessionID string, ok bool) {
	relative, err := filepath.Rel(library.root, filepath.Clean(transcriptPath))
	if err != nil {
		return "", "", false
	}
	projectID, file, found := strings.Cut(filepath.ToSlash(relative), "/")
	sessionID, isTranscript := strings.CutSuffix(file, ".jsonl")
	if !found || !isTranscript || !isSafeName(projectID) || !isSafeName(sessionID) {
		return "", "", false
	}
	return projectID, sessionID, true
}

// SessionPath returns the session file for an ID pair, refusing anything that isn't a plain file in the project folder.
func (library *Library) SessionPath(projectID, sessionID string) (string, error) {
	dir, err := library.projectDir(projectID)
	if err != nil {
		return "", err
	}
	if !isSafeName(sessionID) {
		return "", ErrNotFound
	}
	path := filepath.Join(dir, sessionID+".jsonl")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", ErrNotFound
	}
	return path, nil
}

// NewSessionPath is where Claude Code will write a session that does not exist yet.
func (library *Library) NewSessionPath(projectID, sessionID string) (string, error) {
	dir, err := library.projectDir(projectID)
	if err != nil {
		return "", err
	}
	if !isSafeName(sessionID) {
		return "", ErrNotFound
	}
	return filepath.Join(dir, sessionID+".jsonl"), nil
}

type sessionFile struct {
	id      string
	path    string
	size    int64
	modTime time.Time
}

func (library *Library) sessionFiles(dir string) ([]sessionFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []sessionFile
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, sessionFile{
			id:      strings.TrimSuffix(entry.Name(), ".jsonl"),
			path:    filepath.Join(dir, entry.Name()),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
	}
	sort.Slice(files, func(a, b int) bool { return files[a].modTime.After(files[b].modTime) })
	return files, nil
}

// ListProjects returns every folder Claude Code has been used in, most recently active first.
func (library *Library) ListProjects() ([]Project, error) {
	entries, err := os.ReadDir(library.root)
	if errors.Is(err, os.ErrNotExist) {
		return []Project{}, nil
	}
	if err != nil {
		return nil, err
	}
	projects := []Project{}
	for _, entry := range entries {
		if !entry.IsDir() || !isSafeName(entry.Name()) {
			continue
		}
		files, err := library.sessionFiles(filepath.Join(library.root, entry.Name()))
		if err != nil || len(files) == 0 {
			continue
		}
		path := library.folderOf(files)
		name := filepath.Base(path)
		if path == "" {
			name = entry.Name()
		}
		if library.isHiddenFolder(path, name) {
			continue
		}
		projects = append(projects, Project{
			ID:           entry.Name(),
			Path:         path,
			Name:         name,
			LastActive:   files[0].modTime,
			SessionCount: len(files),
		})
	}
	sort.Slice(projects, func(a, b int) bool { return projects[a].LastActive.After(projects[b].LastActive) })
	return projects, nil
}

// ProjectPath is the folder Claude Code ran in for a project, as its session files record it.
func (library *Library) ProjectPath(projectID string) (string, error) {
	dir, err := library.projectDir(projectID)
	if err != nil {
		return "", err
	}
	files, err := library.sessionFiles(dir)
	if err != nil {
		return "", err
	}
	path := library.folderOf(files)
	if path == "" {
		return "", ErrNotFound
	}
	return path, nil
}

// The folder name can't be decoded reliably (spaces and dashes both become "-"), so read cwd instead.
func (library *Library) folderOf(files []sessionFile) string {
	for _, file := range files {
		if path := library.summary(file).cwd; path != "" {
			return path
		}
	}
	return ""
}

func (library *Library) ListSessions(projectID string) ([]Session, error) {
	dir, err := library.projectDir(projectID)
	if err != nil {
		return nil, err
	}
	files, err := library.sessionFiles(dir)
	if err != nil {
		return nil, err
	}
	var metadata map[string]store.ChatMetadata
	if library.store != nil {
		metadata, err = library.store.ProjectChatMetadata(projectID)
		if err != nil {
			return nil, err
		}
	}
	sessions := make([]Session, 0, len(files))
	for _, file := range files {
		summary := library.summary(file)
		meta := metadata[file.id]
		customTitle := ""
		if meta.Title != "" {
			customTitle = shorten(meta.Title, maxTitleLength)
		}
		sessions = append(sessions, Session{
			ID:          file.id,
			Title:       sessionTitle(summary, customTitle),
			CustomTitle: customTitle,
			Source:      sourceName(summary.entrypoint),
			LastActive:  file.modTime,
			Size:        file.size,
			Pinned:      meta.Pinned,
			Archived:    meta.Archived,
		})
	}
	sort.SliceStable(sessions, func(a, b int) bool {
		if sessions[a].Pinned != sessions[b].Pinned {
			return sessions[a].Pinned
		}
		return sessions[a].LastActive.After(sessions[b].LastActive)
	})
	return sessions, nil
}

func (library *Library) UpdateChatMetadata(projectID, sessionID string, update store.ChatMetadataUpdate) (store.ChatMetadata, error) {
	if _, err := library.SessionPath(projectID, sessionID); err != nil {
		return store.ChatMetadata{}, err
	}
	if library.store == nil {
		return store.ChatMetadata{}, errors.New("store not configured")
	}
	if update.Title != nil {
		trimmed := shorten(strings.TrimSpace(*update.Title), maxTitleLength)
		update.Title = &trimmed
	}
	return library.store.UpdateChatMetadata(projectID, sessionID, update, time.Now())
}

func sessionTitle(summary fileSummary, customTitle string) string {
	if customTitle != "" {
		return shorten(customTitle, maxTitleLength)
	}
	title := summary.title
	if title == "" {
		title = summary.firstText
	}
	if title == "" {
		return "Untitled session"
	}
	return shorten(title, maxTitleLength)
}

func (library *Library) summary(file sessionFile) fileSummary {
	library.mutex.Lock()
	cached, ok := library.summaries[file.path]
	library.mutex.Unlock()
	if ok && cached.size == file.size && cached.modTime.Equal(file.modTime) {
		return cached.summary
	}
	// Session files only grow, so continue where the last read stopped; start over if one shrank.
	if !ok || file.size < cached.size {
		cached = cachedSummary{}
	}
	summary, read := summarize(file.path, cached.read, cached.summary)
	library.mutex.Lock()
	library.summaries[file.path] = cachedSummary{size: file.size, modTime: file.modTime, read: read, summary: summary}
	library.mutex.Unlock()
	return summary
}

// summarize finds cwd, the latest AI title, the first prompt and where the session came from.
// Lines are filtered with a cheap byte search before JSON decoding, because some lines are megabytes long.
// Only complete lines are counted as read, so a line still being written is read again next time.
func summarize(path string, from int64, summary fileSummary) (fileSummary, int64) {
	file, err := os.Open(path)
	if err != nil {
		return summary, from
	}
	defer file.Close()
	if _, err := file.Seek(from, io.SeekStart); err != nil {
		return summary, from
	}
	reader := bufio.NewReaderSize(io.LimitReader(file, maxSummaryRead), 256*1024)
	read := from
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return summary, read
		}
		read += int64(len(line))
		summary.add(line)
	}
}

func (summary *fileSummary) add(line []byte) {
	isTitle := bytes.Contains(line, []byte(`"type":"ai-title"`))
	needsUserInfo := summary.cwd == "" || summary.entrypoint == "" || summary.firstText == ""
	isUser := needsUserInfo && bytes.Contains(line, []byte(`"type":"user"`))
	if !isTitle && !isUser {
		return
	}
	var entry record
	if json.Unmarshal(line, &entry) != nil {
		return
	}
	if entry.Type == "ai-title" {
		if title := strings.TrimSpace(entry.AITitle); title != "" {
			summary.title = title
		}
		return
	}
	if entry.Type != "user" {
		return
	}
	if summary.cwd == "" {
		summary.cwd = entry.Cwd
	}
	if summary.entrypoint == "" {
		summary.entrypoint = entry.Entrypoint
	}
	if summary.firstText == "" && !entry.IsMeta && !entry.IsSidechain {
		for _, item := range userItems(entry, "") {
			if item.Kind == "user" && item.Text != "" {
				summary.firstText = item.Text
				break
			}
		}
	}
}

func sourceName(entrypoint string) string {
	switch entrypoint {
	case "claude-vscode":
		return "VS Code"
	case "cli":
		return "CLI"
	case "sdk-cli", "sdk-ts", "sdk-py":
		return "SDK"
	case "tether":
		return "Phone"
	case "":
		return "Unknown"
	}
	return entrypoint
}

func shorten(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}
