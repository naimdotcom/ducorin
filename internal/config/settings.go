package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const DefaultPort = 7878

// Settings are the user-editable options in config.json inside Dir (see config.example.json).
type Settings struct {
	// Port is the TCP port Ducorin listens on for both localhost and Tailscale (default 7878).
	Port int `json:"port"`
	// PreviewPort is where the phone opens a dev server running on this computer, over Tailscale HTTPS
	// only (default: Port + 1).
	PreviewPort int `json:"previewPort"`
	// AllowedRoots are the folders Ducorin may start Claude in, with everything below them.
	AllowedRoots []string `json:"allowedRoots"`
	// HiddenFolders lists folder paths or folder names to exclude from the project list and usage analytics.
	// An entry containing a path separator (or starting with "~/") is cleaned and matches that folder path
	// and anything inside it; a plain name matches a project whose folder name (filepath.Base) equals it.
	HiddenFolders []string `json:"hiddenFolders"`
}

var defaultAllowedRoots = []string{"~/Developer"}

type rawSettings struct {
	Port          *int     `json:"port"`
	PreviewPort   *int     `json:"previewPort"`
	AllowedRoots  []string `json:"allowedRoots"`
	HiddenFolders []string `json:"hiddenFolders"`
}

// Load reads config.json from dir; a missing file or a missing field gives the default.
func Load(dir string) (Settings, error) {
	raw := rawSettings{}
	data, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Settings{}, err
	}
	if err == nil {
		if err := json.Unmarshal(data, &raw); err != nil {
			return Settings{}, err
		}
	}
	port := DefaultPort
	if raw.Port != nil {
		if *raw.Port < 1 || *raw.Port > 65535 {
			return Settings{}, fmt.Errorf("invalid port %d: must be between 1 and 65535", *raw.Port)
		}
		port = *raw.Port
	}
	previewPort := port + 1
	if raw.PreviewPort != nil {
		if *raw.PreviewPort < 1 || *raw.PreviewPort > 65535 || *raw.PreviewPort == port {
			return Settings{}, fmt.Errorf("invalid previewPort %d: must be between 1 and 65535 and differ from port", *raw.PreviewPort)
		}
		previewPort = *raw.PreviewPort
	}
	if raw.AllowedRoots == nil {
		raw.AllowedRoots = defaultAllowedRoots
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Settings{}, err
	}
	roots := make([]string, 0, len(raw.AllowedRoots))
	for _, root := range raw.AllowedRoots {
		if rest, ok := strings.CutPrefix(root, "~/"); ok {
			root = filepath.Join(home, rest)
		}
		if filepath.IsAbs(root) {
			roots = append(roots, filepath.Clean(root))
		}
	}
	hidden := make([]string, 0, len(raw.HiddenFolders))
	for _, entry := range raw.HiddenFolders {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if rest, ok := strings.CutPrefix(entry, "~/"); ok {
			entry = filepath.Join(home, rest)
		}
		if strings.ContainsAny(entry, `/\`) {
			if filepath.IsAbs(entry) {
				hidden = append(hidden, filepath.Clean(entry))
			}
			continue
		}
		hidden = append(hidden, entry)
	}
	return Settings{Port: port, PreviewPort: previewPort, AllowedRoots: roots, HiddenFolders: hidden}, nil
}
