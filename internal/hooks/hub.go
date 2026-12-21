package hooks

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"ducorin/internal/notify"
	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

// Claude Code shows its own permission notification only after about six seconds, so whoever answers at
// the Mac right away is not disturbed. Ducorin waits the same way before notifying.
const attentionDelay = 5 * time.Second

// Hook events from VS Code or a terminal are remembered this long, to warn before the phone sends to the
// same chat: that window may still have it open.
const elsewhereMemory = 10 * time.Minute

// A new hook event from elsewhere refreshes the phone only when the remembered time is older than this.
const elsewhereRefresh = time.Minute

// An external session (VS Code or terminal) that stops sending hook events for this long is assumed to
// have ended without its final hook, so it stops showing as running.
const externalActivityTimeout = 15 * time.Minute

// Status is what a session is doing, as the phone shows it.
type Status string

const (
	StatusWorking  Status = "working"
	StatusNeedsYou Status = "needs_you"
	StatusIdle     Status = "idle"
)

// Input is the JSON Claude Code posts for every hook event (only the fields Ducorin uses).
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

// Permission is a tool call (or an AskUserQuestion) waiting for an answer from Ducorin.
type Permission struct {
	ID           string          `json:"id"`
	Project      string          `json:"project"`
	Session      string          `json:"session"`
	ProjectName  string          `json:"projectName"`
	SessionTitle string          `json:"sessionTitle"`
	Agent        string          `json:"agent"`
	ToolName     string          `json:"toolName"`
	ToolInput    json.RawMessage `json:"toolInput"`
	Suggestions  []Suggestion    `json:"suggestions"`
	CreatedAt    time.Time       `json:"createdAt"`
	// DraftAnswers are AskUserQuestion answers saved for later, keyed by question text, until the request is answered.
	DraftAnswers map[string]string `json:"draftAnswers,omitempty"`

	inputKey string
	done     chan struct{}
	decision *Decision // set once, before done closes; nil when resolved without an answer
}

// Snapshot maps are keyed "project/session".
type Snapshot struct {
	Permissions []Permission      `json:"permissions"`
	Sessions    map[string]Status `json:"sessions"`
	// Ducorin lists the sessions Ducorin runs a Claude Code process for.
	Ducorin map[string]bool `json:"ducorin"`
	// Elsewhere is the last hook event from a Claude Code that Ducorin does not run (VS Code, a terminal).
	Elsewhere map[string]time.Time `json:"elsewhere"`
	// Problems is why Ducorin's process for a session stopped unexpectedly.
	Problems map[string]string `json:"problems"`
	// Runs are the settings and live state of sessions Ducorin runs or was told how to run.
	Runs map[string]Run `json:"runs"`
	// Queues are the in-memory queued messages for sessions, keyed "project/session".
	Queues map[string]QueueState `json:"queues"`
	// UpdatePending means a new version is installed and Ducorin restarts once no chat it runs is busy.
	UpdatePending bool `json:"updatePending"`
	// PhoneSetup is how far this computer is from letting a phone in; nil until Ducorin has checked.
	PhoneSetup *PhoneSetup `json:"phoneSetup,omitempty"`
}

// Run is how Ducorin runs Claude for a session and what that process last reported.
// Empty settings mean Claude Code's own default.
type Run struct {
	// Agent is who runs the chat; "" is Claude Code.
	Agent         string `json:"agent,omitempty"`
	Model         string `json:"model"`
	Mode          string `json:"mode"`
	Effort        string `json:"effort"`
	ActiveModel   string `json:"activeModel"`
	ContextUsed   int    `json:"contextUsed"`
	ContextWindow int    `json:"contextWindow"`
	// Preview is the reply Claude is writing, before it reaches the transcript.
	Preview string `json:"preview"`
}

// QueueItem is a message waiting in Ducorin's in-memory queue for a session.
type QueueItem struct {
	ID         string `json:"id"`
	Text       string `json:"text"`
	ImageCount int    `json:"imageCount,omitempty"`
}

