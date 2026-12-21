// Package git inspects and commits changes in project repositories within allowedRoots.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"ducorin/internal/sessions"
)

const (
	readTimeout      = 15 * time.Second
	writeTimeout     = 60 * time.Second
	networkTimeout   = 120 * time.Second
	maxDiffBytes     = 512 * 1024
	binaryProbe      = 8000
	maxDiscoverDepth = 3
	maxDiscoverRepos = 32
)

var commitHashPattern = regexp.MustCompile("^[0-9a-f]{7,40}$")

var (
	ErrOutsideRoots  = errors.New("this folder is outside the folders Ducorin may access (allowedRoots in Ducorin's config.json)")
	ErrFolderMissing = errors.New("the project folder no longer exists")
	ErrNotRepo       = errors.New("this folder is not a git repository")
	ErrInvalidRepo   = errors.New("repository not found in project")
	ErrInvalidPath   = errors.New("invalid file path")
	ErrInvalidBranch = errors.New("invalid branch name")
	ErrInvalidHash   = errors.New("invalid commit hash")
	ErrInvalidAction = errors.New("invalid action")
	ErrEmptyMessage  = errors.New("commit message cannot be empty")
	ErrNoFiles       = errors.New("select at least one file to commit")
)

// CommandError carries git's own output when a command such as commit or a hook fails.
type CommandError struct {
	Message string
}

func (e *CommandError) Error() string {
	return e.Message
}

type RepoStatus struct {
	Name       string       `json:"name"`
	Branch     string       `json:"branch"`
	Upstream   string       `json:"upstream"`
	HasRemote  bool         `json:"hasRemote"`
	StashCount int          `json:"stashCount"`
	Ahead      int          `json:"ahead"`
	Behind     int          `json:"behind"`
	Files      []FileStatus `json:"files"`
}

type Status struct {
	Repos []RepoStatus `json:"repos"`
}

type CommitMessage struct {
	Message string `json:"message"`
}

type FileStatus struct {
	Path     string `json:"path"`
	OldPath  string `json:"oldPath,omitempty"`
	Status   string `json:"status"`
	Staged   bool   `json:"staged"`
	Unstaged bool   `json:"unstaged"`
	Added    int    `json:"added"`
	Removed  int    `json:"removed"`
	Binary   bool   `json:"binary,omitempty"`
}

type FileDiff struct {
	Path     string          `json:"path"`
	Status   string          `json:"status"`
	Hunks    []sessions.Hunk `json:"hunks,omitempty"`
	Summary  string          `json:"summary,omitempty"`
	Binary   bool            `json:"binary,omitempty"`
	TooLarge bool            `json:"tooLarge,omitempty"`
	Added    int             `json:"added"`
	Removed  int             `json:"removed"`
}

type CommitResult struct {
	Output string `json:"output"`
}

type Service struct {
	library          *sessions.Library
	allowedRoots     []string
	messageGenerator MessageGenerator
}

func New(library *sessions.Library, allowedRoots []string) *Service {
	return &Service{library: library, allowedRoots: allowedRoots}
}

func (service *Service) SetMessageGenerator(generator MessageGenerator) {
	service.messageGenerator = generator
}

type discoveredRepo struct {
	name string
	path string
}

func (service *Service) discoverRepos(project string) ([]discoveredRepo, error) {
	folder, err := service.library.ProjectPath(project)
	if err != nil {
		return nil, err
	}
	folder, err = service.allowedFolder(folder)
	if err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	var repos []discoveredRepo

	var topErr error
	if top, err := runGit(folder, readTimeout, true, "rev-parse", "--show-toplevel"); err == nil {
		topPath := filepath.FromSlash(strings.TrimRight(string(top), "\r\n"))
		var realTop string
		realTop, topErr = service.allowedFolder(topPath)
		if topErr == nil {
			seen[realTop] = true
			repos = append(repos, discoveredRepo{name: ".", path: realTop})
		}
	}

	service.walkRepos(folder, folder, 1, seen, &repos)
	if len(repos) == 0 && errors.Is(topErr, ErrOutsideRoots) {
		return nil, ErrOutsideRoots
	}
	return repos, nil
}

