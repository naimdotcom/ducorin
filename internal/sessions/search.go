package sessions

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"tether/internal/store"
)

const maxSearchResults = 50

type SearchResult struct {
	Project     string    `json:"project"`
	ProjectName string    `json:"projectName"`
	Session     string    `json:"session"`
	Title       string    `json:"title"`
	Snippet     string    `json:"snippet"`
	LastActive  time.Time `json:"lastActive"`
	Pinned      bool      `json:"pinned,omitempty"`
	Archived    bool      `json:"archived,omitempty"`
}

type searchCandidate struct {
	projectID   string
	projectName string
	file        sessionFile
}

// Search streams through Claude session files newest-first, matching project names, chat titles,
// and user/assistant message text.
func (library *Library) Search(ctx context.Context, query string) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []SearchResult{}, nil
	}
	entries, err := os.ReadDir(library.root)
	if errors.Is(err, os.ErrNotExist) {
		return []SearchResult{}, nil
	}
	if err != nil {
		return nil, err
	}

	var allMeta map[string]store.ChatMetadata
	if library.store != nil {
		allMeta, err = library.store.AllChatMetadata()
		if err != nil {
			return nil, err
		}
	}

	var candidates []searchCandidate
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.IsDir() || !isSafeName(entry.Name()) {
			continue
		}
		files, err := library.sessionFiles(filepath.Join(library.root, entry.Name()))
		if err != nil || len(files) == 0 {
			continue
		}
		candidates = append(candidates, library.projectSearchCandidates(entry.Name(), files)...)
	}

	return library.searchCandidates(ctx, candidates, query, true, func(projectID, sessionID string) store.ChatMetadata {
		return allMeta[projectID+"/"+sessionID]
	})
}

// SearchProject searches chat titles and message text within a single project, newest-first.
func (library *Library) SearchProject(ctx context.Context, projectID, query string) ([]SearchResult, error) {
	dir, err := library.projectDir(projectID)
	if err != nil {
		return nil, err
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return []SearchResult{}, nil
	}
	files, err := library.sessionFiles(dir)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return []SearchResult{}, nil
	}

	var projectMeta map[string]store.ChatMetadata
	if library.store != nil {
		projectMeta, err = library.store.ProjectChatMetadata(projectID)
		if err != nil {
			return nil, err
		}
	}

	candidates := library.projectSearchCandidates(projectID, files)
	return library.searchCandidates(ctx, candidates, query, false, func(_, sessionID string) store.ChatMetadata {
		return projectMeta[sessionID]
	})
}

func (library *Library) projectSearchCandidates(projectID string, files []sessionFile) []searchCandidate {
	path := library.folderOf(files)
	projectName := filepath.Base(path)
	if path == "" {
		projectName = projectID
	}
	candidates := make([]searchCandidate, 0, len(files))
	for _, file := range files {
		candidates = append(candidates, searchCandidate{
			projectID:   projectID,
			projectName: projectName,
			file:        file,
		})
	}
	return candidates
}

