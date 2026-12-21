package agent

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestClaude(t *testing.T) {
	manifest := Claude()
	if manifest.ID != "claude" {
		t.Fatalf("expected id claude, got %q", manifest.ID)
	}
	if manifest.Protocol != "claude" {
		t.Fatalf("expected protocol claude, got %q", manifest.Protocol)
	}
	if len(manifest.UnavailableFeatures()) != 0 {
		t.Fatalf("expected no unavailable features, got %v", manifest.UnavailableFeatures())
	}
}

func TestParseValidManifests(t *testing.T) {
	tests := []struct {
		name            string
		raw             string
		wantProtocol    string
		wantUnavailable []string
	}{
		{
			name: "valid acp manifest",
			raw: `{
				"format": 1,
				"id": "codex-acp",
				"name": "Codex ACP",
				"icon": "codex",
				"protocol": "acp",
				"command": {
					"name": "codex",
					"args": ["--acp"],
					"versionArgs": ["--version"],
					"needs": ["node", "/usr/bin/env"]
				},
				"environment": {
					"set": {"CODEX_MODE": "acp"},
					"remove": ["CODEX_OLD"]
				},
				"features": {
					"chat": {"streaming": true},
					"stop": true,
					"models": {"from": "agent"},
					"modes": {
						"from": "file",
						"choices": [{"id": "default", "label": "Default"}]
					}
				}
			}`,
			wantProtocol: "acp",
		},
		{
			name: "valid command manifest",
			raw: `{
				"format": 1,
				"id": "aider-cmd",
				"name": "Aider Command",
				"protocol": "command",
				"command": {
					"name": "/usr/local/bin/aider",
					"args": ["--message", "{prompt}", "--model", "{model}", "--session", "{session}", "--mode", "{mode}", "--effort", "{effort}", "--dir", "{folder}"]
				},
				"features": {
					"chat": {"streaming": false},
					"effort": {
						"from": "file",
						"choices": [{"id": "high", "label": "High"}]
					},
					"models": {
						"from": "file",
						"choices": [{"id": "anthropic/claude-sonnet:latest", "label": "Sonnet"}]
					},
					"modes": {
						"from": "file",
						"choices": [{"id": "ask", "label": "Ask"}]
					}
				}
			}`,
			wantProtocol: "command",
		},
		{
			name: "unknown feature voiceMode accepted and listed",
			raw: `{
				"format": 1,
				"id": "voice-agent",
				"name": "Voice Agent",
				"protocol": "acp",
				"command": {"name": "voice-agent"},
				"features": {
					"chat": {"streaming": true},
					"voiceMode": {"enabled": true}
				}
			}`,
			wantProtocol:    "acp",
			wantUnavailable: []string{"voiceMode"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			manifest, err := Parse([]byte(testCase.raw))
			if err != nil {
				t.Fatalf("Parse() unexpected error: %v", err)
			}
			if manifest.Protocol != testCase.wantProtocol {
				t.Fatalf("Protocol = %q, want %q", manifest.Protocol, testCase.wantProtocol)
			}
			gotUnavailable := manifest.UnavailableFeatures()
			if !slices.Equal(gotUnavailable, testCase.wantUnavailable) {
				t.Fatalf("UnavailableFeatures() = %v, want %v", gotUnavailable, testCase.wantUnavailable)
			}
		})
	}
}

