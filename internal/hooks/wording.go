package hooks

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

// SetAgentNames tells the hub how to show an agent's ID to people, such as "codex" as "Codex".
func (hub *Hub) SetAgentNames(agentNames func(agentID string) string) {
	hub.mutex.Lock()
	hub.agentNames = agentNames
	hub.mutex.Unlock()
}

// notificationTitle names the chat a notification is about: "my-site · Fix login test", plus the agent
// when it is not Claude Code, so several chats in one project can be told apart.
func (hub *Hub) notificationTitle(current session) string {
	parts := []string{current.name}
	if title := strings.TrimSpace(hub.library.SessionTitle(current.project, current.id)); title != "" {
		parts = append(parts, truncateRunes(title, 60))
	}
	if agentID := hub.agentOf(current); agentID != "claude" {
		hub.mutex.Lock()
		agentNames := hub.agentNames
		hub.mutex.Unlock()
		name := agentID
		if agentNames != nil {
			if known := agentNames(agentID); known != "" {
				name = known
			}
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, " · ")
}

// attentionHeadline says in plain words what an agent asks to do, and the detail that shows exactly what.
func attentionHeadline(toolName string, toolInput json.RawMessage) (headline, detail string) {
	var fields map[string]any
	json.Unmarshal(toolInput, &fields)
	text := func(name string) string {
		value, _ := fields[name].(string)
		return strings.TrimSpace(value)
	}
	fileName := func() string {
		for _, name := range []string{"file_path", "notebook_path"} {
			if path := text(name); path != "" {
				return filepath.Base(path)
			}
		}
		return ""
	}
	switch toolName {
	case "Bash":
		return "Wants to run a command", text("command")
	case "Edit", "Write", "MultiEdit", "NotebookEdit":
		if name := fileName(); name != "" {
			return "Wants to edit " + name, ""
		}
		return "Wants to edit a file", ""
	case "Read":
		if name := fileName(); name != "" {
			return "Wants to read " + name, ""
		}
		return "Wants to read a file", ""
	case "WebFetch":
		return "Wants to open a web page", text("url")
	case "WebSearch":
		return "Wants to search the web", text("query")
	case "ExitPlanMode":
		return "Plan ready for your review", firstPlanLine(text("plan"))
	case "AskUserQuestion":
		return "Has a question for you", describeTool(toolName, toolInput)
	}
	detail = describeTool(toolName, toolInput)
	if detail == toolName {
		detail = ""
	}
	return "Wants to use " + toolName, detail
}

func firstPlanLine(plan string) string {
	for line := range strings.SplitSeq(plan, "\n") {
		if line = strings.TrimSpace(strings.TrimLeft(line, "#*- ")); line != "" {
			return truncateRunes(line, maxSummaryRunes)
		}
	}
	return ""
}
