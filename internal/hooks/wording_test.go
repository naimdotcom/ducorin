package hooks

import (
	"encoding/json"
	"testing"
)

func TestAttentionHeadlineUsesPlainWords(t *testing.T) {
	cases := []struct {
		tool, input, headline, detail string
	}{
		{"Bash", `{"command":"npm test"}`, "Wants to run a command", "npm test"},
		{"Edit", `{"file_path":"/repo/internal/login.go"}`, "Wants to edit login.go", ""},
		{"Write", `{}`, "Wants to edit a file", ""},
		{"Read", `{"file_path":"/repo/README.md"}`, "Wants to read README.md", ""},
		{"WebFetch", `{"url":"https://example.com"}`, "Wants to open a web page", "https://example.com"},
		{"WebSearch", `{"query":"go 1.27 release"}`, "Wants to search the web", "go 1.27 release"},
		{"ExitPlanMode", `{"plan":"\n# Plan: fix login\n\nSteps..."}`, "Plan ready for your review", "Plan: fix login"},
		{"AskUserQuestion", `{"questions":[{"question":"Which database?"}]}`, "Has a question for you", "Which database?"},
		{"mcp__github__create_issue", `{"description":"Open an issue"}`, "Wants to use mcp__github__create_issue", "Open an issue"},
		{"Glob", `{}`, "Wants to use Glob", ""},
	}
	for _, each := range cases {
		headline, detail := attentionHeadline(each.tool, json.RawMessage(each.input))
		if headline != each.headline || detail != each.detail {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", each.tool, headline, detail, each.headline, each.detail)
		}
	}
}
