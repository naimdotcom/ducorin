package hooks

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"tether/internal/notify"
	"tether/internal/sessions"
)

// Claude Code shows its own permission notification only after about six seconds, so whoever answers at
// the Mac right away is not disturbed. Tether waits the same way before notifying.
const attentionDelay = 5 * time.Second

// Status is what a session is doing, as the phone shows it.
type Status string

const (
	StatusWorking  Status = "working"
	StatusNeedsYou Status = "needs_you"
	StatusIdle     Status = "idle"
)

// Input is the JSON Claude Code posts for every hook event (only the fields Tether uses).
type Input struct {
	SessionID            string          `json:"session_id"`
	TranscriptPath       string          `json:"transcript_path"`
	Cwd                  string          `json:"cwd"`
	Event                string          `json:"hook_event_name"`
	NotificationType     string          `json:"notification_type"`
	Message              string          `json:"message"`
	ToolName             string          `json:"tool_name"`
	ToolInput            json.RawMessage `json:"tool_input"`
	LastAssistantMessage string          `json:"last_assistant_message"`
	// PermissionSuggestions are the "don't ask again" updates Claude Code offers with a PermissionRequest.
	PermissionSuggestions []json.RawMessage `json:"permission_suggestions"`
}

// Permission is a tool call (or an AskUserQuestion) waiting for an answer from Tether.
type Permission struct {
	ID          string          `json:"id"`
	Project     string          `json:"project"`
	Session     string          `json:"session"`
	ProjectName string          `json:"projectName"`
	ToolName    string          `json:"toolName"`
	ToolInput   json.RawMessage `json:"toolInput"`
	Suggestions []Suggestion    `json:"suggestions"`
	CreatedAt   time.Time       `json:"createdAt"`

	inputKey string
	done     chan struct{}
	decision *Decision // set once, before done closes; nil when resolved without an answer
}

type Snapshot struct {
	Permissions []Permission      `json:"permissions"`
	Sessions    map[string]Status `json:"sessions"` // keyed "project/session"
}

type Hub struct {
	library  *sessions.Library
	notifier *notify.Notifier

	mutex       sync.Mutex
	permissions map[string]*Permission
	activity    map[string]Status
	subscribers map[chan struct{}]struct{}
}

func NewHub(library *sessions.Library, notifier *notify.Notifier) *Hub {
	return &Hub{
		library:     library,
		notifier:    notifier,
		permissions: map[string]*Permission{},
		activity:    map[string]Status{},
		subscribers: map[chan struct{}]struct{}{},
	}
}

type session struct {
	project, id, name string
}

func (session session) key() string { return session.project + "/" + session.id }

func (session session) url() string {
	return "/p/" + url.PathEscape(session.project) + "/s/" + url.PathEscape(session.id)
}

func (hub *Hub) sessionOf(input Input) (session, bool) {
	project, id, ok := hub.library.SessionKey(input.TranscriptPath)
	name := filepath.Base(input.Cwd)
	if input.Cwd == "" {
		name = project
	}
	return session{project: project, id: id, name: name}, ok
}

// Handle records an event that needs no answer: the session's status, and a notification when due.
func (hub *Hub) Handle(input Input) {
	current, ok := hub.sessionOf(input)
	if !ok {
		return
	}
	switch input.Event {
	case "UserPromptSubmit":
		hub.resolveSession(current, "")
		hub.setActivity(current, StatusWorking)
	case "PostToolUse", "PostToolUseFailure":
		// The tool ran, so any request for it was answered at the Mac.
		hub.resolveSession(current, inputKey(input.ToolName, input.ToolInput))
		hub.setActivity(current, StatusWorking)
	case "Stop":
		hub.resolveSession(current, "")
		hub.setActivity(current, StatusIdle)
		hub.notifier.Send(notify.Message{
			Kind:  notify.KindFinished,
			Title: current.name,
			Body:  finishedBody(input.LastAssistantMessage),
			URL:   current.url(),
			Tag:   "session-" + current.id,
		})
	case "Interrupt":
		hub.resolveSession(current, "")
		hub.setActivity(current, StatusIdle)
	case "SessionEnd":
		hub.resolveSession(current, "")
		hub.mutex.Lock()
		delete(hub.activity, current.key())
		hub.mutex.Unlock()
		hub.broadcast()
	case "Notification":
		hub.handleNotification(current, input)
	}
}

