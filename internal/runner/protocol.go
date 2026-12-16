package runner

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"

	"tether/internal/hooks"
)

// Claude Code's stream-json protocol, as `claude -p --input-format stream-json --output-format stream-json`
// speaks it (checked against claude 2.1.202; see the step 6.0 notes in .private/ROADMAP.md).

// incoming is one line Claude Code writes, only the fields Tether reads.
type incoming struct {
	Type      string          `json:"type"`
	Subtype   string          `json:"subtype"`
	RequestID string          `json:"request_id"`
	Request   json.RawMessage `json:"request"`
	IsError   bool            `json:"is_error"`
	Result    string          `json:"result"`
}

// toolRequest is a control_request asking whether a tool may run.
type toolRequest struct {
	Subtype               string            `json:"subtype"`
	ToolName              string            `json:"tool_name"`
	Input                 json.RawMessage   `json:"input"`
	PermissionSuggestions []json.RawMessage `json:"permission_suggestions"`
}

type userMessage struct {
	Type            string  `json:"type"`
	Message         content `json:"message"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
	SessionID       string  `json:"session_id"`
}

type content struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func newUserMessage(text string) userMessage {
	return userMessage{Type: "user", Message: content{Role: "user", Content: text}}
}

type controlRequest struct {
	Type      string `json:"type"`
	RequestID string `json:"request_id"`
	Request   any    `json:"request"`
}

func newControlRequest(request any) controlRequest {
	return controlRequest{Type: "control_request", RequestID: randomID(), Request: request}
}

type subtypeOnly struct {
	Subtype string `json:"subtype"`
}

type controlResponse struct {
	Type     string       `json:"type"`
	Response responseBody `json:"response"`
}

type responseBody struct {
	Subtype   string          `json:"subtype"`
	RequestID string          `json:"request_id"`
	Response  *hooks.Decision `json:"response,omitempty"`
	Error     string          `json:"error,omitempty"`
}

// A tool decision has the same shape as a PermissionRequest hook's decision.
func decisionResponse(requestID string, decision hooks.Decision) controlResponse {
	return controlResponse{Type: "control_response", Response: responseBody{Subtype: "success", RequestID: requestID, Response: &decision}}
}

func errorResponse(requestID, message string) controlResponse {
	return controlResponse{Type: "control_response", Response: responseBody{Subtype: "error", RequestID: requestID, Error: message}}
}

func randomID() string {
	bytes := make([]byte, 12)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}
