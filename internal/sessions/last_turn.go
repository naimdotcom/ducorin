package sessions

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"time"
)

const (
	initialTailBytes = 64 * 1024
	maxTailChunk     = 4 << 20
	maxLastTurnScan  = 16 << 20
	maxModeAfterTurn = 1 << 20
)

// LastTurn describes the settings and origin of the most recent main-thread turn in a transcript.
type LastTurn struct {
	Model          string
	Effort         string
	PermissionMode string
	Timestamp      time.Time
	Entrypoint     string
}

type turnRecord struct {
	Type           string `json:"type"`
	Timestamp      string `json:"timestamp"`
	IsSidechain    bool   `json:"isSidechain"`
	Entrypoint     string `json:"entrypoint"`
	Effort         string `json:"effort"`
	RequestedModel string `json:"requestedModel"`
	PermissionMode string `json:"permissionMode"`
	Message        *struct {
		Model string `json:"model"`
	} `json:"message"`
}

// LastTurn reads from the end of a session transcript to find the last main-thread turn's
// model, effort, permission mode, timestamp, and entrypoint.
func (library *Library) LastTurn(projectID, sessionID string) (LastTurn, error) {
	path, err := library.SessionPath(projectID, sessionID)
	if err != nil {
		return LastTurn{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return LastTurn{}, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return LastTurn{}, err
	}
	size := info.Size()
	if size == 0 {
		return LastTurn{}, nil
	}

	var turn LastTurn
	var foundAssistant, foundMode bool
	var trailing []byte
	var scanned int64
	end := size
	chunkSize := int64(initialTailBytes)

	for end > 0 && scanned < maxLastTurnScan {
		start := max(0, end-chunkSize)
		chunkLen := end - start
		buf := make([]byte, chunkLen)
		if _, err := file.Seek(start, io.SeekStart); err != nil {
			return LastTurn{}, err
		}
		if _, err := io.ReadFull(file, buf); err != nil {
			return LastTurn{}, err
		}
		scanned += chunkLen
		if len(trailing) > 0 {
			buf = append(buf, trailing...)
		}
		if start > 0 {
			firstNL := bytes.IndexByte(buf, '\n')
			if firstNL < 0 {
				trailing = buf
				end = start
				chunkSize = min(chunkSize*2, maxTailChunk)
				continue
			}
			trailing = append([]byte(nil), buf[:firstNL]...)
			buf = buf[firstNL+1:]
		} else {
			trailing = nil
		}

		for len(buf) > 0 {
			nl := bytes.LastIndexByte(buf, '\n')
			var line []byte
			if nl < 0 {
				line = buf
				buf = nil
			} else {
				line = buf[nl+1:]
				buf = buf[:nl]
			}
			line = bytes.TrimSpace(line)
			if len(line) == 0 {
				continue
			}
			if !bytes.Contains(line, []byte(`"assistant"`)) && !bytes.Contains(line, []byte(`"user"`)) {
				continue
			}
			var entry turnRecord
			if json.Unmarshal(line, &entry) != nil || entry.IsSidechain {
				continue
			}
			if entry.Type == "assistant" && !foundAssistant {
				model := entry.RequestedModel
				if model == "<synthetic>" {
					model = ""
				}
				if model == "" && entry.Message != nil {
					model = entry.Message.Model
				}
				if model == "<synthetic>" {
					continue
				}
				foundAssistant = true
				turn.Model = model
				turn.Effort = entry.Effort
				turn.Entrypoint = entry.Entrypoint
				if entry.Timestamp != "" {
					if ts, err := time.Parse(time.RFC3339Nano, entry.Timestamp); err == nil {
						turn.Timestamp = ts
					}
				}
			}
			if entry.Type == "user" && !foundMode && entry.PermissionMode != "" {
				foundMode = true
				turn.PermissionMode = entry.PermissionMode
			}
			if foundAssistant && foundMode {
				return turn, nil
			}
		}

		if foundAssistant && scanned >= maxModeAfterTurn {
			return turn, nil
		}
		end = start
		chunkSize = min(chunkSize*2, maxTailChunk)
	}
	return turn, nil
}
