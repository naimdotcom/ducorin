package claude

import (
	"os"
	"slices"
	"strings"

	"ducorin/internal/agent"
)

var ErrClaudeNotFound = agent.NotInstalled("Claude Code (the claude command) was not found on this computer")

func childEnvironment(path string) []string {
	envConfig := claudeManifest.Environment
	var environment []string
	for _, variable := range os.Environ() {
		name, _, _ := strings.Cut(variable, "=")
		if strings.EqualFold(name, "PATH") || slices.Contains(envConfig.Remove, name) {
			continue
		}
		if _, isSet := envConfig.Set[name]; isSet {
			continue
		}
		environment = append(environment, variable)
	}
	environment = append(environment, "PATH="+path)
	names := make([]string, 0, len(envConfig.Set))
	for name := range envConfig.Set {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		environment = append(environment, name+"="+envConfig.Set[name])
	}
	return environment
}