// QueueState is a session's in-memory message queue and whether it is paused.
type QueueState struct {
	Paused bool        `json:"paused"`
	Items  []QueueItem `json:"items"`
}

type Hub struct {
	library  *sessions.Library
	notifier *notify.Notifier
	store    *store.Store

	mutex       sync.Mutex
	permissions map[string]*Permission
	activity    map[string]Status
	activityAt  map[string]time.Time
	ducorin     map[string]bool
	elsewhere   map[string]time.Time
	problems    map[string]string
	runs        map[string]Run
	queues      map[string]QueueState
	agentNames  func(agentID string) string
	// updatePending is shown to the page; the restart itself is decided by whoever set it.
	updatePending bool
	phoneSetup    *PhoneSetup
	subscribers   map[chan struct{}]struct{}
	now           func() time.Time
}

func NewHub(library *sessions.Library, notifier *notify.Notifier) *Hub {
	return &Hub{
		library:     library,
		notifier:    notifier,
		permissions: map[string]*Permission{},
		activity:    map[string]Status{},
		activityAt:  map[string]time.Time{},
		ducorin:     map[string]bool{},
		elsewhere:   map[string]time.Time{},
		problems:    map[string]string{},
		runs:        map[string]Run{},
		queues:      map[string]QueueState{},
		subscribers: map[chan struct{}]struct{}{},
		now:         time.Now,
	}
}

func (hub *Hub) SetStore(database *store.Store) {
	hub.mutex.Lock()
	hub.store = database
	hub.mutex.Unlock()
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
	if input.Event != "SessionEnd" {
		hub.noteUse(current)
	}
	switch input.Event {
	case "UserPromptSubmit":
		hub.resolveSession(current, "", "")
		hub.setActivity(current, StatusWorking)
	case "PostToolUse", "PostToolUseFailure":
		// The tool ran, so any request for it was answered at the Mac.
		hub.resolveSession(current, input.ToolName, inputKey(input.ToolName, input.ToolInput))
		hub.setActivity(current, StatusWorking)
	case "Stop":
		hub.resolveSession(current, "", "")
		hub.setActivity(current, StatusIdle)
		hub.notifier.Send(notify.Message{
			Kind:      notify.KindFinished,
			Title:     hub.notificationTitle(current),
			Body:      finishedBody(input.LastAssistantMessage),
			URL:       current.url(),
			Tag:       "session-" + current.id,
			ProjectID: current.project,
		})
	case "Interrupt":
		hub.resolveSession(current, "", "")
		hub.setActivity(current, StatusIdle)
	case "SessionEnd":
		hub.resolveSession(current, "", "")
		hub.mutex.Lock()
		delete(hub.activity, current.key())
		delete(hub.activityAt, current.key())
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
		hub.notifyAttention(current, "Needs your permission", input.Message, "", false)
	case "elicitation_dialog", "agent_needs_input":
		hub.setActivity(current, StatusNeedsYou)
		hub.notifyAttention(current, "Has a question for you", input.Message, "", false)
	case "idle_prompt":
		hub.setActivity(current, StatusIdle)
	}
}

// notifyAttention notifies that a session waits; permissionID lets the Mac notification answer it, and
// answerable lets the phone's notification answer it too.
func (hub *Hub) notifyAttention(current session, headline, detail, permissionID string, answerable bool) {
	body := headline
	if detail != "" {
		body += "\n" + detail
	}
	hub.notifier.Send(notify.Message{Kind: notify.KindAttention, Title: hub.notificationTitle(current), Body: body, URL: current.url(), Tag: "session-" + current.id, PermissionID: permissionID, Answerable: answerable, ProjectID: current.project})
}

