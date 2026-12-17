package git

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCommitRenameAndPatternLikeName(t *testing.T) {
	svc, _, repo := newTestRepo(t)
	runGitCmd(t, repo, "mv", "a.txt", "renamed.txt")
	for _, name := range []string{"[x].md", "x.md"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := svc.Commit(testProject, ".", "rename and bracket file", []string{"renamed.txt", "[x].md"}); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}

	status, err := svc.Status(testProject)
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Repos) != 1 || len(status.Repos[0].Files) != 1 || status.Repos[0].Files[0].Path != "x.md" {
		t.Fatalf("expected only x.md left uncommitted, got %+v", status.Repos)
	}
}

func TestStatusHidesNestedRepositoryFromItsParent(t *testing.T) {
	svc, _, repo := newTestRepo(t)
	nested := filepath.Join(repo, "nested")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, nested, "init")
	if err := os.WriteFile(filepath.Join(nested, "b.txt"), []byte("b\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	status, err := svc.Status(testProject)
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Repos) != 2 || len(status.Repos[0].Files) != 0 || len(status.Repos[1].Files) != 1 {
		t.Fatalf("expected the nested file only under the nested repository, got %+v", status.Repos)
	}
}
