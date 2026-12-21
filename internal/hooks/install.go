package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
)

// hookEvents are the Claude Code events Ducorin listens to, with how long Claude Code waits for an answer.
// PermissionRequest waits up to a day because the answer may come from a phone in someone's pocket;
// the rest answer at once.
var hookEvents = []struct {
	name           string
	timeoutSeconds int
}{
	{"PermissionRequest", 24 * 60 * 60},
	{"Notification", 10},
	{"Stop", 10},
	{"UserPromptSubmit", 10},
	{"PostToolUse", 10},
	{"PostToolUseFailure", 10},
	{"Interrupt", 10},
	{"SessionEnd", 5},
}

// ClaudeSettingsPath is the user-level settings file every Claude Code session reads.
func ClaudeSettingsPath() (string, error) {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return filepath.Join(dir, "settings.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "settings.json"), nil
}

// Installed reports whether settings already send every Ducorin event to hookURL.
func Installed(settingsPath, hookURL string) (bool, error) {
	root, err := readSettings(settingsPath)
	if err != nil {
		return false, err
	}
	hooksObject, err := hooksOf(root)
	if err != nil {
		return false, err
	}
	for _, event := range hookEvents {
		groups, _ := hooksObject.get(event.name)
		found := false
		for _, group := range decodeGroups(groups) {
			if groupHasURL(group, hookURL) {
				found = true
			}
		}
		if !found {
			return false, nil
		}
	}
	return true, nil
}

// Install adds Ducorin's hooks to Claude Code's settings, replacing older Ducorin entries and keeping
// everything else as it was. The first change saves a backup next to the file.
func Install(settingsPath, hookURL string) error {
	return updateHooks(settingsPath, hookURL, true)
}

// Uninstall removes only Ducorin's entries.
func Uninstall(settingsPath, hookURL string) error {
	return updateHooks(settingsPath, hookURL, false)
}

type hookHandler struct {
	Type    string `json:"type"`
	URL     string `json:"url"`
	Timeout int    `json:"timeout,omitempty"`
}

type hookGroup struct {
	Matcher string        `json:"matcher,omitempty"`
	Hooks   []hookHandler `json:"hooks"`
}

func updateHooks(settingsPath, hookURL string, install bool) error {
	root, err := readSettings(settingsPath)
	if err != nil {
		return err
	}
	hooksObject, err := hooksOf(root)
	if err != nil {
		return err
	}

	for _, event := range hooksObject.keys() {
		raw, _ := hooksObject.get(event)
		var kept []json.RawMessage
		for _, group := range decodeGroups(raw) {
			if !groupHasDucorinURL(group, hookURL) {
				kept = append(kept, group)
			}
		}
		if len(kept) == 0 {
			hooksObject.remove(event)
			continue
		}
		encoded := encodeJSON(kept)
		hooksObject.set(event, encoded)
	}

	if install {
		for _, event := range hookEvents {
			raw, _ := hooksObject.get(event.name)
			groups := decodeGroups(raw)
			ours := encodeJSON(hookGroup{Hooks: []hookHandler{{Type: "http", URL: hookURL, Timeout: event.timeoutSeconds}}})
			groups = append(groups, ours)
			encoded := encodeJSON(groups)
			hooksObject.set(event.name, encoded)
		}
	}

	if len(hooksObject) == 0 {
		root.remove("hooks")
	} else {
		root.set("hooks", hooksObject.encode())
	}
	return writeSettings(settingsPath, root)
}

func readSettings(path string) (orderedObject, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return orderedObject{}, nil
	}
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return orderedObject{}, nil
	}
	root, err := parseObject(data)
	if err != nil {
		return nil, fmt.Errorf("%s is not valid JSON, so Ducorin left it alone: %w", path, err)
	}
	return root, nil
}

func hooksOf(root orderedObject) (orderedObject, error) {
	raw, ok := root.get("hooks")
	if !ok || string(bytes.TrimSpace(raw)) == "null" {
		return orderedObject{}, nil
	}
	hooksObject, err := parseObject(raw)
	if err != nil {
		return nil, fmt.Errorf(`"hooks" in Claude Code settings is not an object: %w`, err)
	}
	return hooksObject, nil
}

