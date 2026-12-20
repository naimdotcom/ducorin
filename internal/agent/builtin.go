package agent

import _ "embed"

//go:embed builtin/claude.json
var claudeManifestJSON []byte

//go:embed builtin/codex.json
var codexManifestJSON []byte

//go:embed builtin/antigravity.json
var antigravityManifestJSON []byte

var (
	claudeManifest      = mustParseBuiltin("claude.json", claudeManifestJSON)
	codexManifest       = mustParseBuiltin("codex.json", codexManifestJSON)
	antigravityManifest = mustParseBuiltin("antigravity.json", antigravityManifestJSON)
)

func mustParseBuiltin(name string, data []byte) Manifest {
	manifest, err := Parse(data)
	if err != nil {
		panic("agent: invalid builtin " + name + ": " + err.Error())
	}
	return manifest
}

// Claude returns the embedded manifest for Claude Code.
func Claude() Manifest {
	return claudeManifest
}

// Builtins returns all built-in agent manifests in display order.
func Builtins() []Manifest {
	return []Manifest{
		claudeManifest,
		codexManifest,
		antigravityManifest,
	}
}
