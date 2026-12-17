//go:build windows

package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func hideConsoleWindow(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func loginShellPath() string {
	return os.Getenv("PATH")
}

func findClaude(path string) (string, error) {
	var candidates []string
	for _, dir := range filepath.SplitList(path) {
		for _, name := range []string{"claude.exe", "claude.cmd", "claude.bat"} {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", "claude.exe"),
			filepath.Join(home, ".claude", "local", "claude.exe"),
		)
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		candidates = append(candidates, filepath.Join(appData, "npm", "claude.cmd"))
	}
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		candidates = append(candidates, filepath.Join(localAppData, "Programs", "claude", "claude.exe"))
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
	}
	return "", ErrClaudeNotFound
}
