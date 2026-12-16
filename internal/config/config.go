package config

import (
	"os"
	"path/filepath"
)

// Dir is where Tether keeps its own files: ~/Library/Application Support/Tether on macOS, %APPDATA%\Tether on Windows.
// It lives outside the repo so secrets are never committed.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "Tether")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}