func (service *Service) walkRepos(rootFolder, currentDir string, depth int, seen map[string]bool, repos *[]discoveredRepo) {
	if depth > maxDiscoverDepth || len(*repos) >= maxDiscoverRepos {
		return
	}
	entries, err := os.ReadDir(currentDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if len(*repos) >= maxDiscoverRepos {
			return
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
			continue
		}
		subDir := filepath.Join(currentDir, name)
		if _, err := os.Lstat(filepath.Join(subDir, ".git")); err == nil {
			if realSub, err := service.allowedFolder(subDir); err == nil && !seen[realSub] {
				if rel, err := filepath.Rel(rootFolder, subDir); err == nil {
					seen[realSub] = true
					*repos = append(*repos, discoveredRepo{name: filepath.ToSlash(rel), path: realSub})
				}
			}
		}
		if depth < maxDiscoverDepth && len(*repos) < maxDiscoverRepos {
			service.walkRepos(rootFolder, subDir, depth+1, seen, repos)
		}
	}
}

func (service *Service) resolveRepo(project, repoName string) (string, error) {
	repos, err := service.discoverRepos(project)
	if err != nil {
		return "", err
	}
	for _, repo := range repos {
		if repo.name == repoName {
			return repo.path, nil
		}
	}
	return "", ErrInvalidRepo
}

// allowedFolder resolves symlinks first, so a link inside an allowed root can't point outside it.
func (service *Service) allowedFolder(folder string) (string, error) {
	real, err := filepath.EvalSymlinks(folder)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrFolderMissing
	}
	if err != nil {
		return "", err
	}
	for _, root := range service.allowedRoots {
		realRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		if real == realRoot || strings.HasPrefix(real, realRoot+string(filepath.Separator)) {
			return real, nil
		}
	}
	return "", ErrOutsideRoots
}

func (service *Service) Status(project string) (Status, error) {
	repos, err := service.discoverRepos(project)
	if err != nil {
		return Status{}, err
	}
	result := Status{Repos: make([]RepoStatus, 0, len(repos))}
	for _, repo := range repos {
		status, err := statusInFolder(repo.path)
		if err != nil {
			return Status{}, err
		}
		status.Name = repo.name
		result.Repos = append(result.Repos, status)
	}
	return result, nil
}

func statusInFolder(folder string) (RepoStatus, error) {
	raw, err := runGit(folder, readTimeout, true, "status", "--porcelain=v2", "--branch", "-z", "--untracked-files=all")
	if err != nil {
		return RepoStatus{}, err
	}
	status, unborn := parseStatus(raw)
	// Git lists a nested repository as an untracked folder; committing that would add a broken submodule link.
	status.Files = slices.DeleteFunc(status.Files, func(file FileStatus) bool { return strings.HasSuffix(file.Path, "/") })

	numstatArgs := []string{"diff", "--numstat", "-z", "--no-ext-diff", "--no-textconv"}
	if unborn {
		numstatArgs = append(numstatArgs, "--cached")
	} else {
		numstatArgs = append(numstatArgs, "HEAD")
	}
	if numstatRaw, err := runGit(folder, readTimeout, true, numstatArgs...); err == nil {
		stats := parseNumstat(numstatRaw)
		for i := range status.Files {
			if stat, ok := stats[status.Files[i].Path]; ok {
				status.Files[i].Added = stat.added
				status.Files[i].Removed = stat.removed
				status.Files[i].Binary = stat.binary
			}
		}
	}

	for i := range status.Files {
		if status.Files[i].Status != "untracked" {
			continue
		}
		added, binary := countUntrackedLines(folder, status.Files[i].Path)
		status.Files[i].Added = added
		status.Files[i].Binary = binary
	}

	if remoteOut, err := runGit(folder, readTimeout, true, "remote"); err == nil {
		status.HasRemote = len(bytes.TrimSpace(remoteOut)) > 0
	}
	if stashOut, err := runGit(folder, readTimeout, true, "stash", "list", "--format=%gd"); err == nil {
		status.StashCount = len(splitLines(string(stashOut)))
	}
	return status, nil
}

