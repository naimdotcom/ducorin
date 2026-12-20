//go:build windows

package claude

import (
	"os"
	"path/filepath"
)

func findClaude(path string) (string, error) {
	commandName := claudeManifest.Command.Name
	var candidates []string
	for _, dir := range filepath.SplitList(path) {
		for _, name := range []string{commandName + ".exe", commandName + ".cmd", commandName + ".bat"} {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", commandName+".exe"),
			filepath.Join(home, ".claude", "local", commandName+".exe"),
		)
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		candidates = append(candidates, filepath.Join(appData, "npm", commandName+".cmd"))
	}
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		candidates = append(candidates, filepath.Join(localAppData, "Programs", "claude", commandName+".exe"))
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
	}
	return "", ErrClaudeNotFound
}
