package git

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ducorin/internal/sessions"
)

const testProject, testSession = "-work-app", "abc-123"

func newTestRepo(t *testing.T) (*Service, string, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	allowed := filepath.Join(root, "work")
	repo := filepath.Join(allowed, "app")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}

	projects := filepath.Join(root, "projects")
	if err := os.MkdirAll(filepath.Join(projects, testProject), 0o700); err != nil {
		t.Fatal(err)
	}
	line, _ := json.Marshal(map[string]any{
		"type":    "user",
		"cwd":     repo,
		"message": map[string]any{"role": "user", "content": "hi"},
	})
	if err := os.WriteFile(filepath.Join(projects, testProject, testSession+".jsonl"), append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	runGitCmd(t, repo, "init", "-b", "main")
	runGitCmd(t, repo, "config", "user.name", "Test User")
	runGitCmd(t, repo, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "b.txt"), []byte("alpha\nbeta\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "add", "a.txt", "b.txt")
	runGitCmd(t, repo, "commit", "-m", "initial")

	svc := New(sessions.NewLibrary(projects), []string{allowed})
	return svc, root, repo
}

func runGitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func TestAllowedRootsAndSymlinkEscape(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	allowed := filepath.Join(root, "allowed")
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(allowed, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	escapeLink := filepath.Join(allowed, "escape")
	if err := os.Symlink(outside, escapeLink); err != nil {
		t.Fatal(err)
	}

	projects := filepath.Join(root, "projects")
	if err := os.MkdirAll(filepath.Join(projects, testProject), 0o700); err != nil {
		t.Fatal(err)
	}
	line, _ := json.Marshal(map[string]any{
		"type":    "user",
		"cwd":     escapeLink,
		"message": map[string]any{"role": "user", "content": "hi"},
	})
	if err := os.WriteFile(filepath.Join(projects, testProject, testSession+".jsonl"), append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := New(sessions.NewLibrary(projects), []string{allowed})
	_, err = svc.Status(testProject)
	if !errors.Is(err, ErrOutsideRoots) {
		t.Fatalf("expected ErrOutsideRoots for symlink escape, got %v", err)
	}
}

func TestStatusAndDiff(t *testing.T) {
	svc, _, repo := newTestRepo(t)

	// Staged + unstaged modification to a.txt, plus an untracked file.
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\nTWO\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "add", "a.txt")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\nTWO\nthree\nfour\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "new.txt"), []byte("hello\nworld\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	status, err := svc.Status(testProject)
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if len(status.Repos) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(status.Repos))
	}
	repoStatus := status.Repos[0]
	if repoStatus.Name != "." || repoStatus.Branch != "main" {
		t.Fatalf("expected root repo on branch main, got %+v", repoStatus)
	}
	if len(repoStatus.Files) != 2 {
		t.Fatalf("expected 2 changed files, got %d: %+v", len(repoStatus.Files), repoStatus.Files)
	}

	aStatus, ok := findFile(repoStatus.Files, "a.txt")
	if !ok || !aStatus.Staged || !aStatus.Unstaged || aStatus.Added != 2 || aStatus.Removed != 1 {
		t.Fatalf("unexpected status for a.txt: %+v", aStatus)
	}
	newStatus, ok := findFile(repoStatus.Files, "new.txt")
	if !ok || newStatus.Status != "untracked" || newStatus.Added != 2 {
		t.Fatalf("unexpected status for new.txt: %+v", newStatus)
	}

	// Diff for a.txt should combine staged + unstaged against HEAD.
	aDiff, err := svc.Diff(testProject, ".", "a.txt")
	if err != nil {
		t.Fatalf("Diff a.txt failed: %v", err)
	}
	if len(aDiff.Hunks) == 0 {
		t.Fatalf("expected hunks for a.txt, got none (summary=%q)", aDiff.Summary)
	}
	joined := strings.Join(aDiff.Hunks[0].Lines, "\n")
	if !strings.Contains(joined, "-two") || !strings.Contains(joined, "+TWO") || !strings.Contains(joined, "+four") {
		t.Fatalf("unexpected diff lines for a.txt:\n%s", joined)
	}

	// Diff for untracked file should show all lines as added.
	newDiff, err := svc.Diff(testProject, ".", "new.txt")
	if err != nil {
		t.Fatalf("Diff new.txt failed: %v", err)
	}
	if len(newDiff.Hunks) != 1 || newDiff.Hunks[0].OldStart != 0 || newDiff.Hunks[0].NewStart != 1 {
		t.Fatalf("unexpected untracked hunks: %+v", newDiff.Hunks)
	}
	if got := strings.Join(newDiff.Hunks[0].Lines, "\n"); got != "+hello\n+world" {
		t.Fatalf("unexpected untracked lines: %q", got)
	}

	// Path traversal should fail.
	if _, err := svc.Diff(testProject, ".", "../outside.txt"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("expected ErrInvalidPath for traversal, got %v", err)
	}
}

