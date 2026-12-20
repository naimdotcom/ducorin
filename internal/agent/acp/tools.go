package acp

import (
	"cmp"
	"encoding/json"
	"strings"
)

// describeTool names a tool call the way the chat already draws Claude Code's, when ACP says what kind it is.
func describeTool(call toolCall) (name string, input map[string]any) {
	raw := map[string]any{}
	json.Unmarshal(call.RawInput, &raw)
	path := ""
	if len(call.Locations) > 0 {
		path = call.Locations[0].Path
	}
	switch call.ToolKind {
	case "execute":
		command, _ := raw["command"].(string)
		return "Bash", map[string]any{"command": cmp.Or(command, call.Title)}
	case "read", "edit":
		if path != "" {
			name = "Read"
			if call.ToolKind == "edit" {
				name = "Edit"
			}
			return name, map[string]any{"file_path": path}
		}
	}
	if len(raw) == 0 && call.Title != "" {
		raw["description"] = call.Title
	}
	return cmp.Or(call.Title, call.ToolKind, "Tool"), raw
}

type hunk struct {
	OldStart int      `json:"oldStart"`
	OldLines int      `json:"oldLines"`
	NewStart int      `json:"newStart"`
	NewLines int      `json:"newLines"`
	Lines    []string `json:"lines"`
}

// toolOutput turns a finished call's content into the text and file changes the chat shows.
func toolOutput(content json.RawMessage, rawOutput json.RawMessage) (text string, hunks []hunk) {
	var parts []toolContent
	json.Unmarshal(content, &parts)
	var texts []string
	for _, part := range parts {
		switch part.Type {
		case "content":
			texts = append(texts, part.Content.Text)
		case "diff":
			hunks = append(hunks, diffHunk(part.OldText, part.NewText))
		}
	}
	text = strings.Join(texts, "\n")
	if text == "" && json.Unmarshal(rawOutput, &text) != nil {
		text = string(rawOutput)
	}
	return text, hunks
}

// diffHunk shows a change as the old lines that differ, then the new ones; unchanged ends are left out.
func diffHunk(oldText, newText string) hunk {
	before, after := splitLines(oldText), splitLines(newText)
	start := 0
	for start < len(before) && start < len(after) && before[start] == after[start] {
		start++
	}
	before, after = before[start:], after[start:]
	for len(before) > 0 && len(after) > 0 && before[len(before)-1] == after[len(after)-1] {
		before, after = before[:len(before)-1], after[:len(after)-1]
	}
	change := hunk{OldStart: start + 1, OldLines: len(before), NewStart: start + 1, NewLines: len(after), Lines: []string{}}
	for _, line := range before {
		change.Lines = append(change.Lines, "-"+line)
	}
	for _, line := range after {
		change.Lines = append(change.Lines, "+"+line)
	}
	return change
}

func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}