func (service *Service) Diff(project, repoName, relPath string) (FileDiff, error) {
	folder, err := service.resolveRepo(project, repoName)
	if err != nil {
		return FileDiff{}, err
	}
	if !isSafeRelPath(relPath) {
		return FileDiff{}, ErrInvalidPath
	}
	status, err := statusInFolder(folder)
	if err != nil {
		return FileDiff{}, err
	}
	entry, ok := findFile(status.Files, relPath)
	if !ok {
		return FileDiff{}, fmt.Errorf("%w: %s", ErrInvalidPath, relPath)
	}

	result := FileDiff{
		Path:    entry.Path,
		Status:  entry.Status,
		Added:   entry.Added,
		Removed: entry.Removed,
		Binary:  entry.Binary,
	}

	if entry.Status == "untracked" {
		return untrackedDiff(folder, result)
	}
	if entry.Binary {
		result.Summary = "Binary file changed."
		return result, nil
	}

	unborn := !hasHead(folder)
	diffArgs := []string{"diff", "--no-ext-diff", "--no-textconv", "-U3"}
	if unborn {
		diffArgs = append(diffArgs, "--cached")
	} else {
		diffArgs = append(diffArgs, "HEAD")
	}
	diffArgs = append(diffArgs, "--", entry.Path)

	raw, err := runGit(folder, readTimeout, true, diffArgs...)
	if err != nil {
		return FileDiff{}, err
	}
	if len(raw) > maxDiffBytes {
		result.TooLarge = true
		result.Summary = fmt.Sprintf("Diff is too large to display (%s).", formatSize(int64(len(raw))))
		return result, nil
	}
	if isBinaryDiffOutput(raw) {
		result.Binary = true
		result.Summary = "Binary file changed."
		return result, nil
	}
	hunks := parseUnifiedDiff(raw)
	if len(hunks) == 0 {
		result.Summary = emptyDiffSummary(entry.Status)
		return result, nil
	}
	result.Hunks = hunks
	return result, nil
}

func (service *Service) Commit(project, repoName, message string, files []string) (CommitResult, error) {
	folder, err := service.resolveRepo(project, repoName)
	if err != nil {
		return CommitResult{}, err
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return CommitResult{}, ErrEmptyMessage
	}
	unique := uniqueNonEmpty(files)
	if len(unique) == 0 {
		return CommitResult{}, ErrNoFiles
	}

	status, err := statusInFolder(folder)
	if err != nil {
		return CommitResult{}, err
	}
	// A rename is two paths; committing only the new one would leave the old file in the repository.
	paths := make([]string, 0, len(unique))
	var presentPaths []string
	for _, file := range unique {
		entry, ok := findFile(status.Files, file)
		if !ok || !isSafeRelPath(file) {
			return CommitResult{}, fmt.Errorf("%w: %s", ErrInvalidPath, file)
		}
		paths = append(paths, entry.Path)
		// A staged deletion no longer matches anything "git add" can see.
		if !(entry.Status == "deleted" && !entry.Unstaged) {
			presentPaths = append(presentPaths, entry.Path)
		}
		if entry.Status == "renamed" && entry.OldPath != "" {
			paths = append(paths, entry.OldPath)
		}
	}

	if len(presentPaths) > 0 {
		addArgs := append([]string{"add", "--"}, presentPaths...)
		if _, err := runGit(folder, writeTimeout, false, addArgs...); err != nil {
			return CommitResult{}, err
		}
	}

	commitArgs := append([]string{"commit", "--message=" + message, "--"}, paths...)
	output, err := runGit(folder, writeTimeout, false, commitArgs...)
	if err != nil {
		return CommitResult{}, err
	}
	return CommitResult{Output: strings.TrimSpace(string(output))}, nil
}

func (service *Service) SuggestMessage(ctx context.Context, project, repoName string, files []string) (CommitMessage, error) {
	if service.messageGenerator == nil {
		return CommitMessage{}, errors.New("commit message generation is not available")
	}
	folder, err := service.resolveRepo(project, repoName)
	if err != nil {
		return CommitMessage{}, err
	}
	status, err := statusInFolder(folder)
	if err != nil {
		return CommitMessage{}, err
	}
	unique := uniqueNonEmpty(files)
	stagedOnly := false
	if len(unique) == 0 {
		var staged []string
		var all []string
		for _, entry := range status.Files {
			all = append(all, entry.Path)
			if entry.Staged {
				staged = append(staged, entry.Path)
			}
		}
		if len(staged) > 0 {
			unique = staged
			stagedOnly = true
		} else {
			unique = all
		}
		if len(unique) == 0 {
			return CommitMessage{}, ErrNoFiles
		}
	} else {
		allStaged := true
		for _, file := range unique {
			entry, ok := findFile(status.Files, file)
			if !ok || !entry.Staged {
				allStaged = false
				break
			}
		}
		stagedOnly = allStaged
	}
	diffInput, err := buildCommitMessageInput(folder, status, unique, stagedOnly)
	if err != nil {
		return CommitMessage{}, err
	}
	message, err := service.messageGenerator.GenerateCommitMessage(ctx, diffInput)
	if err != nil {
		return CommitMessage{}, err
	}
	cleaned := cleanCommitMessage(message)
	if cleaned == "" {
		return CommitMessage{}, errors.New("could not generate a commit message")
	}
	return CommitMessage{Message: cleaned}, nil
}

