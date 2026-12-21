package acp

import (
	"encoding/json"
	"slices"

	"ducorin/internal/agent"
)

const protocolVersion = 1

type initializeResult struct {
	AgentCapabilities struct {
		LoadSession         bool `json:"loadSession"`
		SessionCapabilities struct {
			Resume *struct{} `json:"resume"`
			List   *struct{} `json:"list"`
		} `json:"sessionCapabilities"`
		PromptCapabilities struct {
			Image bool `json:"image"`
		} `json:"promptCapabilities"`
	} `json:"agentCapabilities"`
}

type sessionParams struct {
	SessionID  string     `json:"sessionId,omitempty"`
	Cwd        string     `json:"cwd"`
	McpServers []struct{} `json:"mcpServers"`
}

type option struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type configOption struct {
	ID           string   `json:"id"`
	Category     string   `json:"category"`
	CurrentValue string   `json:"currentValue"`
	Options      []option `json:"options"`
}

// sessionSetup is what an agent says about a session it made or reopened. configOptions is the current
// form; models and modes are the older one some agents still send alone.
type sessionSetup struct {
	SessionID     string         `json:"sessionId"`
	ConfigOptions []configOption `json:"configOptions"`
	Models        *struct {
		CurrentModelID  string `json:"currentModelId"`
		AvailableModels []struct {
			ModelID     string `json:"modelId"`
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"availableModels"`
	} `json:"models"`
	Modes *struct {
		CurrentModeID  string `json:"currentModeId"`
		AvailableModes []struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"availableModes"`
	} `json:"modes"`
}

const (
	categoryModel  = "model"
	categoryMode   = "mode"
	categoryEffort = "thought_level"
)

// choices are the things a session can be switched between, by category.
type choices map[string]configOption

func (setup sessionSetup) choices() choices {
	found := choices{}
	for _, each := range setup.ConfigOptions {
		if each.Category != "" {
			found[each.Category] = each
		}
	}
	if _, ok := found[categoryModel]; !ok && setup.Models != nil {
		models := configOption{CurrentValue: setup.Models.CurrentModelID}
		for _, model := range setup.Models.AvailableModels {
			models.Options = append(models.Options, option{Value: model.ModelID, Name: model.Name, Description: model.Description})
		}
		found[categoryModel] = models
	}
	if _, ok := found[categoryMode]; !ok && setup.Modes != nil {
		modes := configOption{CurrentValue: setup.Modes.CurrentModeID}
		for _, mode := range setup.Modes.AvailableModes {
			modes.Options = append(modes.Options, option{Value: mode.ID, Name: mode.Name, Description: mode.Description})
		}
		found[categoryMode] = modes
	}
	return found
}

func (found choices) has(category, value string) bool {
	return slices.ContainsFunc(found[category].Options, func(each option) bool { return each.Value == value })
}

func (found choices) name(category, value string) string {
	for _, each := range found[category].Options {
		if each.Value == value {
			return each.Name
		}
	}
	return value
}

// capabilities is what the phone's pickers show; modes that skip approvals are left out.
func (found choices) capabilities(neverOffer []string, commands []agent.Command) agent.Capabilities {
	capabilities := agent.Capabilities{Commands: commands, Models: []agent.Model{}, Modes: []agent.Choice{}}
	if capabilities.Commands == nil {
		capabilities.Commands = []agent.Command{}
	}
	for _, mode := range found[categoryMode].Options {
		if !agent.ForbiddenMode(mode.Value, neverOffer) {
			capabilities.Modes = append(capabilities.Modes, agent.Choice{ID: mode.Value, Label: mode.Name, Description: mode.Description})
		}
	}
	efforts := []string{}
	for _, effort := range found[categoryEffort].Options {
		efforts = append(efforts, effort.Value)
	}
	for _, model := range found[categoryModel].Options {
		capabilities.Models = append(capabilities.Models, agent.Model{
			Value: model.Value, DisplayName: model.Name, Description: model.Description,
			SupportedEffortLevels: efforts, SupportsAutoMode: found.has(categoryMode, "auto"),
		})
	}
	return capabilities
}

type contentBlock struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
}

type promptParams struct {
	SessionID string         `json:"sessionId"`
	Prompt    []contentBlock `json:"prompt"`
}

type promptResult struct {
	StopReason string `json:"stopReason,omitempty"`
	Usage      *struct {
		InputTokens       int64 `json:"inputTokens"`
		OutputTokens      int64 `json:"outputTokens"`
		CachedReadTokens  int64 `json:"cachedReadTokens"`
		CachedWriteTokens int64 `json:"cachedWriteTokens"`
	} `json:"usage,omitempty"`
}

type updateParams struct {
	SessionID string `json:"sessionId"`
	Update    update `json:"update"`
}

type update struct {
	Kind string `json:"sessionUpdate"`
	// Content is one block for message chunks and a list for tool calls.
	Content       json.RawMessage `json:"content"`
	Used          int             `json:"used"`
	Size          int             `json:"size"`
	CurrentModeID string          `json:"currentModeId"`
	ConfigOptions []configOption  `json:"configOptions"`
	Commands      []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	} `json:"availableCommands"`
	toolCall
}

type toolCall struct {
	ToolCallID string          `json:"toolCallId"`
	Name       string          `json:"name"`
	Title      string          `json:"title"`
	ToolKind   string          `json:"kind"`
	Status     string          `json:"status"`
	RawInput   json.RawMessage `json:"rawInput"`
	RawOutput  json.RawMessage `json:"rawOutput"`
	Locations  []struct {
		Path string `json:"path"`
	} `json:"locations"`
}

type toolContent struct {
	Type    string       `json:"type"`
	Content contentBlock `json:"content"`
	Path    string       `json:"path"`
	OldText string       `json:"oldText"`
	NewText string       `json:"newText"`
}

type permissionParams struct {
	ToolCall struct {
		toolCall
		Content json.RawMessage `json:"content"`
	} `json:"toolCall"`
	Options []struct {
		OptionID string `json:"optionId"`
		Kind     string `json:"kind"`
	} `json:"options"`
}

type permissionResult struct {
	Outcome struct {
		Outcome  string `json:"outcome"`
		OptionID string `json:"optionId,omitempty"`
	} `json:"outcome"`
}

type listResult struct {
	Sessions []struct {
		SessionID string `json:"sessionId"`
		Cwd       string `json:"cwd"`
		Title     string `json:"title"`
		UpdatedAt string `json:"updatedAt"`
	} `json:"sessions"`
	NextCursor string `json:"nextCursor"`
}
