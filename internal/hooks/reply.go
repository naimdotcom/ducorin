package hooks

import (
	"encoding/json"
	"strings"
)

// Choice is how a held request was answered from Ducorin.
type Choice string

const (
	ChoiceAllow Choice = "allow"
	// ChoiceAllowAlways allows and applies one of the permission rules Claude Code suggested.
	ChoiceAllowAlways Choice = "allow_always"
	ChoiceDeny        Choice = "deny"
)

// Reply is an answer from the phone or a Mac notification.
type Reply struct {
	Choice Choice `json:"choice"`
	// Suggestion is the index into the request's Suggestions, for ChoiceAllowAlways.
	Suggestion int `json:"suggestion"`
	// Message tells Claude what to do instead, for ChoiceDeny.
	Message string `json:"message"`
	// Answers maps each AskUserQuestion question to the chosen label(s), comma-joined when several.
	Answers map[string]string `json:"answers"`
}

// Decision is Claude Code's PermissionRequest "decision" output.
type Decision struct {
	Behavior           string            `json:"behavior"`
	UpdatedInput       json.RawMessage   `json:"updatedInput,omitempty"`
	UpdatedPermissions []json.RawMessage `json:"updatedPermissions,omitempty"`
	Message            string            `json:"message,omitempty"`
}

// Suggestion is a "don't ask again" option, as Claude Code offered it for this request.
type Suggestion struct {
	Label  string          `json:"label"`
	update json.RawMessage // sent back unchanged, so Ducorin never grants more than Claude Code offered
}

// ReplyError is an answer that does not fit the request.
type ReplyError string

func (err ReplyError) Error() string { return string(err) }

// Question is one AskUserQuestion question, only the fields Ducorin checks.
type Question struct {
	Question string `json:"question"`
}

func (permission *Permission) decide(reply Reply) (Decision, error) {
	var decision Decision
	switch reply.Choice {
	case ChoiceDeny:
		message := "The user said no from Ducorin."
		if text := strings.TrimSpace(reply.Message); text != "" {
			message = "The user said no from Ducorin, and said: " + text
		}
		return Decision{Behavior: "deny", Message: message}, nil
	case ChoiceAllowAlways:
		if reply.Suggestion < 0 || reply.Suggestion >= len(permission.Suggestions) {
			return Decision{}, ReplyError("that option is not offered for this request")
		}
		decision = Decision{Behavior: "allow", UpdatedPermissions: []json.RawMessage{permission.Suggestions[reply.Suggestion].update}}
	case ChoiceAllow:
		decision = Decision{Behavior: "allow"}
	default:
		return Decision{}, ReplyError("unknown choice")
	}
	// Claude Code runs these two only with an updatedInput; AskUserQuestion's carries the answers.
	switch permission.ToolName {
	case "AskUserQuestion":
		input, err := answeredInput(permission.ToolInput, reply.Answers)
		if err != nil {
			return Decision{}, err
		}
		decision.UpdatedInput = input
	case "ExitPlanMode":
		decision.UpdatedInput = permission.ToolInput
	}
	return decision, nil
}

// answeredInput is the question's own input with an answer for every question added.
func answeredInput(toolInput json.RawMessage, answers map[string]string) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(toolInput, &fields); err != nil {
		return nil, err
	}
	questions := questionsOf(toolInput)
	if len(questions) == 0 {
		return nil, ReplyError("the request has no questions")
	}
	complete := map[string]string{}
	for _, question := range questions {
		answer := strings.TrimSpace(answers[question.Question])
		if answer == "" {
			return nil, ReplyError("answer every question")
		}
		complete[question.Question] = answer
	}
	encoded, err := json.Marshal(complete)
	if err != nil {
		return nil, err
	}
	fields["answers"] = encoded
	return json.Marshal(fields)
}

func questionsOf(toolInput json.RawMessage) []Question {
	var input struct {
		Questions []Question `json:"questions"`
	}
	json.Unmarshal(toolInput, &input)
	return input.Questions
}

type permissionUpdate struct {
	Type  string `json:"type"`
	Rules []struct {
		ToolName    string `json:"toolName"`
		RuleContent string `json:"ruleContent"`
	} `json:"rules"`
	Behavior    string   `json:"behavior"`
	Destination string   `json:"destination"`
	Mode        string   `json:"mode"`
	Directories []string `json:"directories"`
}

// suggestionsOf keeps the suggestions the phone can describe; others stay answerable at the Mac.
func suggestionsOf(raw []json.RawMessage) []Suggestion {
	suggestions := []Suggestion{}
	for _, update := range raw {
		if label, ok := suggestionLabel(update); ok {
			suggestions = append(suggestions, Suggestion{Label: label, update: update})
		}
	}
	return suggestions
}

var destinationNames = map[string]string{
	"session":         " for this session",
	"localSettings":   " in this project",
	"projectSettings": " in this project, for everyone",
	"userSettings":    " in every project",
}

func suggestionLabel(raw json.RawMessage) (string, bool) {
	var update permissionUpdate
	if err := json.Unmarshal(raw, &update); err != nil {
		return "", false
	}
	where := destinationNames[update.Destination]
	switch update.Type {
	case "addRules":
		if update.Behavior != "allow" || len(update.Rules) == 0 {
			return "", false
		}
		rules := make([]string, len(update.Rules))
		for i, rule := range update.Rules {
			rules[i] = rule.ToolName
			if rule.RuleContent != "" {
				rules[i] += "(" + rule.RuleContent + ")"
			}
		}
		return "Yes, and don't ask again for " + strings.Join(rules, ", ") + where, true
	case "setMode":
		switch update.Mode {
		case "acceptEdits":
			return "Yes, and allow all edits" + where, true
		case "bypassPermissions", "":
			// Skipping every check is too much to grant from a pocket.
			return "", false
		default:
			return "Yes, and switch to " + update.Mode + " mode", true
		}
	case "addDirectories":
		if len(update.Directories) == 0 {
			return "", false
		}
		return "Yes, and allow access to " + strings.Join(update.Directories, ", ") + where, true
	}
	return "", false
}
