package agent

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

type memoryRecords struct {
	records map[string]Record
}

func newMemoryRecords() *memoryRecords {
	return &memoryRecords{records: map[string]Record{}}
}

func (memory *memoryRecords) AgentRecords() ([]Record, error) {
	list := make([]Record, 0, len(memory.records))
	for _, record := range memory.records {
		list = append(list, record)
	}
	slices.SortFunc(list, func(a, b Record) int {
		if !a.AddedAt.Equal(b.AddedAt) {
			if a.AddedAt.Before(b.AddedAt) {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	return list, nil
}

func (memory *memoryRecords) SaveAgentRecord(record Record) error {
	memory.records[record.ID] = record
	return nil
}

func (memory *memoryRecords) DeleteAgentRecord(id string) error {
	delete(memory.records, id)
	return nil
}

const sampleACPManifest = `{
	"format": 1,
	"id": "opencode",
	"name": "OpenCode",
	"icon": "opencode",
	"protocol": "acp",
	"command": {
		"name": "opencode",
		"args": ["acp"],
		"versionArgs": ["--version"],
		"installHelp": "https://opencode.ai/docs"
	},
	"features": {
		"chat": {"streaming": true},
		"stop": true,
		"resume": true,
		"models": {"from": "agent"}
	}
}`

func TestBuiltinsOrderAndParse(t *testing.T) {
	builtins := Builtins()
	wantIDs := []string{"claude", "codex", "antigravity"}
	if len(builtins) != len(wantIDs) {
		t.Fatalf("len(Builtins()) = %d, want %d", len(builtins), len(wantIDs))
	}
	for i, want := range wantIDs {
		if builtins[i].ID != want {
			t.Errorf("Builtins()[%d].ID = %q, want %q", i, builtins[i].ID, want)
		}
	}
}

func TestCatalogNilRecords(t *testing.T) {
	catalog := NewCatalog(nil)
	entries, err := catalog.Entries()
	if err != nil {
		t.Fatalf("Entries() error: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("len(Entries()) = %d, want 3", len(entries))
	}
	for _, entry := range entries {
		if !entry.Builtin || !entry.Enabled || entry.Removed {
			t.Errorf("unexpected builtin entry state: %+v", entry)
		}
	}

	if _, err := catalog.Add([]byte(sampleACPManifest)); err == nil {
		t.Fatal("Add() with nil records succeeded, want error")
	}
	if err := catalog.SetEnabled("claude", false); err == nil {
		t.Fatal("SetEnabled() with nil records succeeded, want error")
	}
	if err := catalog.Remove("codex"); err == nil {
		t.Fatal("Remove() with nil records succeeded, want error")
	}
	if err := catalog.Restore("codex"); err == nil {
		t.Fatal("Restore() with nil records succeeded, want error")
	}
}

func TestCatalogCheckRefusals(t *testing.T) {
	catalog := NewCatalog(nil)

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "claude protocol",
			raw: `{
				"format": 1,
				"id": "custom-claude",
				"name": "Custom Claude",
				"protocol": "claude",
				"command": {"name": "claude"},
				"features": {"chat": {"streaming": true}}
			}`,
			want: "only the built-in Claude Code can use protocol claude",
		},
		{
			name: "command protocol",
			raw: `{
				"format": 1,
				"id": "aider",
				"name": "Aider",
				"protocol": "command",
				"command": {"name": "aider"},
				"features": {"chat": {"streaming": false}}
			}`,
			want: "protocol command is not supported yet",
		},
		{
			name: "builtin id",
			raw: `{
				"format": 1,
				"id": "codex",
				"name": "My Codex",
				"protocol": "acp",
				"command": {"name": "codex-acp"},
				"features": {"chat": {"streaming": true}}
			}`,
			want: `id "codex" belongs to a built-in agent`,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := catalog.Check([]byte(testCase.raw))
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("Check() err = %v, want substring %q", err, testCase.want)
			}
		})
	}
}

func TestCatalogAddEnableRemoveRestore(t *testing.T) {
	records := newMemoryRecords()
	catalog := NewCatalog(records)

	manifest, err := catalog.Add([]byte(sampleACPManifest))
	if err != nil {
		t.Fatalf("Add() error: %v", err)
	}
	if manifest.ID != "opencode" {
		t.Fatalf("ID = %q, want opencode", manifest.ID)
	}

	if _, err := catalog.Add([]byte(sampleACPManifest)); !errors.Is(err, ErrAddonExists) {
		t.Fatalf("duplicate Add() err = %v, want ErrAddonExists", err)
	}

	if err := catalog.SetEnabled("opencode", false); err != nil {
		t.Fatalf("SetEnabled(opencode, false) error: %v", err)
	}
	entry, err := catalog.Get("opencode")
	if err != nil || entry.Enabled || entry.Builtin {
		t.Fatalf("Get(opencode) = %+v, err=%v", entry, err)
	}

	if err := catalog.Remove("codex"); err != nil {
		t.Fatalf("Remove(codex) error: %v", err)
	}
	codexEntry, err := catalog.Get("codex")
	if err != nil || !codexEntry.Removed || codexEntry.Enabled {
		t.Fatalf("Get(codex) after Remove = %+v, err=%v", codexEntry, err)
	}

	if err := catalog.Restore("codex"); err != nil {
		t.Fatalf("Restore(codex) error: %v", err)
	}
	codexEntry, err = catalog.Get("codex")
	if err != nil || codexEntry.Removed || !codexEntry.Enabled {
		t.Fatalf("Get(codex) after Restore = %+v, err=%v", codexEntry, err)
	}

	if err := catalog.Restore("opencode"); !errors.Is(err, ErrAddonNotFound) {
		t.Fatalf("Restore(opencode) err = %v, want ErrAddonNotFound", err)
	}

	if err := catalog.Remove("opencode"); err != nil {
		t.Fatalf("Remove(opencode) error: %v", err)
	}
	if _, err := catalog.Get("opencode"); !errors.Is(err, ErrAddonNotFound) {
		t.Fatalf("Get(opencode) after Remove err = %v, want ErrAddonNotFound", err)
	}
}

func TestCatalogCorruptUploadedRecord(t *testing.T) {
	records := newMemoryRecords()
	records.records["broken"] = Record{
		ID:       "broken",
		Manifest: `{"format": 99}`,
		Enabled:  true,
		AddedAt:  time.Now(),
	}
	catalog := NewCatalog(records)

	entry, err := catalog.Get("broken")
	if err != nil {
		t.Fatalf("Get(broken) error: %v", err)
	}
	if entry.Problem == "" || entry.Enabled || entry.Manifest.ID != "broken" || entry.Manifest.Name != "broken" {
		t.Fatalf("unexpected broken entry: %+v", entry)
	}
}

func TestPromptIncludesRequiredGuidanceAndValidExample(t *testing.T) {
	prompt := Prompt()
	for _, want := range []string{
		"https://agentclientprotocol.com/get-started/registry",
		"tether addon check <file>",
		"Settings > Add-ons",
		`"acp"`,
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("Prompt() missing %q", want)
		}
	}

	start := strings.Index(prompt, "```json\n")
	if start == -1 {
		t.Fatal("Prompt() missing json example block")
	}
	rest := prompt[start+len("```json\n"):]
	end := strings.Index(rest, "\n```")
	if end == -1 {
		t.Fatal("Prompt() json example block not closed")
	}
	example := rest[:end]
	if _, err := NewCatalog(nil).Check([]byte(example)); err != nil {
		t.Fatalf("Prompt() example failed Check(): %v", err)
	}
}
