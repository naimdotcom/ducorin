package runner

import (
	"errors"
	"os"
	"slices"
	"strings"
)

var ErrClaudeNotFound = errors.New("Claude Code (the claude command) was not found on this computer")

// These are set when Tether itself was started from inside Claude Code (a VS Code terminal); passed on,
// they would make Tether's sessions look like VS Code ones.
var inheritedClaudeVariables = []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_SSE_PORT"}

// SDK entrypoints are hidden from Claude Code's history lists.
const claudeEntrypoint = "tether"

func childEnvironment(path string) []string {
	var environment []string
	for _, variable := range os.Environ() {
		name, _, _ := strings.Cut(variable, "=")
		if strings.EqualFold(name, "PATH") || slices.Contains(inheritedClaudeVariables, name) {
			continue
		}
		environment = append(environment, variable)
	}
	return append(environment, "PATH="+path, "CLAUDE_CODE_ENTRYPOINT="+claudeEntrypoint)
}