func TestBinaryAndLargeFilesSummarized(t *testing.T) {
	svc, _, repo := newTestRepo(t)

	if err := os.WriteFile(filepath.Join(repo, "img.bin"), []byte{0x89, 0x50, 0x4e, 0x47, 0x00, 0x01}, 0o600); err != nil {
		t.Fatal(err)
	}
	large := strings.Repeat("a", maxDiffBytes+100)
	if err := os.WriteFile(filepath.Join(repo, "huge.txt"), []byte(large), 0o600); err != nil {
		t.Fatal(err)
	}

	binDiff, err := svc.Diff(testProject, ".", "img.bin")
	if err != nil {
		t.Fatalf("Diff img.bin failed: %v", err)
	}
	if !binDiff.Binary || len(binDiff.Hunks) != 0 || binDiff.Summary == "" {
		t.Fatalf("expected binary summary, got %+v", binDiff)
	}

	largeDiff, err := svc.Diff(testProject, ".", "huge.txt")
	if err != nil {
		t.Fatalf("Diff huge.txt failed: %v", err)
	}
	if !largeDiff.TooLarge || len(largeDiff.Hunks) != 0 || largeDiff.Summary == "" {
		t.Fatalf("expected tooLarge summary, got %+v", largeDiff)
	}
}

func TestExternalDiffDriverDisabled(t *testing.T) {
	svc, _, repo := newTestRepo(t)
	marker := filepath.Join(repo, "ran_external_diff")
	runGitCmd(t, repo, "config", "diff.external", "touch "+marker)

	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Diff(testProject, ".", "a.txt"); err != nil {
		t.Fatalf("Diff failed with diff.external configured: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("diff.external was executed when viewing diff")
	}
}

func TestCommitSelectedFilesOnlyAndHooks(t *testing.T) {
	svc, _, repo := newTestRepo(t)

	// Stage a.txt, modify b.txt, add untracked c.txt and "-dash.txt".
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("staged change\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "add", "a.txt")
	if err := os.WriteFile(filepath.Join(repo, "b.txt"), []byte("b changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "-dash.txt"), []byte("dash\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Commit only b.txt and -dash.txt; a.txt must remain uncommitted.
	if _, err := svc.Commit(testProject, ".", "commit selected", []string{"b.txt", "-dash.txt"}); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}

	status, err := svc.Status(testProject)
	if err != nil {
		t.Fatalf("Status after commit failed: %v", err)
	}
	if len(status.Repos) != 1 || len(status.Repos[0].Files) != 1 || status.Repos[0].Files[0].Path != "a.txt" {
		t.Fatalf("expected only a.txt remaining in status, got %+v", status.Repos)
	}

	// Reject paths not in status.
	if _, err := svc.Commit(testProject, ".", "bad", []string{"nonexistent.txt"}); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("expected ErrInvalidPath, got %v", err)
	}

	// Repo pre-commit hook runs and its output is returned on failure.
	hookPath := filepath.Join(repo, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(hookPath, []byte("#!/bin/sh\necho 'lint failed on purpose' >&2\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Commit(testProject, ".", "should fail hook", []string{"a.txt"})
	var cmdErr *CommandError
	if !errors.As(err, &cmdErr) || !strings.Contains(cmdErr.Message, "lint failed on purpose") {
		t.Fatalf("expected CommandError with hook output, got %v", err)
	}
}

func TestParseStatusBranchAndRenames(t *testing.T) {
	raw := strings.Join([]string{
		"# branch.oid 0123456789abcdef",
		"# branch.head feature/test",
		"# branch.upstream origin/feature/test",
		"# branch.ab +2 -1",
		"2 R. N... 100644 100644 100644 abc def R100 new.go\x00old.go",
		"u UU N... 100644 100644 100644 100644 abc def ghi conflict.go",
	}, "\x00") + "\x00"

	status, unborn := parseStatus([]byte(raw))
	if unborn {
		t.Fatal("expected unborn=false")
	}
	if status.Branch != "feature/test" || status.Ahead != 2 || status.Behind != 1 {
		t.Fatalf("unexpected branch info: %+v", status)
	}
	if len(status.Files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(status.Files))
	}
	if status.Files[0].Status != "renamed" || status.Files[0].Path != "new.go" || status.Files[0].OldPath != "old.go" || !status.Files[0].Staged {
		t.Fatalf("unexpected rename entry: %+v", status.Files[0])
	}
	if status.Files[1].Status != "conflicted" || status.Files[1].Path != "conflict.go" {
		t.Fatalf("unexpected conflict entry: %+v", status.Files[1])
	}
}

func writeSessionProject(t *testing.T, root, project, cwd string) string {
	t.Helper()
	projects := filepath.Join(root, "projects")
	if err := os.MkdirAll(filepath.Join(projects, project), 0o700); err != nil {
		t.Fatal(err)
	}
	line, _ := json.Marshal(map[string]any{
		"type":    "user",
		"cwd":     cwd,
		"message": map[string]any{"role": "user", "content": "hi"},
	})
	if err := os.WriteFile(filepath.Join(projects, project, testSession+".jsonl"), append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return projects
}

func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, dir, "init", "-b", "main")
	runGitCmd(t, dir, "config", "user.name", "Test User")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, dir, "add", "README.md")
	runGitCmd(t, dir, "commit", "-m", "init")
}

func TestMultiRepoDiscoveryFiltersAndRepoCheck(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	allowed := filepath.Join(root, "work")
	workspace := filepath.Join(allowed, "multi")
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatal(err)
	}

	// Depth 1, 2, 3 repos should be discovered.
	initGitRepo(t, filepath.Join(workspace, "api"))
	initGitRepo(t, filepath.Join(workspace, "packages", "web"))
	initGitRepo(t, filepath.Join(workspace, "a", "b", "c"))

	// Depth 4 should be skipped.
	initGitRepo(t, filepath.Join(workspace, "a", "b", "c", "too-deep"))

	// node_modules, vendor, hidden folders, and symlinks should be skipped.
	initGitRepo(t, filepath.Join(workspace, "node_modules", "pkg"))
	initGitRepo(t, filepath.Join(workspace, "vendor", "lib"))
	initGitRepo(t, filepath.Join(workspace, ".hidden-repo"))

	outsideRepo := filepath.Join(root, "outside-repo")
	initGitRepo(t, outsideRepo)
	if err := os.Symlink(outsideRepo, filepath.Join(workspace, "linked-repo")); err != nil {
		t.Fatal(err)
	}

	projects := writeSessionProject(t, root, testProject, workspace)
	svc := New(sessions.NewLibrary(projects), []string{allowed})

	status, err := svc.Status(testProject)
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	var names []string
	for _, repo := range status.Repos {
		names = append(names, repo.Name)
	}
	want := []string{"a/b/c", "api", "packages/web"}
	if !slices.Equal(names, want) {
		t.Fatalf("expected repos %v, got %v", want, names)
	}

	// Repo path check: only discovered repos are accepted.
	for _, rejected := range []string{"", ".", "../outside-repo", "node_modules/pkg", "linked-repo", "a/b/c/too-deep"} {
		if _, err := svc.Diff(testProject, rejected, "README.md"); !errors.Is(err, ErrInvalidRepo) {
			t.Fatalf("Diff(%q) expected ErrInvalidRepo, got %v", rejected, err)
		}
		if _, err := svc.Commit(testProject, rejected, "msg", []string{"README.md"}); !errors.Is(err, ErrInvalidRepo) {
			t.Fatalf("Commit(%q) expected ErrInvalidRepo, got %v", rejected, err)
		}
	}
}

func TestDiscoveryBoundedCount(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	allowed := filepath.Join(root, "work")
	workspace := filepath.Join(allowed, "many")
	for i := 0; i < maxDiscoverRepos+5; i++ {
		initGitRepo(t, filepath.Join(workspace, fmt.Sprintf("repo-%02d", i)))
	}
	projects := writeSessionProject(t, root, testProject, workspace)
	svc := New(sessions.NewLibrary(projects), []string{allowed})

	repos, err := svc.discoverRepos(testProject)
	if err != nil {
		t.Fatalf("discoverRepos failed: %v", err)
	}
	if len(repos) != maxDiscoverRepos {
		t.Fatalf("expected %d bounded repos, got %d", maxDiscoverRepos, len(repos))
	}
}

func TestProjectInsideBiggerRepoAndNoRepo(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	allowed := filepath.Join(root, "work")
	bigRepo := filepath.Join(allowed, "monorepo")
	initGitRepo(t, bigRepo)
	subFolder := filepath.Join(bigRepo, "apps", "web")
	if err := os.MkdirAll(subFolder, 0o700); err != nil {
		t.Fatal(err)
	}

	projects := writeSessionProject(t, root, testProject, subFolder)
	svc := New(sessions.NewLibrary(projects), []string{allowed})

	status, err := svc.Status(testProject)
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if len(status.Repos) != 1 || status.Repos[0].Name != "." {
		t.Fatalf("expected single enclosing repo '.', got %+v", status.Repos)
	}

	// Empty project folder with no git repo returns empty slice without error.
	emptyDir := filepath.Join(allowed, "plain")
	if err := os.MkdirAll(emptyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	projects2 := writeSessionProject(t, root, "-work-plain", emptyDir)
	svc2 := New(sessions.NewLibrary(projects2), []string{allowed})
	status2, err := svc2.Status("-work-plain")
	if err != nil {
		t.Fatalf("Status on plain folder failed: %v", err)
	}
	if len(status2.Repos) != 0 {
		t.Fatalf("expected 0 repos, got %+v", status2.Repos)
	}
}

func TestClaudeMessageArgsAndCleaning(t *testing.T) {
	args := ClaudeMessageArgs("")
	requiredPairs := [][2]string{
		{"--model", "haiku"},
		{"--effort", "medium"},
		{"--tools", ""},
		{"--setting-sources", ""},
		{"--settings", `{"disableAllHooks":true}`},
	}
	for _, flag := range []string{"-p", "--no-session-persistence", "--strict-mcp-config", "--disable-slash-commands"} {
		if !slices.Contains(args, flag) {
			t.Fatalf("expected flag %q in %v", flag, args)
		}
	}
	for _, pair := range requiredPairs {
		idx := slices.Index(args, pair[0])
		if idx < 0 || idx+1 >= len(args) || args[idx+1] != pair[1] {
			t.Fatalf("expected %q %q in %v", pair[0], pair[1], args)
		}
	}

	raw := "```text\n\"Add multi-repo support\"\n\n* Discover nested repos\n- Skip secret files\n* Cap diff size\n- Fourth bullet ignored\nCo-Authored-By: Claude <noreply@anthropic.com>\nGenerated by Claude Code 🤖\n```"
	cleaned := cleanCommitMessage(raw)
	want := "Add multi-repo support\n\n- Discover nested repos\n- Skip secret files\n- Cap diff size"
	if cleaned != want {
		t.Fatalf("cleanCommitMessage mismatch:\ngot:\n%s\nwant:\n%s", cleaned, want)
	}
}

type fakeMessageGenerator struct {
	gotInput string
	reply    string
	err      error
}

func (f *fakeMessageGenerator) GenerateCommitMessage(_ context.Context, diffInput string) (string, error) {
	f.gotInput = diffInput
	return f.reply, f.err
}

func TestSuggestMessageInputFilteringAndTruncation(t *testing.T) {
	svc, _, repo := newTestRepo(t)
	fake := &fakeMessageGenerator{reply: "\"Update a.txt and skip secrets\"\n\nCo-Authored-By: Claude"}
	svc.SetMessageGenerator(fake)

	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("updated content\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".env"), []byte("API_KEY=supersecret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "server.pem"), []byte("PRIVATE KEY\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "pic.bin"), []byte{0x00, 0x01, 0x02}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "big.txt"), []byte(strings.Repeat("line\n", 10000)), 0o600); err != nil {
		t.Fatal(err)
	}

	msg, err := svc.SuggestMessage(context.Background(), testProject, ".", []string{"a.txt", ".env", "server.pem", "pic.bin", "big.txt"})
	if err != nil {
		t.Fatalf("SuggestMessage failed: %v", err)
	}
	if msg.Message != "Update a.txt and skip secrets" {
		t.Fatalf("unexpected cleaned message: %q", msg.Message)
	}
	if strings.Contains(fake.gotInput, "supersecret") || strings.Contains(fake.gotInput, "PRIVATE KEY") {
		t.Fatalf("secret file contents leaked into generator input:\n%s", fake.gotInput)
	}
	if !strings.Contains(fake.gotInput, ".env (skipped: potential secret file)") {
		t.Fatalf("expected .env skip note in input:\n%s", fake.gotInput)
	}
	if !strings.Contains(fake.gotInput, "pic.bin (untracked, binary file)") {
		t.Fatalf("expected binary file note in input:\n%s", fake.gotInput)
	}
	if !strings.Contains(fake.gotInput, "[diff truncated at 30 KB") {
		t.Fatalf("expected truncation note in input, len=%d", len(fake.gotInput))
	}
}

func TestSuggestMessagePrefersStagedChanges(t *testing.T) {
	svc, _, repo := newTestRepo(t)
	fake := &fakeMessageGenerator{reply: "Stage only staged edit"}
	svc.SetMessageGenerator(fake)

	// Unstaged edit only: should be included when nothing is staged.
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("unstaged line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SuggestMessage(context.Background(), testProject, ".", nil); err != nil {
		t.Fatalf("SuggestMessage unstaged failed: %v", err)
	}
	if !strings.Contains(fake.gotInput, "unstaged line") {
		t.Fatalf("expected unstaged change when nothing is staged:\n%s", fake.gotInput)
	}

	// Stage one change, then add an unstaged change to the same file: should only include the staged change.
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("staged line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", repo, "add", "a.txt").CombinedOutput(); err != nil {
		t.Fatalf("git add failed: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("staged line\nunstaged extra\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SuggestMessage(context.Background(), testProject, ".", nil); err != nil {
		t.Fatalf("SuggestMessage staged failed: %v", err)
	}
	if !strings.Contains(fake.gotInput, "staged line") {
		t.Fatalf("expected staged change in input:\n%s", fake.gotInput)
	}
	if strings.Contains(fake.gotInput, "unstaged extra") {
		t.Fatalf("expected unstaged extra to be excluded when staged changes exist:\n%s", fake.gotInput)
	}
}
