package git

import (
	"fmt"
	"strings"
)

const (
	defaultLogLimit = 50
	maxLogLimit     = 200
)

type CommitRef struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type Commit struct {
	Hash      string      `json:"hash"`
	ShortHash string      `json:"shortHash"`
	Parents   []string    `json:"parents"`
	Refs      []CommitRef `json:"refs"`
	Author    string      `json:"author"`
	Date      string      `json:"date"`
	Subject   string      `json:"subject"`
}

type LogResult struct {
	Commits []Commit `json:"commits"`
	HasMore bool     `json:"hasMore"`
}

type CommitFile struct {
	Path    string `json:"path"`
	Status  string `json:"status"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Binary  bool   `json:"binary,omitempty"`
}

type CommitDetail struct {
	Hash    string       `json:"hash"`
	Subject string       `json:"subject"`
	Body    string       `json:"body"`
	Author  string       `json:"author"`
	Date    string       `json:"date"`
	Parents []string     `json:"parents"`
	Files   []CommitFile `json:"files"`
}

func (service *Service) Log(project, repoName string, limit, skip int) (LogResult, error) {
	folder, err := service.resolveRepo(project, repoName)
	if err != nil {
		return LogResult{}, err
	}
	if limit <= 0 {
		limit = defaultLogLimit
	} else if limit > maxLogLimit {
		limit = maxLogLimit
	}
	if skip < 0 {
		skip = 0
	}

	if !hasAnyCommits(folder) {
		return LogResult{Commits: []Commit{}, HasMore: false}, nil
	}

	raw, err := runGit(
		folder,
		readTimeout,
		true,
		"log",
		"--all",
		"--topo-order",
		"--decorate=full",
		fmt.Sprintf("--max-count=%d", limit+1),
		fmt.Sprintf("--skip=%d", skip),
		"--format=%H%x1f%h%x1f%P%x1f%D%x1f%an%x1f%aI%x1f%s%x00",
	)
	if err != nil {
		return LogResult{}, err
	}

	commits := parseLog(raw)
	hasMore := false
	if len(commits) > limit {
		hasMore = true
		commits = commits[:limit]
	}
	return LogResult{Commits: commits, HasMore: hasMore}, nil
}

func (service *Service) CommitDetail(project, repoName, hash string) (CommitDetail, error) {
	if !commitHashPattern.MatchString(hash) {
		return CommitDetail{}, ErrInvalidHash
	}
	folder, err := service.resolveRepo(project, repoName)
	if err != nil {
		return CommitDetail{}, err
	}

	raw, err := runGit(
		folder,
		readTimeout,
		true,
		"show",
		"--no-patch",
		"--format=%H%x1f%s%x1f%b%x1f%an%x1f%aI%x1f%P%x00",
		hash,
	)
	if err != nil {
		return CommitDetail{}, err
	}
	detail, ok := parseCommitDetail(raw)
	if !ok {
		return CommitDetail{}, ErrInvalidHash
	}

	nameStatusRaw, err := runGit(folder, readTimeout, true, "diff-tree", "--no-commit-id", "-r", "--name-status", "-z", "--root", detail.Hash)
	if err != nil {
		return CommitDetail{}, err
	}
	entries := parseNameStatus(nameStatusRaw)

	numstatRaw, err := runGit(folder, readTimeout, true, "diff-tree", "--no-commit-id", "-r", "--numstat", "-z", "--root", detail.Hash)
	if err != nil {
		return CommitDetail{}, err
	}
	stats := parseNumstat(numstatRaw)

	detail.Files = make([]CommitFile, 0, len(entries))
	for _, entry := range entries {
		stat := stats[entry.path]
		detail.Files = append(detail.Files, CommitFile{
			Path:    entry.path,
			Status:  entry.status,
			Added:   stat.added,
			Removed: stat.removed,
			Binary:  stat.binary,
		})
	}
	return detail, nil
}

func hasAnyCommits(folder string) bool {
	if hasHead(folder) {
		return true
	}
	out, err := runGit(folder, readTimeout, true, "show-ref")
	return err == nil && strings.TrimSpace(string(out)) != ""
}