func (hub *Hub) handleNotification(current session, input Input) {
	switch input.NotificationType {
	case "permission_prompt":
		// Requests held for the phone already notified; this covers answering from the phone being off.
		if hub.hasPermission(current) {
			return
		}
		hub.setActivity(current, StatusNeedsYou)
		hub.notifyAttention(current, "Needs your permission", input.Message, "")
	case "elicitation_dialog", "agent_needs_input":
		hub.setActivity(current, StatusNeedsYou)
		hub.notifyAttention(current, "Has a question for you", input.Message, "")
	case "idle_prompt":
		hub.setActivity(current, StatusIdle)
	}
}

// notifyAttention notifies that a session waits; permissionID lets the Mac notification answer it.
func (hub *Hub) notifyAttention(current session, headline, detail, permissionID string) {
	body := headline
	if detail != "" {
		body += "\n" + detail
	}
	hub.notifier.Send(notify.Message{Kind: notify.KindAttention, Title: current.name, Body: body, URL: current.url(), Tag: "session-" + current.id, PermissionID: permissionID})
}

// RequestPermission holds Claude Code's permission request until Tether answers, the request is
// answered at the Mac, or Claude Code gives up. ok is false when Tether does not answer.
func (hub *Hub) RequestPermission(ctx context.Context, input Input) (decision Decision, ok bool) {
	current, known := hub.sessionOf(input)
	if !known || !hub.notifier.Preferences().AnswerFromPhone {
		return Decision{}, false
	}
	permission := &Permission{
		ID:          randomID(),
		Project:     current.project,
		Session:     current.id,
		ProjectName: current.name,
		ToolName:    input.ToolName,
		ToolInput:   input.ToolInput,
		Suggestions: suggestionsOf(input.PermissionSuggestions),
		CreatedAt:   time.Now(),
		inputKey:    inputKey(input.ToolName, input.ToolInput),
		done:        make(chan struct{}),
	}
	hub.mutex.Lock()
	hub.permissions[permission.ID] = permission
	hub.mutex.Unlock()
	hub.broadcast()

	notifyLater := time.AfterFunc(attentionDelay, func() {
		if input.ToolName == "AskUserQuestion" {
			// Questions need choosing on a screen, so the Mac notification has no buttons for them.
			hub.notifyAttention(current, "Has a question for you", describeTool(input.ToolName, input.ToolInput), "")
			return
		}
		hub.notifyAttention(current, "Wants to use "+input.ToolName, describeTool(input.ToolName, input.ToolInput), permission.ID)
	})
	defer notifyLater.Stop()

	select {
	case <-permission.done:
	case <-ctx.Done():
		hub.resolve(permission.ID, nil)
	}
	if permission.decision == nil {
		return Decision{}, false
	}
	return *permission.decision, true
}

var ErrNoSuchPermission = errors.New("this request was already answered or withdrawn")

// Answer resolves a held request with an answer from the phone or a Mac notification.
func (hub *Hub) Answer(id string, reply Reply) error {
	hub.mutex.Lock()
	permission, ok := hub.permissions[id]
	hub.mutex.Unlock()
	if !ok {
		return ErrNoSuchPermission
	}
	// decide reads only fields fixed at creation, so it needs no lock.
	decision, err := permission.decide(reply)
	if err != nil {
		return err
	}
	if !hub.resolve(id, &decision) {
		return ErrNoSuchPermission
	}
	return nil
}

