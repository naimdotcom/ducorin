package acp

import (
	"encoding/json"
	"fmt"
	"strings"

	"ducorin/internal/agent"
	"ducorin/internal/hooks"
)

// askQuestionTool is the tool Antigravity calls to ask the person something. ACP has no request for it:
// the call is announced as a tool call and the turn ends, so the answer has to go back as the next message.
const askQuestionTool = "ask_question"

type agentQuestion struct {
	Question      string   `json:"question"`
	Options       []string `json:"options"`
	IsMultiSelect bool     `json:"is_multi_select"`
}

type askedQuestion struct {
	toolCallID string
	questions  []agentQuestion
}

// unaskedQuestions finds an ask_question call from this turn that was never shown to the person.
func (chat *session) unaskedQuestions() (askedQuestion, bool) {
	chat.mutex.Lock()
	defer chat.mutex.Unlock()
	for id, state := range chat.tools {
		if state.asked || state.finished || state.call.Name != askQuestionTool {
			continue
		}
		var input struct {
			Questions []agentQuestion `json:"questions"`
		}
		if json.Unmarshal(state.call.RawInput, &input) != nil || len(input.Questions) == 0 {
			continue
		}
		state.asked = true
		return askedQuestion{toolCallID: id, questions: input.Questions}, true
	}
	return askedQuestion{}, false
}

// askPerson shows the questions on the phone like Claude Code's AskUserQuestion, then sends the answers as the next message.
func (chat *session) askPerson(asked askedQuestion, last string) {
	shown := make([]map[string]any, 0, len(asked.questions))
	for _, question := range asked.questions {
		options := make([]map[string]string, 0, len(question.Options))
		for _, option := range question.Options {
			options = append(options, map[string]string{"label": option})
		}
		shown = append(shown, map[string]any{"question": question.Question, "options": options, "multiSelect": question.IsMultiSelect})
	}
	encoded, err := json.Marshal(map[string]any{"questions": shown})
	if err != nil {
		return
	}
	host := chat.driver.host
	chat.mutex.Lock()
	asks := chat.asks
	chat.mutex.Unlock()
	decision, answered := host.Attention.HoldForPhone(asks, hooks.Input{
		SessionID: chat.id, TranscriptPath: chat.chat.Path, Cwd: chat.folder,
		Event: "PermissionRequest", ToolName: "AskUserQuestion", ToolInput: encoded,
	})
	if !answered || decision.Behavior != "allow" {
		host.Attention.Handle(hooks.Input{Event: "Stop", SessionID: chat.id, TranscriptPath: chat.chat.Path, Cwd: chat.folder, LastAssistantMessage: last})
		return
	}
	var answers struct {
		Answers map[string]string `json:"answers"`
	}
	json.Unmarshal(decision.UpdatedInput, &answers)
	var reply strings.Builder
	reply.WriteString("My answers:")
	for _, question := range asked.questions {
		fmt.Fprintf(&reply, "\n- %s %s", question.Question, answers.Answers[question.Question])
	}
	if err := chat.send(agent.Message{Text: reply.String()}); err != nil {
		host.Attention.Handle(hooks.Input{Event: "Stop", SessionID: chat.id, TranscriptPath: chat.chat.Path, Cwd: chat.folder, LastAssistantMessage: last})
	}
}
