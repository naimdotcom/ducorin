package sessions

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

// Limits keep one huge tool output (a whole file, a long log) from being sent to the phone in full.
const (
	maxTextLength     = 30_000
	maxInputString    = 20_000
	maxPatchLines     = 2_000
	maxRawLength      = 4_000
	maxTranscriptRead = 8 << 20
)

// Item is one thing shown in the chat. Kind says which fields are set.
type Item struct {
	Kind string `json:"kind"` // user, assistant, thinking, tool_use, tool_result, system, divider, raw
	ID   string `json:"id"`
	Time string `json:"time,omitempty"`

	Text  string `json:"text,omitempty"`
	Chips []Chip `json:"chips,omitempty"`
	Model string `json:"model,omitempty"`

	DurationMs int64 `json:"durationMs,omitempty"`

	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"toolUseId,omitempty"`
	IsError   bool            `json:"isError,omitempty"`
	Patch     []Hunk          `json:"patch,omitempty"`
	Stdout    string          `json:"stdout,omitempty"`
	Stderr    string          `json:"stderr,omitempty"`

	Level string `json:"level,omitempty"`
	Label string `json:"label,omitempty"`
	Raw   string `json:"raw,omitempty"`
}

// Chip is context the IDE or Claude Code attached to a prompt, such as the opened file.
type Chip struct {
	Tag  string `json:"tag"`
	Text string `json:"text"`
}

type Hunk struct {
	OldStart int      `json:"oldStart"`
	OldLines int      `json:"oldLines"`
	NewStart int      `json:"newStart"`
	NewLines int      `json:"newLines"`
	Lines    []string `json:"lines"`
}

type record struct {
	Type               string          `json:"type"`
	Subtype            string          `json:"subtype"`
	UUID               string          `json:"uuid"`
	Timestamp          string          `json:"timestamp"`
	IsMeta             bool            `json:"isMeta"`
	IsSidechain        bool            `json:"isSidechain"`
	Cwd                string          `json:"cwd"`
	Entrypoint         string          `json:"entrypoint"`
	Agent              string          `json:"agent"`
	AgentSession       string          `json:"agentSession"`
	Imported           bool            `json:"imported"`
	AITitle            string          `json:"aiTitle"`
	Level              string          `json:"level"`
	Content            json.RawMessage `json:"content"`
	Error              json.RawMessage `json:"error"`
	Message            *message        `json:"message"`
	ThinkingDurationMs int64           `json:"thinkingDurationMs"`
	ToolUseResult      json.RawMessage `json:"toolUseResult"`
}

type message struct {
	Model   string          `json:"model"`
	Content json.RawMessage `json:"content"`
}

type contentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
}

type toolUseResult struct {
	StructuredPatch []Hunk `json:"structuredPatch"`
	Stdout          string `json:"stdout"`
	Stderr          string `json:"stderr"`
}

// ignoredTypes are bookkeeping records with nothing to show in a chat.
var ignoredTypes = map[string]bool{
	"attachment": true, "api-request": true, "api-request-blob": true, "api-request-route": true,
	"api-request-shape": true, "data-flow-records": true, "data-flow-incomplete": true,
	"session-owner": true, "atis-latch": true, "queue-operation": true, "file-history-snapshot": true,
	"file-history-delta": true, "cost-state": true, "tools-used": true, "mode": true,
	"last-prompt": true, "ai-title": true, "agent-session": true, "artifact-autoreact-ledger": true, "derived-from": true,
}

// ReadTranscript returns the chat items in a session file from byte offset `from`, and the offset to
// continue from next time. Only complete lines are read, so a line still being written is picked up later.
func ReadTranscript(path string, from int64) ([]Item, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, from, err
	}
	defer file.Close()
	if _, err := file.Seek(from, io.SeekStart); err != nil {
		return nil, from, err
	}

	items := []Item{}
	reader := bufio.NewReaderSize(file, 256*1024)
	offset := from
	for offset-from < maxTranscriptRead {
		line, err := reader.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return items, offset, err
		}
		lineStart := offset
		offset += int64(len(line))
		items = append(items, itemsFromLine(line, lineStart)...)
	}
	return items, offset, nil
}

func itemsFromLine(line []byte, lineOffset int64) []Item {
	var entry record
	if err := json.Unmarshal(line, &entry); err != nil {
		return []Item{rawItem(fmt.Sprintf("line-%d", lineOffset), "unreadable line", string(line))}
	}
	id := entry.UUID
	if id == "" {
		id = fmt.Sprintf("line-%d", lineOffset)
	}
	if entry.IsSidechain || ignoredTypes[entry.Type] {
		return nil
	}
	switch entry.Type {
	case "user":
		return userItems(entry, id)
	case "assistant":
		return assistantItems(entry, id)
	case "system":
		return systemItems(entry, id)
	}
	return []Item{rawItem(id, entry.Type, string(line))}
}

func userItems(entry record, id string) []Item {
	if entry.IsMeta || entry.Message == nil {
		return nil
	}
	var text string
	if json.Unmarshal(entry.Message.Content, &text) == nil {
		return promptItem(id, entry.Timestamp, text, 0)
	}
	var blocks []contentBlock
	if err := json.Unmarshal(entry.Message.Content, &blocks); err != nil {
		return []Item{rawItem(id, "user message", string(entry.Message.Content))}
	}

	var items []Item
	var texts []string
	images := 0
	for index, block := range blocks {
		switch block.Type {
		case "text":
			texts = append(texts, block.Text)
		case "image":
			images++
		case "tool_result":
			items = append(items, toolResultItem(fmt.Sprintf("%s-%d", id, index), block, entry.ToolUseResult))
		}
	}
	if len(texts) > 0 || images > 0 {
		items = append(promptItem(id, entry.Timestamp, strings.Join(texts, "\n\n"), images), items...)
	}
	return items
}

// contextTags are the wrappers the IDE and Claude Code put around attached context.
var contextTags = []string{
	"ide_opened_file", "ide_selection", "system-reminder", "command-name", "command-message", "command-args",
	"local-command-stdout", "local-command-stderr", "local-command-caveat", "task-notification", "browser_instruction",
}

var contextTagPattern = regexp.MustCompile(`(?s)<(` + strings.Join(contextTags, "|") + `)>(.*?)</(?:` + strings.Join(contextTags, "|") + `)>`)

func promptItem(id, timestamp, text string, images int) []Item {
	var chips []Chip
	remaining := contextTagPattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := contextTagPattern.FindStringSubmatch(match)
		chips = append(chips, Chip{Tag: parts[1], Text: truncate(strings.TrimSpace(parts[2]), maxTextLength)})
		return ""
	})
	for index := 0; index < images; index++ {
		chips = append(chips, Chip{Tag: "image", Text: "Image attached"})
	}
	remaining = strings.TrimSpace(remaining)
	if remaining == "" && len(chips) == 0 {
		return nil
	}
	return []Item{{Kind: "user", ID: id, Time: timestamp, Text: truncate(remaining, maxTextLength), Chips: chips}}
}

func toolResultItem(id string, block contentBlock, extra json.RawMessage) Item {
	item := Item{Kind: "tool_result", ID: id, ToolUseID: block.ToolUseID, IsError: block.IsError}

	var text string
	if json.Unmarshal(block.Content, &text) != nil {
		var parts []contentBlock
		if json.Unmarshal(block.Content, &parts) == nil {
			var texts []string
			for _, part := range parts {
				switch part.Type {
				case "text":
					texts = append(texts, part.Text)
				case "image":
					texts = append(texts, "[image]")
				case "document":
					texts = append(texts, "[document]")
				}
			}
			text = strings.Join(texts, "\n")
		}
	}
	item.Text = truncate(text, maxTextLength)

	// toolUseResult is sometimes a plain string (an error message); only the object form has extras.
	var details toolUseResult
	if len(extra) > 0 && extra[0] == '{' && json.Unmarshal(extra, &details) == nil {
		item.Patch = limitPatch(details.StructuredPatch)
		item.Stdout = truncate(details.Stdout, maxTextLength)
		item.Stderr = truncate(details.Stderr, maxTextLength)
	}
	return item
}

func assistantItems(entry record, id string) []Item {
	if entry.Message == nil {
		return nil
	}
	var blocks []contentBlock
	if err := json.Unmarshal(entry.Message.Content, &blocks); err != nil {
		return []Item{rawItem(id, "assistant message", string(entry.Message.Content))}
	}
	var items []Item
	for index, block := range blocks {
		blockID := fmt.Sprintf("%s-%d", id, index)
		switch block.Type {
		case "text":
			if strings.TrimSpace(block.Text) != "" {
				items = append(items, Item{Kind: "assistant", ID: blockID, Time: entry.Timestamp, Text: truncate(block.Text, maxTextLength), Model: entry.Message.Model})
			}
		case "thinking", "redacted_thinking":
			items = append(items, Item{Kind: "thinking", ID: blockID, Text: truncate(block.Thinking, maxTextLength), DurationMs: entry.ThinkingDurationMs})
		case "tool_use":
			items = append(items, Item{Kind: "tool_use", ID: blockID, ToolUseID: block.ID, Name: block.Name, Input: truncateInput(block.Input)})
		default:
			encoded, _ := json.Marshal(block)
			items = append(items, rawItem(blockID, block.Type, string(encoded)))
		}
	}
	return items
}

func systemItems(entry record, id string) []Item {
	var text string
	json.Unmarshal(entry.Content, &text)
	switch entry.Subtype {
	case "stop_hook_summary":
		return nil
	case "compact_boundary":
		return []Item{{Kind: "divider", ID: id, Time: entry.Timestamp, Text: "Conversation compacted"}}
	case "api_error":
		var apiError struct {
			Formatted string `json:"formatted"`
			Message   string `json:"message"`
		}
		json.Unmarshal(entry.Error, &apiError)
		text = apiError.Formatted
		if text == "" {
			text = apiError.Message
		}
	case "local_command":
		text = contextTagPattern.ReplaceAllString(text, "$2")
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}
	level := entry.Level
	if entry.Subtype == "api_error" {
		level = "error"
	}
	return []Item{{Kind: "system", ID: id, Time: entry.Timestamp, Level: level, Text: truncate(strings.TrimSpace(text), maxTextLength)}}
}

func rawItem(id, label, content string) Item {
	return Item{Kind: "raw", ID: id, Label: label, Raw: truncate(strings.TrimSpace(content), maxRawLength)}
}

func truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !isRuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + fmt.Sprintf("\n… (%d more characters not shown)", len(text)-cut)
}

func isRuneStart(b byte) bool {
	return b&0xC0 != 0x80
}

// truncateInput shortens long string values (for example a whole file passed to Write) and keeps the rest.
func truncateInput(input json.RawMessage) json.RawMessage {
	if len(input) <= maxInputString {
		return input
	}
	var decoded any
	if json.Unmarshal(input, &decoded) != nil {
		return input
	}
	shortened, err := json.Marshal(shortenStrings(decoded))
	if err != nil {
		return input
	}
	return shortened
}

func shortenStrings(value any) any {
	switch typed := value.(type) {
	case string:
		return truncate(typed, maxInputString)
	case map[string]any:
		for key, inner := range typed {
			typed[key] = shortenStrings(inner)
		}
	case []any:
		for index, inner := range typed {
			typed[index] = shortenStrings(inner)
		}
	}
	return value
}

func limitPatch(hunks []Hunk) []Hunk {
	total := 0
	for index, hunk := range hunks {
		total += len(hunk.Lines)
		if total > maxPatchLines {
			return hunks[:index]
		}
	}
	return hunks
}