// decodeGroups keeps each group as raw JSON, so fields Ducorin doesn't know survive untouched.
func decodeGroups(raw json.RawMessage) []json.RawMessage {
	var groups []json.RawMessage
	if len(raw) > 0 {
		json.Unmarshal(raw, &groups)
	}
	return groups
}

func groupHasURL(raw json.RawMessage, hookURL string) bool {
	var group hookGroup
	if json.Unmarshal(raw, &group) != nil {
		return false
	}
	for _, handler := range group.Hooks {
		if handler.Type == "http" && handler.URL == hookURL {
			return true
		}
	}
	return false
}

func groupHasDucorinURL(raw json.RawMessage, hookURL string) bool {
	var group hookGroup
	if json.Unmarshal(raw, &group) != nil {
		return false
	}
	for _, handler := range group.Hooks {
		if handler.Type == "http" && (handler.URL == hookURL || isDucorinHookURL(handler.URL)) {
			return true
		}
	}
	return false
}

func isDucorinHookURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := parsed.Hostname()
	return parsed.Scheme == "http" && (host == "127.0.0.1" || host == "localhost") && parsed.Path == "/api/hook"
}

func writeSettings(path string, root orderedObject) error {
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, root.encode(), "", "  "); err != nil {
		return err
	}
	pretty.WriteByte('\n')

	mode := fs.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
		backup := path + ".ducorin-backup"
		if _, err := os.Stat(backup); errors.Is(err, fs.ErrNotExist) {
			original, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if err := os.WriteFile(backup, original, mode); err != nil {
				return err
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Write a temporary file and rename it over the original, so Claude Code never reads a half-written file.
	temporary, err := os.CreateTemp(filepath.Dir(path), ".settings-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	if _, err := temporary.Write(pretty.Bytes()); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Chmod(temporary.Name(), mode); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}

// orderedObject is a JSON object that keeps its key order, so rewriting someone's settings file
// changes only what Ducorin meant to change.
type orderedObject []objectField

type objectField struct {
	key   string
	value json.RawMessage
}

func parseObject(data []byte) (orderedObject, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, errors.New("expected an object")
	}
	object := orderedObject{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, _ := token.(string)
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, value); err != nil {
			return nil, err
		}
		object = append(object, objectField{key: key, value: compact.Bytes()})
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	return object, nil
}

func (object orderedObject) get(key string) (json.RawMessage, bool) {
	for _, field := range object {
		if field.key == key {
			return field.value, true
		}
	}
	return nil, false
}

func (object *orderedObject) set(key string, value json.RawMessage) {
	for index := range *object {
		if (*object)[index].key == key {
			(*object)[index].value = value
			return
		}
	}
	*object = append(*object, objectField{key: key, value: value})
}

func (object *orderedObject) remove(key string) {
	for index, field := range *object {
		if field.key == key {
			*object = append((*object)[:index], (*object)[index+1:]...)
			return
		}
	}
}

func (object orderedObject) keys() []string {
	keys := make([]string, len(object))
	for index, field := range object {
		keys[index] = field.key
	}
	return keys
}

func (object orderedObject) encode() json.RawMessage {
	var buffer bytes.Buffer
	buffer.WriteByte('{')
	for index, field := range object {
		if index > 0 {
			buffer.WriteByte(',')
		}
		key := encodeJSON(field.key)
		buffer.Write(key)
		buffer.WriteByte(':')
		buffer.Write(field.value)
	}
	buffer.WriteByte('}')
	return buffer.Bytes()
}

// encodeJSON leaves &, < and > as they are: json.Marshal would rewrite them as \u0026 and so on in other
// people's hook commands.
func encodeJSON(value any) json.RawMessage {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.Encode(value)
	return bytes.TrimRight(buffer.Bytes(), "\n")
}