func untrackedDiff(folder string, result FileDiff) (FileDiff, error) {
	fullPath := filepath.Join(folder, filepath.FromSlash(result.Path))
	info, err := os.Lstat(fullPath)
	if err != nil {
		return FileDiff{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, _ := os.Readlink(fullPath)
		result.Summary = fmt.Sprintf("Symbolic link to %s.", target)
		return result, nil
	}
	if !info.Mode().IsRegular() {
		result.Summary = "Special file."
		return result, nil
	}
	if info.Size() > maxDiffBytes {
		result.TooLarge = true
		result.Summary = fmt.Sprintf("Untracked file is too large to display (%s).", formatSize(info.Size()))
		return result, nil
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return FileDiff{}, err
	}
	if isBinaryData(data) {
		result.Binary = true
		result.Summary = fmt.Sprintf("Binary file (%s).", formatSize(info.Size()))
		return result, nil
	}
	if len(data) == 0 {
		result.Summary = "Empty untracked file."
		return result, nil
	}
	lines := splitLines(string(data))
	prefixed := make([]string, len(lines))
	for i, line := range lines {
		prefixed[i] = "+" + line
	}
	result.Hunks = []sessions.Hunk{{
		OldStart: 0,
		OldLines: 0,
		NewStart: 1,
		NewLines: len(prefixed),
		Lines:    prefixed,
	}}
	result.Added = len(prefixed)
	return result, nil
}

func hasHead(folder string) bool {
	_, err := runGit(folder, readTimeout, true, "rev-parse", "--verify", "--quiet", "HEAD")
	return err == nil
}

func runGit(folder string, timeout time.Duration, readOnly bool, args ...string) ([]byte, error) {
	// Literal pathspecs stop a file named like "*.txt" from matching other files.
	return runGitCommand(folder, timeout, readOnly, append([]string{"--literal-pathspecs"}, args...)...)
}

// runGitWithoutPaths is for commands that take no paths from the user. git stash needs it: it clears
// untracked files with the ":/" pathspec, which --literal-pathspecs turns into a file name that matches nothing.
func runGitWithoutPaths(folder string, timeout time.Duration, readOnly bool, args ...string) ([]byte, error) {
	return runGitCommand(folder, timeout, readOnly, args...)
}

func runGitCommand(folder string, timeout time.Duration, readOnly bool, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Disable fsmonitor and external diff drivers so viewing a repo cannot execute config-defined code.
	fullArgs := make([]string, 0, len(args)+4)
	fullArgs = append(fullArgs, "-c", "core.fsmonitor=false", "-c", "diff.external=")
	fullArgs = append(fullArgs, args...)

	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	cmd.Dir = folder
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if readOnly {
		env = append(env, "GIT_OPTIONAL_LOCKS=0")
	}
	cmd.Env = env

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.Bytes(), nil
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("git timed out: %w", ctx.Err())
	}
	errText := strings.TrimSpace(stderr.String())
	if errText == "" {
		errText = strings.TrimSpace(stdout.String())
	}
	if strings.Contains(strings.ToLower(errText), "not a git repository") {
		return nil, ErrNotRepo
	}
	if errText == "" {
		errText = err.Error()
	}
	return nil, &CommandError{Message: errText}
}

func isSafeRelPath(path string) bool {
	if path == "" || strings.ContainsRune(path, 0) || filepath.IsAbs(path) {
		return false
	}
	cleaned := filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
	return cleaned != "." && cleaned != ".." && !strings.HasPrefix(cleaned, "../")
}

func validateBranchName(folder, branch string) error {
	if branch == "" || strings.HasPrefix(branch, "-") || strings.ContainsRune(branch, 0) {
		return ErrInvalidBranch
	}
	if _, err := runGit(folder, readTimeout, true, "check-ref-format", "--branch", branch); err != nil {
		return ErrInvalidBranch
	}
	return nil
}

func findFile(files []FileStatus, path string) (FileStatus, bool) {
	for _, file := range files {
		if file.Path == path {
			return file, true
		}
	}
	return FileStatus{}, false
}

func uniqueNonEmpty(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	result := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		result = append(result, path)
	}
	return result
}

func emptyDiffSummary(status string) string {
	switch status {
	case "renamed":
		return "File renamed with no content changes."
	case "added":
		return "Empty file added."
	case "deleted":
		return "Empty file deleted."
	default:
		return "File mode or metadata changed (no content diff)."
	}
}
