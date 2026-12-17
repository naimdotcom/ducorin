package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var ErrClaudeNotFound = errors.New("Claude Code (the claude command) was not found on this Mac")

const pathMarker = "__TETHER_PATH__"

// loginShellPath asks the user's login shell for PATH. The menu bar app starts with launchd's short
// PATH, which has neither claude nor the tools Claude runs (git, node, …).
func loginShellPath() string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// The marker skips anything a profile script prints before it.
	output, err := exec.CommandContext(ctx, shell, "-l", "-c", `printf '`+pathMarker+`%s' "$PATH"`).Output()
	if _, path, found := strings.Cut(string(output), pathMarker); err == nil && found && path != "" {
		return path
	}
	return os.Getenv("PATH")
}

func findClaude(path string) (string, error) {
	var candidates []string
	for _, dir := range filepath.SplitList(path) {
		candidates = append(candidates, filepath.Join(dir, "claude"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".local", "bin", "claude"), filepath.Join(home, ".claude", "local", "claude"))
	}
	candidates = append(candidates, "/opt/homebrew/bin/claude", "/usr/local/bin/claude")
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", ErrClaudeNotFound
}

// These are set when Tether itself was started from inside Claude Code (a VS Code terminal); passed on,
// they would make Tether's sessions look like VS Code ones.
var inheritedClaudeVariables = []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_SSE_PORT"}

// SDK entrypoints are hidden from Claude Code's history lists.
const claudeEntrypoint = "tether"

func childEnvironment(path string) []string {
	var environment []string
	for _, variable := range os.Environ() {
		name, _, _ := strings.Cut(variable, "=")
		if name == "PATH" || slices.Contains(inheritedClaudeVariables, name) {
			continue
		}
		environment = append(environment, variable)
	}
	return append(environment, "PATH="+path, "CLAUDE_CODE_ENTRYPOINT="+claudeEntrypoint)
}