// resolve removes a held request and wakes its waiting hook; it reports false if it was already gone.
func (hub *Hub) resolve(id string, decision *Decision) bool {
	hub.mutex.Lock()
	permission, ok := hub.permissions[id]
	if ok {
		delete(hub.permissions, id)
		permission.decision = decision
		close(permission.done)
		if decision != nil && decision.Behavior == "allow" {
			hub.activity[permission.Project+"/"+permission.Session] = StatusWorking
		}
	}
	hub.mutex.Unlock()
	if ok {
		hub.broadcast()
	}
	return ok
}

// resolveSession withdraws a session's held requests once the session has moved on without the phone:
// all of them, or only those for one tool call when key is set.
func (hub *Hub) resolveSession(current session, key string) {
	hub.mutex.Lock()
	var ids []string
	for id, permission := range hub.permissions {
		if permission.Project == current.project && permission.Session == current.id && (key == "" || permission.inputKey == key) {
			ids = append(ids, id)
		}
	}
	hub.mutex.Unlock()
	for _, id := range ids {
		hub.resolve(id, nil)
	}
}

func (hub *Hub) hasPermission(current session) bool {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	for _, permission := range hub.permissions {
		if permission.Project == current.project && permission.Session == current.id {
			return true
		}
	}
	return false
}

func (hub *Hub) setActivity(current session, status Status) {
	hub.mutex.Lock()
	changed := hub.activity[current.key()] != status
	hub.activity[current.key()] = status
	hub.mutex.Unlock()
	if changed {
		hub.broadcast()
	}
}

// Snapshot lists held requests (oldest first) and each session's status; a held request makes its
// session "needs you" whatever else happened.
func (hub *Hub) Snapshot() Snapshot {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	snapshot := Snapshot{Permissions: []Permission{}, Sessions: map[string]Status{}}
	for key, status := range hub.activity {
		snapshot.Sessions[key] = status
	}
	for _, permission := range hub.permissions {
		snapshot.Permissions = append(snapshot.Permissions, *permission)
		snapshot.Sessions[permission.Project+"/"+permission.Session] = StatusNeedsYou
	}
	sort.Slice(snapshot.Permissions, func(i, j int) bool {
		return snapshot.Permissions[i].CreatedAt.Before(snapshot.Permissions[j].CreatedAt)
	})
	return snapshot
}

// Subscribe signals (without details) whenever the snapshot changed; signals coalesce, so a slow
// reader never blocks the hub.
func (hub *Hub) Subscribe() (<-chan struct{}, func()) {
	signal := make(chan struct{}, 1)
	hub.mutex.Lock()
	hub.subscribers[signal] = struct{}{}
	hub.mutex.Unlock()
	return signal, func() {
		hub.mutex.Lock()
		delete(hub.subscribers, signal)
		hub.mutex.Unlock()
	}
}

func (hub *Hub) broadcast() {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	for signal := range hub.subscribers {
		select {
		case signal <- struct{}{}:
		default:
		}
	}
}

// inputKey identifies a tool call by its name and input; re-encoding sorts the keys so equal inputs match.
func inputKey(toolName string, toolInput json.RawMessage) string {
	var decoded any
	if err := json.Unmarshal(toolInput, &decoded); err != nil {
		return toolName + string(bytes.TrimSpace(toolInput))
	}
	encoded, _ := json.Marshal(decoded)
	return toolName + string(encoded)
}

func describeTool(toolName string, toolInput json.RawMessage) string {
	var fields map[string]any
	json.Unmarshal(toolInput, &fields)
	if toolName == "AskUserQuestion" {
		if questions := questionsOf(toolInput); len(questions) > 0 {
			return questions[0].Question
		}
	}
	for _, name := range []string{"command", "file_path", "notebook_path", "url", "pattern", "query", "description"} {
		if value, ok := fields[name].(string); ok && value != "" {
			if name == "file_path" || name == "notebook_path" {
				return filepath.Base(value)
			}
			return value
		}
	}
	return toolName
}

func finishedBody(lastMessage string) string {
	text := strings.Join(strings.Fields(lastMessage), " ")
	if text == "" {
		return "Finished"
	}
	return "Finished: " + text
}

func randomID() string {
	bytes := make([]byte, 12)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}
