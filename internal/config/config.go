package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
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

type authFile struct {
	Token string `json:"token"`
}

// LoadOrCreateToken returns the login token, creating a random one on first run.
func LoadOrCreateToken() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "auth.json")

	content, err := os.ReadFile(path)
	if err == nil {
		var saved authFile
		if err := json.Unmarshal(content, &saved); err != nil {
			return "", err
		}
		if saved.Token != "" {
			return saved.Token, nil
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	randomBytes := make([]byte, 32)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}
	token := hex.EncodeToString(randomBytes)
	content, err = json.MarshalIndent(authFile{Token: token}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		return "", err
	}
	return token, nil
}
