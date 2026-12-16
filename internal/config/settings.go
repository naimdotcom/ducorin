package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Settings are the user-editable options in config.json inside Dir (see config.example.json).
type Settings struct {
	// AllowedRoots are the folders Tether may start Claude in, with everything below them.
	AllowedRoots []string `json:"allowedRoots"`
}

var defaultAllowedRoots = []string{"~/Developer"}

// Load reads config.json from dir; a missing file or a missing field gives the default.
func Load(dir string) (Settings, error) {
	settings := Settings{}
	data, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Settings{}, err
	}
	if err == nil {
		if err := json.Unmarshal(data, &settings); err != nil {
			return Settings{}, err
		}
	}
	if settings.AllowedRoots == nil {
		settings.AllowedRoots = defaultAllowedRoots
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Settings{}, err
	}
	roots := make([]string, 0, len(settings.AllowedRoots))
	for _, root := range settings.AllowedRoots {
		if rest, ok := strings.CutPrefix(root, "~/"); ok {
			root = filepath.Join(home, rest)
		}
		if filepath.IsAbs(root) {
			roots = append(roots, filepath.Clean(root))
		}
	}
	settings.AllowedRoots = roots
	return settings, nil
}
