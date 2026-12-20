//go:build !windows

package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const pathMarker = "__TETHER_PATH__"

func hideConsoleWindow(*exec.Cmd) {}

// loginShellPath asks the user's login shell for PATH. A GUI app starts with a short PATH,
// which has neither claude nor the tools Claude runs (git, node, …).
func loginShellPath() string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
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
	commandName := claudeManifest.Command.Name
	var candidates []string
	for _, dir := range filepath.SplitList(path) {
		candidates = append(candidates, filepath.Join(dir, commandName))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", commandName),
			filepath.Join(home, ".claude", "local", commandName),
		)
	}
	candidates = append(candidates, filepath.Join("/opt/homebrew/bin", commandName), filepath.Join("/usr/local/bin", commandName))
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", ErrClaudeNotFound
}
