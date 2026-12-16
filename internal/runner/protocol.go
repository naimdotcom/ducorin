package runner

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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
	// Response is a control_response's body.
	Response       json.RawMessage `json:"response"`
	Model          string          `json:"model"`
	PermissionMode string          `json:"permissionMode"`
	// ParentToolUseID is set on messages from a subagent; Tether follows only the main conversation.
	ParentToolUseID *string               `json:"parent_tool_use_id"`
	Event           json.RawMessage       `json:"event"`
	ModelUsage      map[string]modelUsage `json:"modelUsage"`
}

type modelUsage struct {
	ContextWindow int `json:"contextWindow"`
}

// streamEvent is the API event inside a stream_event line (with --include-partial-messages).
type streamEvent struct {
	Type    string `json:"type"`
	Message struct {
		Usage tokenUsage `json:"usage"`
	} `json:"message"`
	Delta struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"delta"`
}

type tokenUsage struct {
	InputTokens              int `json:"input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
}

// contextSize is how much of the context window the request filled.
func (usage tokenUsage) contextSize() int {
	return usage.InputTokens + usage.CacheCreationInputTokens + usage.CacheReadInputTokens
}

// toolRequest is a control_request asking whether a tool may run.
type toolRequest struct {
	Subtype               string            `json:"subtype"`
	ToolName              string            `json:"tool_name"`
	Input                 json.RawMessage   `json:"input"`
	PermissionSuggestions []json.RawMessage `json:"permission_suggestions"`
}

// Message is what the phone sends Claude: text, and pictures such as screenshots or photos.
type Message struct {
	Text   string  `json:"text"`
	Images []Image `json:"images"`
}

// Image is a picture as base64, the way the Messages API takes it.
type Image struct {
	MediaType string `json:"mediaType"`
	Data      string `json:"data"`
}

const (
	maxImages = 4
	// The Messages API refuses larger images.
	maxImageBytes = 5 << 20
)

var (
	ErrEmptyMessage = errors.New("the message is empty")
	ErrInvalidImage = fmt.Errorf("pictures must be PNG, JPEG, GIF or WebP, at most %d per message and %d MB each", maxImages, maxImageBytes>>20)
)

var imageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

func (message Message) validate() error {
	if strings.TrimSpace(message.Text) == "" && len(message.Images) == 0 {
		return ErrEmptyMessage
	}
	if len(message.Images) > maxImages {
		return ErrInvalidImage
	}
	for _, image := range message.Images {
		if !imageTypes[image.MediaType] || base64.StdEncoding.DecodedLen(len(image.Data)) > maxImageBytes {
			return ErrInvalidImage
		}
		if _, err := base64.StdEncoding.DecodeString(image.Data); err != nil {
			return ErrInvalidImage
		}
	}
	return nil
}

type userMessage struct {
	Type            string  `json:"type"`
	Message         content `json:"message"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
	SessionID       string  `json:"session_id"`
}

// Content is plain text, or a list of blocks when there are pictures.
type content struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type contentBlock struct {
	Type   string       `json:"type"`
	Text   string       `json:"text,omitempty"`
	Source *imageSource `json:"source,omitempty"`
}

type imageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

func newUserMessage(message Message) userMessage {
	if len(message.Images) == 0 {
		return userMessage{Type: "user", Message: content{Role: "user", Content: message.Text}}
	}
	blocks := make([]contentBlock, 0, len(message.Images)+1)
	for _, image := range message.Images {
		blocks = append(blocks, contentBlock{Type: "image", Source: &imageSource{Type: "base64", MediaType: image.MediaType, Data: image.Data}})
	}
	if strings.TrimSpace(message.Text) != "" {
		blocks = append(blocks, contentBlock{Type: "text", Text: message.Text})
	}
	return userMessage{Type: "user", Message: content{Role: "user", Content: blocks}}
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

type setModelRequest struct {
	Subtype string `json:"subtype"`
	Model   string `json:"model"`
}

type setModeRequest struct {
	Subtype string `json:"subtype"`
	Mode    string `json:"mode"`
}

// Claude Code has no set_effort request; apply_flag_settings takes the setting instead.
type flagSettingsRequest struct {
	Subtype  string         `json:"subtype"`
	Settings map[string]any `json:"settings"`
}

// initializeReply is the part of the initialize answer the phone may see. It leaves out "account",
// which holds the signed-in email address.
type initializeReply struct {
	Commands []Command `json:"commands"`
	Models   []Model   `json:"models"`
}

type Command struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	ArgumentHint string `json:"argumentHint"`
}

type Model struct {
	Value                 string   `json:"value"`
	DisplayName           string   `json:"displayName"`
	Description           string   `json:"description"`
	SupportedEffortLevels []string `json:"supportedEffortLevels"`
	SupportsAutoMode      bool     `json:"supportsAutoMode"`
}

type controlReply struct {
	Subtype   string          `json:"subtype"`
	RequestID string          `json:"request_id"`
	Response  json.RawMessage `json:"response"`
	Error     string          `json:"error"`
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

// newSessionID makes a random (version 4) UUID, the form Claude Code's session IDs take.
func newSessionID() string {
	bytes := make([]byte, 16)
	rand.Read(bytes)
	bytes[6] = bytes[6]&0x0f | 0x40
	bytes[8] = bytes[8]&0x3f | 0x80
	encoded := hex.EncodeToString(bytes)
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:]
}

func randomID() string {
	bytes := make([]byte, 12)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}
