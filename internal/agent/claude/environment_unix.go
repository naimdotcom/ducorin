//go:build !windows

package claude

import (
	"os"
	"path/filepath"
)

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
