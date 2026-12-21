//go:build !windows

package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const pathMarker = "__DUCORIN_PATH__"

// HideConsoleWindow stops a child process from opening a console window on Windows.
func HideConsoleWindow(*exec.Cmd) {}

// LoginShellPath asks the user's shell for the PATH a terminal would have. A GUI app starts with a short PATH,
// which has neither the agents nor the tools they run (git, node, …).
func LoginShellPath() string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// The marker skips anything a profile script prints before it.
	// Interactive too, since installers such as npm's add to PATH in .zshrc or .bashrc.
	command := exec.CommandContext(ctx, shell, "-i", "-l", "-c", `printf '`+pathMarker+`%s' "$PATH"`)
	// Without its own session an interactive shell takes over the terminal Ducorin was started from.
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// A background job started by a profile script must not keep the answer waiting.
	command.WaitDelay = time.Second
	output, err := command.Output()
	if _, path, found := strings.Cut(string(output), pathMarker); (err == nil || errors.Is(err, exec.ErrWaitDelay)) && found && path != "" {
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

// KillWithChildren makes cancelling the command also end what it started, such as a wrapper's real program.
func KillWithChildren(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
}