func TestParseRefusals(t *testing.T) {
	baseManifest := func(mutate func(doc map[string]any)) []byte {
		doc := map[string]any{
			"format":   1,
			"id":       "sample-agent",
			"name":     "Sample Agent",
			"protocol": "acp",
			"command": map[string]any{
				"name": "sample",
			},
			"features": map[string]any{},
		}
		mutate(doc)
		encoded, err := json.Marshal(doc)
		if err != nil {
			t.Fatalf("marshal test fixture: %v", err)
		}
		return encoded
	}

	tests := []struct {
		name      string
		data      []byte
		wantField string
	}{
		{
			name:      "exceeds 64 KiB",
			data:      bytes.Repeat([]byte("a"), 64*1024+1),
			wantField: "manifest",
		},
		{
			name:      "invalid JSON",
			data:      []byte(`{"format": 1,`),
			wantField: "manifest",
		},
		{
			name:      "data after JSON object",
			data:      append(baseManifest(func(map[string]any) {}), []byte(` {"extra": true}`)...),
			wantField: "manifest",
		},
		{
			name: "unknown top-level field",
			data: baseManifest(func(doc map[string]any) {
				doc["unexpected"] = true
			}),
			wantField: "manifest",
		},
		{
			name: "unknown field inside command",
			data: baseManifest(func(doc map[string]any) {
				doc["command"] = map[string]any{"name": "sample", "shell": true}
			}),
			wantField: "manifest",
		},
		{
			name: "unknown field inside environment",
			data: baseManifest(func(doc map[string]any) {
				doc["environment"] = map[string]any{"clear": true}
			}),
			wantField: "manifest",
		},
		{
			name: "unknown field inside known feature",
			data: baseManifest(func(doc map[string]any) {
				doc["features"] = map[string]any{
					"chat": map[string]any{"streaming": true, "markdown": true},
				}
			}),
			wantField: "features.chat",
		},
		{
			name: "format not 1",
			data: baseManifest(func(doc map[string]any) {
				doc["format"] = 2
			}),
			wantField: "format",
		},
		{
			name: "invalid id",
			data: baseManifest(func(doc map[string]any) {
				doc["id"] = "Bad_ID"
			}),
			wantField: "id",
		},
		{
			name: "empty name",
			data: baseManifest(func(doc map[string]any) {
				doc["name"] = ""
			}),
			wantField: "name",
		},
		{
			name: "name longer than 60",
			data: baseManifest(func(doc map[string]any) {
				doc["name"] = strings.Repeat("a", 61)
			}),
			wantField: "name",
		},
		{
			name: "invalid icon",
			data: baseManifest(func(doc map[string]any) {
				doc["icon"] = "INVALID"
			}),
			wantField: "icon",
		},
		{
			name: "invalid protocol",
			data: baseManifest(func(doc map[string]any) {
				doc["protocol"] = "stdio"
			}),
			wantField: "protocol",
		},
		{
			name: "empty command.name",
			data: baseManifest(func(doc map[string]any) {
				doc["command"] = map[string]any{"name": ""}
			}),
			wantField: "command.name",
		},
		{
			name: "relative path in command.name",
			data: baseManifest(func(doc map[string]any) {
				doc["command"] = map[string]any{"name": "./bin/sample"}
			}),
			wantField: "command.name",
		},
		{
			name: "invalid entry in command.needs",
			data: baseManifest(func(doc map[string]any) {
				doc["command"] = map[string]any{"name": "sample", "needs": []string{"../git"}}
			}),
			wantField: "command.needs",
		},
		{
			name: "disallowed character in command.args",
			data: baseManifest(func(doc map[string]any) {
				doc["command"] = map[string]any{"name": "sample", "args": []string{"--ok;rm"}}
			}),
			wantField: "command.args",
		},
		{
			name: "disallowed subshell in command.versionArgs",
			data: baseManifest(func(doc map[string]any) {
				doc["command"] = map[string]any{"name": "sample", "versionArgs": []string{"$(id)"}}
			}),
			wantField: "command.versionArgs",
		},
		{
			name: "unknown placeholder in command.args",
			data: baseManifest(func(doc map[string]any) {
				doc["command"] = map[string]any{"name": "sample", "args": []string{"--user={user}"}}
			}),
			wantField: "command.args",
		},
		{
			name: "invalid env var name in environment.set",
			data: baseManifest(func(doc map[string]any) {
				doc["environment"] = map[string]any{"set": map[string]any{"1BAD": "x"}}
			}),
			wantField: "environment.set",
		},
		{
			name: "invalid env var name in environment.remove",
			data: baseManifest(func(doc map[string]any) {
				doc["environment"] = map[string]any{"remove": []string{"BAD-VAR"}}
			}),
			wantField: "environment.remove",
		},
		{
			name: "protected PATH in environment.set",
			data: baseManifest(func(doc map[string]any) {
				doc["environment"] = map[string]any{"set": map[string]any{"path": "/tmp"}}
			}),
			wantField: "environment.set",
		},
		{
			name: "protected HOME in environment.set",
			data: baseManifest(func(doc map[string]any) {
				doc["environment"] = map[string]any{"set": map[string]any{"HOME": "/tmp"}}
			}),
			wantField: "environment.set",
		},
		{
			name: "protected NODE_OPTIONS in environment.set",
			data: baseManifest(func(doc map[string]any) {
				doc["environment"] = map[string]any{"set": map[string]any{"node_options": "--inspect"}}
			}),
			wantField: "environment.set",
		},
		{
			name: "protected DYLD_ in environment.set",
			data: baseManifest(func(doc map[string]any) {
				doc["environment"] = map[string]any{"set": map[string]any{"DYLD_INSERT_LIBRARIES": "/tmp/x.dylib"}}
			}),
			wantField: "environment.set",
		},
		{
			name: "protected LD_ in environment.set",
			data: baseManifest(func(doc map[string]any) {
				doc["environment"] = map[string]any{"set": map[string]any{"LD_PRELOAD": "/tmp/x.so"}}
			}),
			wantField: "environment.set",
		},
		{
			name: "protected _PROXY in environment.set",
			data: baseManifest(func(doc map[string]any) {
				doc["environment"] = map[string]any{"set": map[string]any{"http_proxy": "http://127.0.0.1:8080"}}
			}),
			wantField: "environment.set",
		},
		{
			name: "from not agent or file",
			data: baseManifest(func(doc map[string]any) {
				doc["features"] = map[string]any{
					"models": map[string]any{"from": "env"},
				}
			}),
			wantField: "features.models.from",
		},
		{
			name: "from file with no choices",
			data: baseManifest(func(doc map[string]any) {
				doc["features"] = map[string]any{
					"modes": map[string]any{"from": "file"},
				}
			}),
			wantField: "features.modes.choices",
		},
		{
			name: "invalid choice id",
			data: baseManifest(func(doc map[string]any) {
				doc["features"] = map[string]any{
					"modes": map[string]any{
						"from":    "file",
						"choices": []map[string]any{{"id": "--bad", "label": "Bad"}},
					},
				}
			}),
			wantField: "features.modes.choices",
		},
		{
			name: "choice id also in neverOffer",
			data: baseManifest(func(doc map[string]any) {
				doc["features"] = map[string]any{
					"modes": map[string]any{
						"from":       "file",
						"choices":    []map[string]any{{"id": "auto", "label": "Auto"}},
						"neverOffer": []string{"auto"},
					},
				}
			}),
			wantField: "features.modes.choices",
		},
		{
			name: "protocol claude forbids bypassPermissions mode",
			data: baseManifest(func(doc map[string]any) {
				doc["protocol"] = "claude"
				doc["features"] = map[string]any{
					"modes": map[string]any{
						"from":    "file",
						"choices": []map[string]any{{"id": "bypassPermissions", "label": "Bypass"}},
					},
				}
			}),
			wantField: "features.modes.choices",
		},
		{
			name: "protocol claude forbids dontAsk mode",
			data: baseManifest(func(doc map[string]any) {
				doc["protocol"] = "claude"
				doc["features"] = map[string]any{
					"modes": map[string]any{
						"from":    "file",
						"choices": []map[string]any{{"id": "dontAsk", "label": "Don't ask"}},
					},
				}
			}),
			wantField: "features.modes.choices",
		},
		{
			name: "protocol command forbids from agent",
			data: baseManifest(func(doc map[string]any) {
				doc["protocol"] = "command"
				doc["features"] = map[string]any{
					"models": map[string]any{"from": "agent"},
				}
			}),
			wantField: "features.models.from",
		},
		{
			name: "non-claude protocol forbids usage enabled",
			data: baseManifest(func(doc map[string]any) {
				doc["protocol"] = "acp"
				doc["features"] = map[string]any{
					"usage": map[string]any{"cost": true},
				}
			}),
			wantField: "features.usage",
		},
		{
			name: "non-claude protocol forbids outsideSessions",
			data: baseManifest(func(doc map[string]any) {
				doc["protocol"] = "acp"
				doc["features"] = map[string]any{
					"outsideSessions": true,
				}
			}),
			wantField: "features.outsideSessions",
		},
		{
			name: "non-claude protocol forbids commitMessages",
			data: baseManifest(func(doc map[string]any) {
				doc["protocol"] = "command"
				doc["features"] = map[string]any{
					"commitMessages": true,
				}
			}),
			wantField: "features.commitMessages",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := Parse(testCase.data)
			if err == nil {
				t.Fatalf("Parse() succeeded, expected error naming %q", testCase.wantField)
			}
			if !strings.Contains(err.Error(), testCase.wantField) {
				t.Fatalf("Parse() error = %q, expected it to mention %q", err.Error(), testCase.wantField)
			}
		})
	}
}