// RequestPermission holds Claude Code's permission request until Ducorin answers, the request is
// answered at the Mac, or Claude Code gives up. ok is false when Ducorin does not answer.
func (hub *Hub) RequestPermission(ctx context.Context, input Input) (decision Decision, ok bool) {
	current, known := hub.sessionOf(input)
	if !known {
		return Decision{}, false
	}
	hub.noteUse(current)
	if !hub.notifier.Preferences().AnswerFromPhone {
		return Decision{}, false
	}
	return hub.hold(ctx, current, input)
}

// HoldForPhone holds a permission request from a Claude Code process Ducorin runs. Nobody sits at a
// terminal for those, so the phone answers whatever the "answer from the phone" preference says.
func (hub *Hub) HoldForPhone(ctx context.Context, input Input) (decision Decision, ok bool) {
	current, known := hub.sessionOf(input)
	if !known {
		return Decision{}, false
	}
	return hub.hold(ctx, current, input)
}

// agentOf names the add-on that runs a chat; chats without a recorded agent are Claude Code's own.
func (hub *Hub) agentOf(current session) string {
	if agentID, _ := hub.library.SessionAgent(current.project, current.id); agentID != "" {
		return agentID
	}
	return "claude"
}

func (hub *Hub) hold(ctx context.Context, current session, input Input) (decision Decision, ok bool) {
	permission := &Permission{
		ID:           randomID(),
		Project:      current.project,
		Session:      current.id,
		ProjectName:  current.name,
		SessionTitle: hub.library.SessionTitle(current.project, current.id),
		Agent:        hub.agentOf(current),
		ToolName:     input.ToolName,
		ToolInput:    input.ToolInput,
		Suggestions:  suggestionsOf(input.PermissionSuggestions),
		CreatedAt:    hub.now(),
		inputKey:     inputKey(input.ToolName, input.ToolInput),
		done:         make(chan struct{}),
	}
	hub.mutex.Lock()
	var staleIDs []string
	for id, existing := range hub.permissions {
		if existing.Project == permission.Project && existing.Session == permission.Session && existing.inputKey == permission.inputKey {
			staleIDs = append(staleIDs, id)
		}
	}
	hub.mutex.Unlock()
	for _, id := range staleIDs {
		hub.resolve(id, nil, "withdrawn", "computer")
	}

	hub.mutex.Lock()
	hub.permissions[permission.ID] = permission
	hub.mutex.Unlock()
	// A matching auto-rule answers before anyone is notified; resolve records it in the history.
	if hub.autoAllowed(current, input.Cwd, input) {
		if decision, err := permission.decide(Reply{Choice: ChoiceAllow}); err == nil && hub.resolve(permission.ID, &decision, "auto_allowed", "auto-rule") {
			return decision, true
		}
	}
	hub.broadcast()

	notifyLater := time.AfterFunc(attentionDelay, func() {
		if input.ToolName == "AskUserQuestion" {
			// Questions need choosing on a screen, so the Mac notification has no buttons for them.
			hub.notifyAttention(current, "Has a question for you", describeTool(input.ToolName, input.ToolInput), "", false)
			return
		}
		headline, detail := attentionHeadline(input.ToolName, input.ToolInput)
		hub.notifyAttention(current, headline, detail, permission.ID, isYesOrNo(input.ToolName))
	})
	defer notifyLater.Stop()

	select {
	case <-permission.done:
	case <-ctx.Done():
		hub.resolve(permission.ID, nil, "withdrawn", "")
	}
	if permission.decision == nil {
		return Decision{}, false
	}
	return *permission.decision, true
}

var ErrNoSuchPermission = errors.New("this request was already answered or withdrawn")

// SaveDraft keeps unfinished answers to a held AskUserQuestion so any device can finish them later.
func (hub *Hub) SaveDraft(id string, answers map[string]string) error {
	hub.mutex.Lock()
	permission, ok := hub.permissions[id]
	if !ok {
		hub.mutex.Unlock()
		return ErrNoSuchPermission
	}
	if permission.ToolName != "AskUserQuestion" {
		hub.mutex.Unlock()
		return ReplyError("only questions can be saved for later")
	}
	draft := make(map[string]string, len(answers))
	for question, answer := range answers {
		draft[question] = answer
	}
	permission.DraftAnswers = draft
	hub.mutex.Unlock()
	hub.broadcast()
	return nil
}

