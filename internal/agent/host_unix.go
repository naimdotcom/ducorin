//go:build !windows

package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const pathMarker = "__TETHER_PATH__"

// HideConsoleWindow stops a child process from opening a console window on Windows.
func HideConsoleWindow(*exec.Cmd) {}

// LoginShellPath asks the user's login shell for PATH. A GUI app starts with a short PATH,
// which has neither the agents nor the tools they run (git, node, …).
func LoginShellPath() string {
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

// FindProgram looks for a manifest's command the way the user's shell would.
func FindProgram(name, path string) (string, error) {
	candidates := []string{name}
	if !filepath.IsAbs(name) {
		candidates = nil
		directories := filepath.SplitList(path)
		if home, err := os.UserHomeDir(); err == nil {
			directories = append(directories, filepath.Join(home, ".local", "bin"))
		}
		for _, directory := range append(directories, "/opt/homebrew/bin", "/usr/local/bin") {
			candidates = append(candidates, filepath.Join(directory, name))
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", NotInstalled(name + " was not found on this computer")
}