func TestParseRefusesPromisesDucorinCannotKeep(t *testing.T) {
	const base = `{"format":1,"id":"x","name":"X","protocol":"command",`
	tests := map[string]string{
		"command.installHelp": base + `"command":{"name":"x","installHelp":"javascript:alert(1)"},"features":{}}`,
		"permissions":         base + `"command":{"name":"x"},"features":{"permissions":{"alwaysAllow":false}}}`,
		"plan approval":       base + `"command":{"name":"x"},"features":{"plans":true}}`,
	}
	for wantInError, raw := range tests {
		if _, err := Parse([]byte(raw)); err == nil || !strings.Contains(err.Error(), wantInError) {
			t.Errorf("expected an error mentioning %q, got %v", wantInError, err)
		}
	}
}

func TestParseRefusesWhatACommandAgentCannotDo(t *testing.T) {
	tests := []struct{ name, protocol, args, features, want string }{
		{"placeholder without choices", "command", `"{model}"`, `{}`, "needs features.models"},
		{"resume without session", "command", `"run"`, `{"resume": true}`, "needs {session}"},
		{"pictures", "command", `"run"`, `{"images": {}}`, "cannot send pictures"},
		{"mode that skips approvals", "command", `"{mode}"`, `{"modes": {"from": "file", "choices": [{"id": "yolo", "label": "Fast"}]}}`, "skips approvals"},
		{"placeholder on acp", "acp", `"{prompt}"`, `{}`, "only work with protocol"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			raw := `{"format": 1, "id": "tool", "name": "Tool", "protocol": "` + testCase.protocol +
				`", "command": {"name": "tool", "args": [` + testCase.args + `]}, "features": ` + testCase.features + `}`
			if _, err := Parse([]byte(raw)); err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("Parse() error = %v, want %q", err, testCase.want)
			}
		})
	}
}