// Answer resolves a held request with an answer from the computer.
func (hub *Hub) Answer(id string, reply Reply) error {
	return hub.AnswerAs(id, reply, "computer")
}

// AnswerAs resolves a held request and records who answered it.
func (hub *Hub) AnswerAs(id string, reply Reply, answeredBy string) error {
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
	outcome := "allowed"
	switch reply.Choice {
	case ChoiceAllowAlways:
		outcome = "allowed_always"
	case ChoiceDeny:
		outcome = "denied"
	}
	if !hub.resolve(id, &decision, outcome, answeredBy) {
		return ErrNoSuchPermission
	}
	return nil
}

// StopAll denies every pending permission request and returns how many were stopped.
func (hub *Hub) StopAll(answeredBy string) int {
	hub.mutex.Lock()
	ids := make([]string, 0, len(hub.permissions))
	for id := range hub.permissions {
		ids = append(ids, id)
	}
	hub.mutex.Unlock()
	stopped := 0
	for _, id := range ids {
		decision := Decision{Behavior: "deny", Message: "Stopped from Ducorin."}
		if hub.resolve(id, &decision, "stopped", answeredBy) {
			stopped++
		}
	}
	return stopped
}

// resolve removes a held request and wakes its waiting hook; it reports false if it was already gone.
func (hub *Hub) resolve(id string, decision *Decision, outcome, answeredBy string) bool {
	var entry *store.ApprovalHistoryEntry
	hub.mutex.Lock()
	permission, ok := hub.permissions[id]
	if ok {
		delete(hub.permissions, id)
		permission.decision = decision
		close(permission.done)
		now := hub.now()
		if decision != nil && decision.Behavior == "allow" {
			key := permission.Project + "/" + permission.Session
			hub.activity[key] = StatusWorking
			hub.activityAt[key] = now
		}
		if hub.store != nil {
			entry = &store.ApprovalHistoryEntry{
				ProjectID:    permission.Project,
				ProjectName:  permission.ProjectName,
				SessionID:    permission.Session,
				ToolName:     permission.ToolName,
				InputSummary: summarizeToolInput(permission.ToolName, permission.ToolInput),
				Outcome:      outcome,
				AnsweredBy:   answeredBy,
				AskedAt:      permission.CreatedAt,
				AnsweredAt:   now,
			}
		}
	}
	hub.mutex.Unlock()
	if entry != nil {
		if err := hub.store.RecordApprovalHistory(*entry); err != nil {
			log.Printf("record approval history: %v", err)
		}
	}
	if ok {
		hub.broadcast()
	}
	return ok
}

// resolveSession withdraws a session's held requests once the session has moved on without the phone:
// all of them, or only those for one tool call when key is set (or by tool name for interactive tools).
func (hub *Hub) resolveSession(current session, toolName, key string) {
	hub.mutex.Lock()
	var ids []string
	for id, permission := range hub.permissions {
		if permission.Project == current.project && permission.Session == current.id &&
			(key == "" || permission.inputKey == key || (matchByToolName(toolName) && permission.ToolName == toolName)) {
			ids = append(ids, id)
		}
	}
	hub.mutex.Unlock()
	for _, id := range ids {
		hub.resolve(id, nil, "withdrawn", "computer")
	}
}

// isYesOrNo is true for a held request that Allow or Deny answers fully, without reading anything first.
func isYesOrNo(toolName string) bool {
	return toolName != "ExitPlanMode" && toolName != "AskUserQuestion"
}

