// Package theme reads the color themes a user adds as JSON files, one theme per file, in Ducorin's
// themes folder.
package theme

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Format is the only theme file format this version reads.
const Format = 1

// Theme is one theme file. Colors name the UI's CSS color variables without the leading "--";
// any color left out comes from the Ember theme of the same base.
type Theme struct {
	Format int               `json:"format"`
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Base   string            `json:"base"`
	Colors map[string]string `json:"colors"`
}

// Entry is one file in the folder: its theme, or the reason it could not be used.
type Entry struct {
	File    string `json:"file"`
	Theme   *Theme `json:"theme,omitempty"`
	Problem string `json:"problem,omitempty"`
}

var (
	idPattern        = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}$`)
	colorNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)
	// Plain color values only (hex, rgb(), hsl(), oklch(), named colors): no url(), quotes or semicolons.
	colorValuePattern = regexp.MustCompile(`^(#[0-9a-fA-F]{3,8}|[a-z]+|[a-z]+\([0-9a-zA-Z.,%/ +-]*\))$`)
)

// Parse reads and checks one theme file's bytes.
func Parse(data []byte) (Theme, error) {
	var theme Theme
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&theme); err != nil {
		return Theme{}, fmt.Errorf("not valid theme JSON: %w", err)
	}
	if theme.Format != Format {
		return Theme{}, fmt.Errorf(`"format" must be %d`, Format)
	}
	if !idPattern.MatchString(theme.ID) {
		return Theme{}, errors.New(`"id" must be lowercase letters, digits and dashes, like "my-theme"`)
	}
	theme.Name = strings.TrimSpace(theme.Name)
	if theme.Name == "" {
		return Theme{}, errors.New(`"name" is missing`)
	}
	if theme.Base != "dark" && theme.Base != "light" {
		return Theme{}, errors.New(`"base" must be "dark" or "light"`)
	}
	if len(theme.Colors) == 0 {
		return Theme{}, errors.New(`"colors" is empty`)
	}
	for name, value := range theme.Colors {
		if !colorNamePattern.MatchString(name) {
			return Theme{}, fmt.Errorf("color name %q must be lowercase letters, digits and dashes, like \"background\"", name)
		}
		if !colorValuePattern.MatchString(strings.TrimSpace(value)) {
			return Theme{}, fmt.Errorf("color %q has value %q, which is not a color like \"#1e1b18\" or \"rgb(30 27 24)\"", name, value)
		}
		theme.Colors[name] = strings.TrimSpace(value)
	}
	return theme, nil
}

// Load reads every *.json file in folder, sorted by file name. A missing folder means no themes.
// Two files with the same id: the first one wins and the other reports the clash.
func Load(folder string) ([]Entry, error) {
	paths, err := filepath.Glob(filepath.Join(folder, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	entries := []Entry{}
	seen := map[string]string{}
	for _, path := range paths {
		entry := Entry{File: filepath.Base(path)}
		data, err := os.ReadFile(path)
		if err != nil {
			entry.Problem = err.Error()
			entries = append(entries, entry)
			continue
		}
		theme, err := Parse(data)
		switch {
		case err != nil:
			entry.Problem = err.Error()
		case seen[theme.ID] != "":
			entry.Problem = fmt.Sprintf("id %q is already used by %s", theme.ID, seen[theme.ID])
		default:
			seen[theme.ID] = entry.File
			entry.Theme = &theme
		}
		entries = append(entries, entry)
	}
	return entries, nil
}
