//go:build windows

package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// HideConsoleWindow stops a child process from opening a console window on Windows.
func HideConsoleWindow(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// LoginShellPath is the PATH programs are looked up in.
func LoginShellPath() string {
	return os.Getenv("PATH")
}

// FindProgram looks for a manifest's command the way the user's shell would.
func FindProgram(name, path string) (string, error) {
	var candidates []string
	if filepath.IsAbs(name) {
		candidates = []string{name}
	} else {
		for _, directory := range filepath.SplitList(path) {
			for _, extension := range []string{".exe", ".cmd", ".bat"} {
				candidates = append(candidates, filepath.Join(directory, name+extension))
			}
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
	}
	return "", NotInstalled(name + " was not found on this computer")
}

// KillWithChildren leaves the default on Windows, which ends the program itself.
func KillWithChildren(*exec.Cmd) {}
