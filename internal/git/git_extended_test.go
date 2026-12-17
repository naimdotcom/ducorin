package git

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseExtendedOutputs(t *testing.T) {
	statusRaw := "# branch.oid 0123456789abcdef\x00# branch.head main\x00# branch.upstream origin/main\x00# branch.ab +3 -2\x00"
	status, _ := parseStatus([]byte(statusRaw))
	if status.Upstream != "origin/main" || status.Ahead != 3 || status.Behind != 2 {
		t.Fatalf("unexpected status upstream/ab: %+v", status)
	}

	branchesRaw := "*\x1fmain\x1forigin/main\x1fahead 1, behind 2\x1fInitial commit\x1f2026-12-16T10:00:00Z\x00\n" +
		" \x1ffeature/x\x1f\x1f\x1fWork in progress\x1f2026-12-15T09:00:00Z\x00\n"
	branches := parseLocalBranches([]byte(branchesRaw))
	if len(branches) != 2 {
		t.Fatalf("expected 2 branches, got %d", len(branches))
	}
	if !branches[0].Current || branches[0].Name != "main" || branches[0].Upstream != "origin/main" || branches[0].Ahead != 1 || branches[0].Behind != 2 {
		t.Fatalf("unexpected first branch: %+v", branches[0])
	}
	if branches[1].Current || branches[1].Name != "feature/x" || branches[1].Subject != "Work in progress" {
		t.Fatalf("unexpected second branch: %+v", branches[1])
	}

	remotesRaw := "origin/HEAD\x1forigin/main\x00\norigin/main\x1f\x00\norigin/dev\x1f\x00\n"
	remotes := parseRemoteBranches([]byte(remotesRaw))
	if len(remotes) != 2 || remotes[0].Name != "origin/main" || remotes[1].Name != "origin/dev" {
		t.Fatalf("unexpected remote branches: %+v", remotes)
	}

	refs := parseRefs("HEAD -> refs/heads/main, tag: refs/tags/v1.0, refs/heads/dev, refs/remotes/origin/main, refs/remotes/origin/HEAD, refs/stash")
	wantRefs := []CommitRef{
		{Name: "main", Kind: "head"},
		{Name: "v1.0", Kind: "tag"},
		{Name: "dev", Kind: "branch"},
		{Name: "origin/main", Kind: "remote"},
	}
	if !slices.Equal(refs, wantRefs) {
		t.Fatalf("parseRefs mismatch: got %+v, want %+v", refs, wantRefs)
	}

	logRaw := "0123456789abcdef0123456789abcdef01234567\x1f0123456\x1f1111111111111111111111111111111111111111 2222222222222222222222222222222222222222\x1fHEAD -> refs/heads/main\x1fAlice\x1f2026-12-16T12:00:00Z\x1fMerge branch\x00\n"
	commits := parseLog([]byte(logRaw))
	if len(commits) != 1 || len(commits[0].Parents) != 2 || commits[0].Author != "Alice" || len(commits[0].Refs) != 1 {
		t.Fatalf("unexpected parsed log: %+v", commits)
	}

	nameStatusRaw := "M\x00a.txt\x00R100\x00old.txt\x00new.txt\x00D\x00gone.txt\x00"
	entries := parseNameStatus([]byte(nameStatusRaw))
	if len(entries) != 3 || entries[0].status != "modified" || entries[1].path != "new.txt" || entries[1].status != "renamed" || entries[2].status != "deleted" {
		t.Fatalf("unexpected parseNameStatus: %+v", entries)
	}
}

func TestBranchesCheckoutAndSync(t *testing.T) {
	svc, root, repo := newTestRepo(t)

	bare := filepath.Join(root, "remote.git")
	if err := os.MkdirAll(bare, 0o700); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, bare, "init", "--bare", "-b", "main")
	runGitCmd(t, repo, "remote", "add", "origin", bare)

	// Push without upstream should set upstream to origin/main.
	if _, err := svc.Sync(testProject, ".", "push"); err != nil {
		t.Fatalf("Sync push failed: %v", err)
	}

	status, err := svc.Status(testProject)
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if !status.Repos[0].HasRemote || status.Repos[0].Upstream != "origin/main" {
		t.Fatalf("expected hasRemote=true and upstream=origin/main, got %+v", status.Repos[0])
	}

	// Create and switch to a new branch.
	if _, err := svc.Checkout(testProject, ".", "feature/test", true); err != nil {
		t.Fatalf("Checkout create failed: %v", err)
	}
	branches, err := svc.Branches(testProject, ".")
	if err != nil {
		t.Fatalf("Branches failed: %v", err)
	}
	if branches.Current != "feature/test" || branches.Detached || len(branches.Local) != 2 || len(branches.Remote) != 1 {
		t.Fatalf("unexpected branches result: %+v", branches)
	}

	// Invalid branch names must be rejected.
	for _, bad := range []string{"", "-flag", "bad..name", "bad~1"} {
		if _, err := svc.Checkout(testProject, ".", bad, true); !errors.Is(err, ErrInvalidBranch) {
			t.Fatalf("Checkout(%q) expected ErrInvalidBranch, got %v", bad, err)
		}
	}

	// Switch back to main and test fetch/pull/invalid action.
	if _, err := svc.Checkout(testProject, ".", "main", false); err != nil {
		t.Fatalf("Checkout main failed: %v", err)
	}
	if _, err := svc.Sync(testProject, ".", "fetch"); err != nil {
		t.Fatalf("Sync fetch failed: %v", err)
	}
	if _, err := svc.Sync(testProject, ".", "pull"); err != nil {
		t.Fatalf("Sync pull failed: %v", err)
	}
	if _, err := svc.Sync(testProject, ".", "force-push"); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("expected ErrInvalidAction, got %v", err)
	}
}

