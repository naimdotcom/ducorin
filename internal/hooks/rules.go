package hooks

import (
	"encoding/json"
	"log"
	"path/filepath"
	"slices"
	"strings"

	"ducorin/internal/store"
)

// SettingAutoRules turns auto-rules on; they are off until the user turns them on.
const SettingAutoRules = "auto_rules_enabled"

// Shell operators let one allowed command start another, so a command containing any of them is
// never allowed by a rule: "npm test && curl … | sh" must not pass as "npm test".
var commandChainers = []string{";", "&", "|", "`", "$(", ">", "<", "\n", "\r"}

// Commands that a rule never allows, however it is written.
var neverAutoAllowed = []string{"sudo", "rm -rf", "rm -fr", "rm -r", "git push --force", "git push -f", "git reset --hard", "chmod", "chown", "eval", "curl", "wget"}

// ErrUnsafeRule explains why a rule cannot be saved.
type ErrUnsafeRule string

func (message ErrUnsafeRule) Error() string { return string(message) }

// CheckRule refuses rules that would allow too much; the same checks apply again when a rule is used.
func CheckRule(rule store.PermissionRule) error {
	if strings.TrimSpace(rule.Tool) == "" {
		return ErrUnsafeRule("choose a tool")
	}
	if !isYesOrNo(rule.Tool) {
		return ErrUnsafeRule("questions and plans always need you")
	}
	if commandTools[rule.Tool] {
		pattern := strings.TrimSpace(rule.Pattern)
		if pattern == "" {
			return ErrUnsafeRule("a rule for " + rule.Tool + " needs the command it allows, like npm test")
		}
		if unsafeCommand(pattern) {
			return ErrUnsafeRule("that command can never be allowed by a rule")
		}
	}
	return nil
}

// commandTools take a "command" input that a shell runs.
var commandTools = map[string]bool{"Bash": true}

func unsafeCommand(command string) bool {
	for _, chainer := range commandChainers {
		if strings.Contains(command, chainer) {
			return true
		}
	}
	// Spaces around both sides match whole words only: "curl" bans curl, not "curly".
	normalized := " " + strings.Join(strings.Fields(command), " ") + " "
	for _, banned := range neverAutoAllowed {
		if strings.Contains(normalized, " "+banned+" ") {
			return true
		}
	}
	return false
}

// ruleAllows is whether one rule allows this request. File tools may only touch files inside the
// chat's own folder.
func ruleAllows(rule store.PermissionRule, project, folder, toolName string, toolInput json.RawMessage) bool {
	if rule.Tool != toolName || !isYesOrNo(toolName) || (rule.Project != "" && rule.Project != project) {
		return false
	}
	var fields map[string]any
	json.Unmarshal(toolInput, &fields)
	if commandTools[toolName] {
		command, _ := fields["command"].(string)
		command = strings.TrimSpace(command)
		pattern := strings.TrimSpace(rule.Pattern)
		if pattern == "" || command == "" || unsafeCommand(command) || unsafeCommand(pattern) {
			return false
		}
		return command == pattern || strings.HasPrefix(command, pattern+" ")
	}
	for _, name := range []string{"file_path", "notebook_path", "path"} {
		if value, ok := fields[name].(string); ok && value != "" && !insideFolder(folder, value) {
			return false
		}
	}
	return true
}

func insideFolder(folder, path string) bool {
	if folder == "" || !filepath.IsAbs(path) {
		return false
	}
	relative, err := filepath.Rel(folder, filepath.Clean(path))
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// autoAllowed is whether an enabled rule allows the request; a store error means no.
func (hub *Hub) autoAllowed(current session, folder string, input Input) bool {
	hub.mutex.Lock()
	database := hub.store
	hub.mutex.Unlock()
	if database == nil {
		return false
	}
	enabled, _, err := database.Setting(SettingAutoRules)
	if err != nil || enabled != "true" {
		return false
	}
	rules, err := database.PermissionRules()
	if err != nil {
		log.Printf("read auto-rules: %v", err)
		return false
	}
	return slices.ContainsFunc(rules, func(rule store.PermissionRule) bool {
		return ruleAllows(rule, current.project, folder, input.ToolName, input.ToolInput)
	})
}