func (library *Library) searchCandidates(
	ctx context.Context,
	candidates []searchCandidate,
	query string,
	matchProjectName bool,
	metaOf func(projectID, sessionID string) store.ChatMetadata,
) ([]SearchResult, error) {
	sort.Slice(candidates, func(a, b int) bool {
		return candidates[a].file.modTime.After(candidates[b].file.modTime)
	})

	queryLower := strings.ToLower(query)
	results := []SearchResult{}
	for _, candidate := range candidates {
		if len(results) >= maxSearchResults {
			break
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		meta := metaOf(candidate.projectID, candidate.file.id)
		summary := library.summary(candidate.file)
		title := sessionTitle(summary, meta.Title)

		var snippet string
		matched := false
		if strings.Contains(strings.ToLower(title), queryLower) {
			snippet = title
			matched = true
		} else if matchProjectName && strings.Contains(strings.ToLower(candidate.projectName), queryLower) {
			snippet = "Project: " + candidate.projectName
			matched = true
		} else {
			var err error
			snippet, matched, err = searchFile(ctx, candidate.file.path, queryLower)
			if err != nil {
				return nil, err
			}
		}
		if !matched {
			continue
		}
		results = append(results, SearchResult{
			Project:     candidate.projectID,
			ProjectName: candidate.projectName,
			Session:     candidate.file.id,
			Title:       title,
			Snippet:     snippet,
			LastActive:  candidate.file.modTime,
			Pinned:      meta.Pinned,
			Archived:    meta.Archived,
		})
	}
	return results, nil
}

func searchFile(ctx context.Context, path, queryLower string) (string, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", false, nil
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 && mayContain(line, queryLower) && (bytes.Contains(line, []byte(`"user"`)) || bytes.Contains(line, []byte(`"assistant"`))) {
			var entry record
			if json.Unmarshal(line, &entry) == nil && !entry.IsSidechain {
				if text := extractSearchableText(entry); text != "" {
					if snippet, ok := matchSnippet(text, queryLower); ok {
						return snippet, true, nil
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
	return "", false, nil
}

// mayContain skips decoding lines that cannot match. A query JSON would store unchanged is checked
// against the raw line; any other query decodes every line.
func mayContain(line []byte, queryLower string) bool {
	for _, character := range []byte(queryLower) {
		plain := character == ' ' || (character >= 'a' && character <= 'z') || (character >= '0' && character <= '9')
		if !plain {
			return true
		}
	}
	return containsFoldASCII(line, queryLower)
}

func containsFoldASCII(line []byte, queryLower string) bool {
	first := queryLower[0]
	upperFirst := first
	if first >= 'a' && first <= 'z' {
		upperFirst = first - 'a' + 'A'
	}
	for _, start := range []byte{first, upperFirst} {
		for offset := 0; offset+len(queryLower) <= len(line); {
			found := bytes.IndexByte(line[offset:len(line)-len(queryLower)+1], start)
			if found < 0 {
				break
			}
			offset += found
			if strings.EqualFold(string(line[offset:offset+len(queryLower)]), queryLower) {
				return true
			}
			offset++
		}
		if first == upperFirst {
			break
		}
	}
	return false
}

func extractSearchableText(entry record) string {
	if entry.Message == nil {
		return ""
	}
	switch entry.Type {
	case "user":
		if entry.IsMeta {
			return ""
		}
		var text string
		if json.Unmarshal(entry.Message.Content, &text) == nil {
			return strings.TrimSpace(contextTagPattern.ReplaceAllString(text, ""))
		}
		var blocks []contentBlock
		if json.Unmarshal(entry.Message.Content, &blocks) == nil {
			var texts []string
			for _, block := range blocks {
				if block.Type == "text" && block.Text != "" {
					texts = append(texts, block.Text)
				}
			}
			joined := strings.Join(texts, "\n")
			return strings.TrimSpace(contextTagPattern.ReplaceAllString(joined, ""))
		}
	case "assistant":
		var blocks []contentBlock
		if json.Unmarshal(entry.Message.Content, &blocks) == nil {
			var texts []string
			for _, block := range blocks {
				if block.Type == "text" && block.Text != "" {
					texts = append(texts, block.Text)
				}
			}
			return strings.TrimSpace(strings.Join(texts, "\n"))
		}
		var text string
		if json.Unmarshal(entry.Message.Content, &text) == nil {
			return strings.TrimSpace(text)
		}
	}
	return ""
}

func matchSnippet(text, queryLower string) (string, bool) {
	lower := strings.ToLower(text)
	idx := strings.Index(lower, queryLower)
	if idx < 0 {
		return "", false
	}
	if len(lower) != len(text) {
		return shorten(text, 140), true
	}
	const beforeBytes = 50
	const afterBytes = 90
	start := max(0, idx-beforeBytes)
	for start < idx && !utf8.RuneStart(text[start]) {
		start++
	}
	if start > 0 {
		if sp := strings.IndexByte(text[start:idx], ' '); sp >= 0 && sp < 20 {
			start += sp + 1
		}
	}
	end := min(len(text), idx+len(queryLower)+afterBytes)
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end++
	}
	if end < len(text) {
		if sp := strings.LastIndexByte(text[idx+len(queryLower):end], ' '); sp > 0 && end-(idx+len(queryLower)+sp) < 20 {
			end = idx + len(queryLower) + sp
		}
	}
	snippet := strings.Join(strings.Fields(text[start:end]), " ")
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(text) {
		snippet = snippet + "…"
	}
	return snippet, true
}