func TestLogAndCommitDetail(t *testing.T) {
	svc, _, repo := newTestRepo(t)

	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("updated\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "add", "a.txt")
	runGitCmd(t, repo, "commit", "-m", "second commit", "-m", "detailed body")

	logRes, err := svc.Log(testProject, ".", 1, 0)
	if err != nil {
		t.Fatalf("Log failed: %v", err)
	}
	if !logRes.HasMore || len(logRes.Commits) != 1 {
		t.Fatalf("expected 1 commit with hasMore=true, got %+v", logRes)
	}
	head := logRes.Commits[0]
	if head.Subject != "second commit" || head.Author != "Test User" || strings.Contains(head.Author, "@") {
		t.Fatalf("unexpected head commit: %+v", head)
	}

	detail, err := svc.CommitDetail(testProject, ".", head.Hash)
	if err != nil {
		t.Fatalf("CommitDetail failed: %v", err)
	}
	if detail.Subject != "second commit" || detail.Body != "detailed body" || len(detail.Files) != 1 || detail.Files[0].Path != "a.txt" {
		t.Fatalf("unexpected commit detail: %+v", detail)
	}

	if _, err := svc.CommitDetail(testProject, ".", "not-a-hash"); !errors.Is(err, ErrInvalidHash) {
		t.Fatalf("expected ErrInvalidHash, got %v", err)
	}
}

func TestStageUnstageDiscardAndStash(t *testing.T) {
	svc, _, repo := newTestRepo(t)

	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "untracked.txt"), []byte("temp\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Stage(testProject, ".", []string{"a.txt"}); err != nil {
		t.Fatalf("Stage failed: %v", err)
	}
	status, _ := svc.Status(testProject)
	aFile, _ := findFile(status.Repos[0].Files, "a.txt")
	if !aFile.Staged || aFile.Unstaged {
		t.Fatalf("expected a.txt staged only, got %+v", aFile)
	}

	if _, err := svc.Unstage(testProject, ".", []string{"a.txt"}); err != nil {
		t.Fatalf("Unstage failed: %v", err)
	}
	status, _ = svc.Status(testProject)
	aFile, _ = findFile(status.Repos[0].Files, "a.txt")
	if aFile.Staged || !aFile.Unstaged {
		t.Fatalf("expected a.txt unstaged only, got %+v", aFile)
	}

	// Stash push + pop
	if _, err := svc.Stash(testProject, ".", "push", "wip"); err != nil {
		t.Fatalf("Stash push failed: %v", err)
	}
	status, _ = svc.Status(testProject)
	if status.Repos[0].StashCount != 1 || len(status.Repos[0].Files) != 0 {
		t.Fatalf("expected stashCount=1 and clean files, got %+v", status.Repos[0])
	}
	if _, err := svc.Stash(testProject, ".", "pop", ""); err != nil {
		t.Fatalf("Stash pop failed: %v", err)
	}
	status, _ = svc.Status(testProject)
	if status.Repos[0].StashCount != 0 || len(status.Repos[0].Files) != 2 {
		t.Fatalf("expected stashCount=0 and 2 restored files, got %+v", status.Repos[0])
	}

	// Discard both tracked and untracked files.
	if _, err := svc.Discard(testProject, ".", []string{"a.txt", "untracked.txt"}); err != nil {
		t.Fatalf("Discard failed: %v", err)
	}
	status, _ = svc.Status(testProject)
	if len(status.Repos[0].Files) != 0 {
		t.Fatalf("expected clean repo after discard, got %+v", status.Repos[0].Files)
	}
	if _, err := os.Stat(filepath.Join(repo, "untracked.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected untracked.txt to be deleted")
	}
}
