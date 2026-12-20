package agent

import _ "embed"

//go:embed builtin/claude.json
var claudeManifestJSON []byte

var claudeManifest = func() Manifest {
	manifest, err := Parse(claudeManifestJSON)
	if err != nil {
		panic("agent: invalid builtin claude.json: " + err.Error())
	}
	return manifest
}()

// Claude returns the embedded manifest for Claude Code.
func Claude() Manifest {
	return claudeManifest
}