func matchByToolName(toolName string) bool {
	return toolName == "ExitPlanMode" || toolName == "AskUserQuestion"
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

// noteUse remembers that a Claude Code Ducorin does not run used this session just now.
func (hub *Hub) noteUse(current session) {
	now := hub.now()
	hub.mutex.Lock()
	if hub.ducorin[current.key()] {
		hub.mutex.Unlock()
		return
	}
	stale := now.Sub(hub.elsewhere[current.key()]) > elsewhereRefresh
	hub.elsewhere[current.key()] = now
	hub.mutex.Unlock()
	if stale {
		hub.broadcast()
	}
}

// SetActivity records what a session Ducorin runs is doing.
func (hub *Hub) SetActivity(project, id string, status Status) {
	hub.setActivity(session{project: project, id: id}, status)
}

// SetDucorinProcess records whether Ducorin runs a Claude Code process for a session.
func (hub *Hub) SetDucorinProcess(project, id string, running bool) {
	key := session{project: project, id: id}.key()
	hub.mutex.Lock()
	if running {
		hub.ducorin[key] = true
	} else {
		delete(hub.ducorin, key)
	}
	hub.mutex.Unlock()
	hub.broadcast()
}

// SetProblem records why Ducorin's process for a session stopped; an empty message clears it.
func (hub *Hub) SetProblem(project, id, message string) {
	key := session{project: project, id: id}.key()
	hub.mutex.Lock()
	changed := hub.problems[key] != message
	if message == "" {
		delete(hub.problems, key)
	} else {
		hub.problems[key] = message
	}
	hub.mutex.Unlock()
	if changed {
		hub.broadcast()
	}
}

// SetRun records how Ducorin runs a session and what its process reported.
func (hub *Hub) SetRun(project, id string, run Run) {
	key := session{project: project, id: id}.key()
	hub.mutex.Lock()
	changed := hub.runs[key] != run
	hub.runs[key] = run
	hub.mutex.Unlock()
	if changed {
		hub.broadcast()
	}
}

// SetQueue records a session's in-memory message queue; an empty queue removes the entry.
func (hub *Hub) SetQueue(project, id string, queue QueueState) {
	key := session{project: project, id: id}.key()
	hub.mutex.Lock()
	prev := hub.queues[key]
	changed := !queueStatesEqual(prev, queue)
	if len(queue.Items) == 0 {
		delete(hub.queues, key)
	} else {
		items := make([]QueueItem, len(queue.Items))
		copy(items, queue.Items)
		hub.queues[key] = QueueState{Paused: queue.Paused, Items: items}
	}
	hub.mutex.Unlock()
	if changed {
		hub.broadcast()
	}
}

func queueStatesEqual(a, b QueueState) bool {
	if a.Paused != b.Paused || len(a.Items) != len(b.Items) {
		return false
	}
	for i := range a.Items {
		if a.Items[i] != b.Items[i] {
			return false
		}
	}
	return true
}

func (hub *Hub) setActivity(current session, status Status) {
	now := hub.now()
	hub.mutex.Lock()
	changed := hub.activity[current.key()] != status
	hub.activity[current.key()] = status
	hub.activityAt[current.key()] = now
	hub.mutex.Unlock()
	if changed {
		hub.broadcast()
	}
}

// SetUpdatePending records that a new version waits for the chats Ducorin runs to finish.
func (hub *Hub) SetUpdatePending(pending bool) {
	hub.mutex.Lock()
	changed := hub.updatePending != pending
	hub.updatePending = pending
	hub.mutex.Unlock()
	if changed {
		hub.broadcast()
	}
}

// PhoneSetup is the next step to reach Ducorin from a phone, worded for the person setting it up.
type PhoneSetup struct {
	State         string `json:"state"`
	Problem       string `json:"problem,omitempty"`
	PhoneURL      string `json:"phoneUrl,omitempty"`
	PhoneSignedIn bool   `json:"phoneSignedIn"`
}

// SetPhoneSetup records the phone setup state; the page shows the change live.
func (hub *Hub) SetPhoneSetup(setup PhoneSetup) {
	hub.mutex.Lock()
	changed := hub.phoneSetup == nil || *hub.phoneSetup != setup
	hub.phoneSetup = &setup
	hub.mutex.Unlock()
	if changed {
		hub.broadcast()
	}
}

// BusyChats counts the chats Ducorin runs that quitting now would cut off: mid-turn, waiting for an
// answer, or with messages queued to run next. Chats run elsewhere (a terminal, VS Code) don't count.
func (hub *Hub) BusyChats() int {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	count := 0
	for key := range hub.busyKeysLocked() {
		if hub.ducorin[key] {
			count++
		}
	}
	return count
}

// ChatBusy reports whether a chat is mid-turn, waiting for an answer, or has queued messages.
func (hub *Hub) ChatBusy(project, id string) bool {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	return hub.busyKeysLocked()[session{project: project, id: id}.key()]
}

func (hub *Hub) busyKeysLocked() map[string]bool {
	busy := map[string]bool{}
	for _, permission := range hub.permissions {
		busy[permission.Project+"/"+permission.Session] = true
	}
	for key, status := range hub.activity {
		if status != StatusIdle {
			busy[key] = true
		}
	}
	for key, queue := range hub.queues {
		// A paused queue waits for the user, not for a turn; it would not run before the restart either.
		if !queue.Paused && len(queue.Items) > 0 {
			busy[key] = true
		}
	}
	return busy
}

// Snapshot lists held requests (oldest first) and each session's status; a held request makes its
// session "needs you" whatever else happened.
func (hub *Hub) Snapshot() Snapshot {
	now := hub.now()
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	snapshot := Snapshot{
		Permissions:   []Permission{},
		Sessions:      map[string]Status{},
		Ducorin:       map[string]bool{},
		Elsewhere:     map[string]time.Time{},
		Problems:      map[string]string{},
		Runs:          map[string]Run{},
		Queues:        map[string]QueueState{},
		UpdatePending: hub.updatePending,
		PhoneSetup:    hub.phoneSetup,
	}
	held := map[string]bool{}
	for _, permission := range hub.permissions {
		key := permission.Project + "/" + permission.Session
		held[key] = true
		snapshot.Permissions = append(snapshot.Permissions, *permission)
		snapshot.Sessions[key] = StatusNeedsYou
	}
	for key, status := range hub.activity {
		if status != StatusIdle && !hub.ducorin[key] && !held[key] {
			if at, ok := hub.activityAt[key]; ok && now.Sub(at) > externalActivityTimeout {
				delete(hub.activity, key)
				delete(hub.activityAt, key)
				continue
			}
		}
		if !held[key] {
			snapshot.Sessions[key] = status
		}
	}
	for key := range hub.ducorin {
		snapshot.Ducorin[key] = true
	}
	for key, at := range hub.elsewhere {
		if now.Sub(at) > elsewhereMemory {
			delete(hub.elsewhere, key)
			continue
		}
		snapshot.Elsewhere[key] = at
	}
	for key, message := range hub.problems {
		snapshot.Problems[key] = message
	}
	for key, run := range hub.runs {
		snapshot.Runs[key] = run
	}
	for key, queue := range hub.queues {
		items := make([]QueueItem, len(queue.Items))
		copy(items, queue.Items)
		snapshot.Queues[key] = QueueState{Paused: queue.Paused, Items: items}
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

const maxSummaryRunes = 160

func summarizeToolInput(toolName string, toolInput json.RawMessage) string {
	summary := strings.Join(strings.Fields(describeTool(toolName, toolInput)), " ")
	if summary == "" || summary == toolName {
		return ""
	}
	return truncateRunes(summary, maxSummaryRunes)
}

func truncateRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit]) + "…"
}

func finishedBody(lastMessage string) string {
	text := strings.Join(strings.Fields(lastMessage), " ")
	if text == "" {
		return "Done"
	}
	return "Done: " + text
}

func randomID() string {
	bytes := make([]byte, 12)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}
