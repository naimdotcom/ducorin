package shared

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"time"
)

// Chats are saved in the same line format Claude Code writes, so listing, search and live updates
// work for every agent without code of their own.
type Transcript struct {
	Path  string
	Cwd   string
	Agent string
}

func (chat Transcript) Append(record map[string]any) {
	record["uuid"] = RandomID()
	record["timestamp"] = time.Now().UTC().Format(time.RFC3339Nano)
	record["cwd"] = chat.Cwd
	record["entrypoint"] = chat.Agent
	encoded, err := json.Marshal(record)
	if err != nil {
		log.Printf("save chat: %v", err)
		return
	}
	file, err := os.OpenFile(chat.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		log.Printf("save chat: %v", err)
		return
	}
	defer file.Close()
	if _, err := file.Write(append(encoded, '\n')); err != nil {
		log.Printf("save chat: %v", err)
	}
}

func (chat Transcript) Message(role string, content any) {
	chat.Append(map[string]any{"type": role, "message": map[string]any{"content": content}})
}

func (chat Transcript) Block(role string, block map[string]any) {
	chat.Message(role, []map[string]any{block})
}

// RandomID is a random UUID, the form many CLIs require of a session ID.
func RandomID() string {
	bytes := make([]byte, 16)
	rand.Read(bytes)
	bytes[6], bytes[8] = bytes[6]&0x0f|0x40, bytes[8]&0x3f|0x80
	text := hex.EncodeToString(bytes)
	return text[:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:]
}
