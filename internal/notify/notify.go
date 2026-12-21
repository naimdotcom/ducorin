package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ducorin/internal/store"
)

// Kind says why a notification is sent; preferences can switch kinds off.
type Kind string

const (
	KindAttention Kind = "attention" // Claude waits for a permission or an answer
	KindFinished  Kind = "finished"  // Claude finished its turn
	KindTest      Kind = "test"
)

type Message struct {
	Kind  Kind   `json:"kind"`
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	// Tag makes a newer notification replace an older one for the same session.
	Tag string `json:"tag"`
	// PermissionID, when set, gives the Mac notification Allow and Deny buttons for that held request.
	PermissionID string `json:"permissionId,omitempty"`
	// Answerable means the request is a plain yes or no, so the phone notification shows Allow and Deny
	// too. Questions and plans need reading in the chat first.
	Answerable bool   `json:"answerable,omitempty"`
	ProjectID  string `json:"projectId,omitempty"`
}

// MacActions handle what is clicked on a Mac notification: Answer for Allow and Deny, Open for the
// notification itself (path is the Message's URL).
type MacActions struct {
	Answer func(permissionID string, allow bool) error
	Open   func(path string)
}

var macActions atomic.Pointer[MacActions]

// HandleMacActions sets what Mac notification clicks do; until then they do nothing.
func HandleMacActions(actions MacActions) {
	macActions.Store(&actions)
}

// macAction names match the action identifiers the Mac notification sends.
const (
	macActionAllow = "allow"
	macActionDeny  = "deny"
	macActionOpen  = "open"
)

func handleMacAction(action, permissionID, path string) {
	actions := macActions.Load()
	if actions == nil {
		return
	}
	switch action {
	case macActionAllow, macActionDeny:
		if err := actions.Answer(permissionID, action == macActionAllow); err != nil {
			log.Printf("answer from mac notification: %v", err)
		}
	case macActionOpen:
		actions.Open(path)
	}
}

type Preferences struct {
	Mac                     bool   `json:"mac"`
	Finished                bool   `json:"finished"`
	AnswerFromPhone         bool   `json:"answerFromPhone"`
	QuietHoursEnabled       bool   `json:"quietHoursEnabled"`
	QuietHoursStart         string `json:"quietHoursStart"`
	QuietHoursEnd           string `json:"quietHoursEnd"`
	QuietHoursAllowNeedsYou bool   `json:"quietHoursAllowNeedsYou"`
}

const (
	settingNotifyMac               = "notify_mac"
	settingNotifyFinished          = "notify_finished"
	settingAnswerFromPhone         = "answer_from_phone"
	settingQuietHoursEnabled       = "notify_quiet_hours_enabled"
	settingQuietHoursStart         = "notify_quiet_hours_start"
	settingQuietHoursEnd           = "notify_quiet_hours_end"
	settingQuietHoursAllowNeedsYou = "notify_quiet_hours_allow_needs_you"
	settingMutedProjects           = "notify_muted_projects"

	defaultQuietHoursStart = "22:00"
	defaultQuietHoursEnd   = "08:00"
	maxRecordedFailures    = 20
)

var ErrInvalidQuietHours = errors.New("quiet hours must use HH:MM format (00:00–23:59)")

// SendFailure records a recent desktop or push notification delivery failure for diagnostics.
type SendFailure struct {
	Time    time.Time `json:"time"`
	Channel string    `json:"channel"`
	Target  string    `json:"target,omitempty"`
	Status  int       `json:"status,omitempty"`
	Error   string    `json:"error"`
}

// Notifier shows notifications on the Mac and pushes them to subscribed phones and browsers.
type Notifier struct {
	store *store.Store
	push  *pusher
	now   func() time.Time

	muteMutex     sync.Mutex
	failuresMutex sync.Mutex
	failures      []SendFailure
}

// New needs validLoginsUsedAfter so only devices that are still signed in get pushes.
func New(database *store.Store, validLoginsUsedAfter func() time.Time) (*Notifier, error) {
	notifier := &Notifier{store: database, now: time.Now}
	push, err := newPusher(database, validLoginsUsedAfter, notifier.recordFailure)
	if err != nil {
		return nil, err
	}
	notifier.push = push
	startMac()
	return notifier, nil
}

// PushResult is the outcome of sending a push notification to one subscribed device.
type PushResult struct {
	Host   string `json:"host"`
	Status int    `json:"status,omitempty"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
}

// SendReport summarizes a synchronous push send across all active subscriptions.
type SendReport struct {
	Total     int          `json:"total"`
	Delivered int          `json:"delivered"`
	Results   []PushResult `json:"results"`
}

// Send delivers in the background, so a slow push service never holds up Claude Code's hook.
func (notifier *Notifier) Send(message Message) {
	preferences := notifier.Preferences()
	if message.Kind == KindFinished && !preferences.Finished {
		return
	}
	if message.Kind != KindTest {
		if message.ProjectID != "" && notifier.IsProjectMuted(message.ProjectID) {
			return
		}
		if IsQuietHours(preferences, notifier.now()) && !(message.Kind == KindAttention && preferences.QuietHoursAllowNeedsYou) {
			return
		}
	}
	go func() {
		if preferences.Mac && macSupported {
			if err := showOnMac(message); err != nil {
				log.Printf("mac notification: %v", err)
				notifier.recordFailure(SendFailure{Channel: "mac", Error: err.Error()})
			}
		}
		notifier.push.sendAll(message)
	}()
}

// SendSync delivers synchronously and returns the per-device push results.
func (notifier *Notifier) SendSync(message Message) SendReport {
	preferences := notifier.Preferences()
	if preferences.Mac && macSupported {
		if err := showOnMac(message); err != nil {
			log.Printf("mac notification: %v", err)
			notifier.recordFailure(SendFailure{Channel: "mac", Error: err.Error()})
		}
	}
	return notifier.push.sendAll(message)
}

// Preferences default to on: someone who connected Claude Code wants to hear from it.
func (notifier *Notifier) Preferences() Preferences {
	readBool := func(key string, fallback bool) bool {
		value, ok, err := notifier.store.Setting(key)
		if err != nil || !ok {
			return fallback
		}
		return value == "true"
	}
	readString := func(key, fallback string) string {
		value, ok, err := notifier.store.Setting(key)
		if err != nil || !ok || value == "" {
			return fallback
		}
		return value
	}
	return Preferences{
		Mac:                     readBool(settingNotifyMac, true),
		Finished:                readBool(settingNotifyFinished, true),
		AnswerFromPhone:         readBool(settingAnswerFromPhone, true),
		QuietHoursEnabled:       readBool(settingQuietHoursEnabled, false),
		QuietHoursStart:         readString(settingQuietHoursStart, defaultQuietHoursStart),
		QuietHoursEnd:           readString(settingQuietHoursEnd, defaultQuietHoursEnd),
		QuietHoursAllowNeedsYou: readBool(settingQuietHoursAllowNeedsYou, true),
	}
}

func (notifier *Notifier) SetPreferences(preferences Preferences) error {
	start := strings.TrimSpace(preferences.QuietHoursStart)
	if start == "" {
		start = defaultQuietHoursStart
	}
	end := strings.TrimSpace(preferences.QuietHoursEnd)
	if end == "" {
		end = defaultQuietHoursEnd
	}
	if _, ok := parseClockMinutes(start); !ok {
		return ErrInvalidQuietHours
	}
	if _, ok := parseClockMinutes(end); !ok {
		return ErrInvalidQuietHours
	}
	return notifier.store.SetSettings(map[string]string{
		settingNotifyMac:               strconv.FormatBool(preferences.Mac),
		settingNotifyFinished:          strconv.FormatBool(preferences.Finished),
		settingAnswerFromPhone:         strconv.FormatBool(preferences.AnswerFromPhone),
		settingQuietHoursEnabled:       strconv.FormatBool(preferences.QuietHoursEnabled),
		settingQuietHoursStart:         start,
		settingQuietHoursEnd:           end,
		settingQuietHoursAllowNeedsYou: strconv.FormatBool(preferences.QuietHoursAllowNeedsYou),
	})
}

// QuietHoursActive reports whether quiet hours are currently silencing notifications.
func (notifier *Notifier) QuietHoursActive() bool {
	return IsQuietHours(notifier.Preferences(), notifier.now())
}

// IsQuietHours reports whether now (in its own local time zone) falls inside the configured quiet window.
func IsQuietHours(preferences Preferences, now time.Time) bool {
	if !preferences.QuietHoursEnabled {
		return false
	}
	start, okStart := parseClockMinutes(preferences.QuietHoursStart)
	end, okEnd := parseClockMinutes(preferences.QuietHoursEnd)
	if !okStart || !okEnd || start == end {
		return false
	}
	minute := now.Hour()*60 + now.Minute()
	if start < end {
		return minute >= start && minute < end
	}
	return minute >= start || minute < end
}

func parseClockMinutes(value string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) != 2 || len(parts[0]) != 2 || len(parts[1]) != 2 {
		return 0, false
	}
	hour, errH := strconv.Atoi(parts[0])
	minute, errM := strconv.Atoi(parts[1])
	if errH != nil || errM != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}

func (notifier *Notifier) MutedProjects() map[string]bool {
	notifier.muteMutex.Lock()
	defer notifier.muteMutex.Unlock()
	return notifier.readMutedLocked()
}

func (notifier *Notifier) IsProjectMuted(projectID string) bool {
	if projectID == "" {
		return false
	}
	return notifier.MutedProjects()[projectID]
}

func (notifier *Notifier) SetProjectMuted(projectID string, muted bool) error {
	if projectID == "" {
		return fmt.Errorf("project id is required")
	}
	notifier.muteMutex.Lock()
	defer notifier.muteMutex.Unlock()

	set := notifier.readMutedLocked()
	if muted {
		set[projectID] = true
	} else {
		delete(set, projectID)
	}
	if len(set) == 0 {
		return notifier.store.DeleteSetting(settingMutedProjects)
	}
	list := make([]string, 0, len(set))
	for id := range set {
		list = append(list, id)
	}
	slices.Sort(list)
	encoded, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return notifier.store.SetSettings(map[string]string{settingMutedProjects: string(encoded)})
}

func (notifier *Notifier) readMutedLocked() map[string]bool {
	raw, ok, err := notifier.store.Setting(settingMutedProjects)
	if err != nil || !ok || raw == "" {
		return map[string]bool{}
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return map[string]bool{}
	}
	set := make(map[string]bool, len(list))
	for _, id := range list {
		if id != "" {
			set[id] = true
		}
	}
	return set
}

func (notifier *Notifier) recordFailure(failure SendFailure) {
	if failure.Time.IsZero() {
		failure.Time = notifier.now()
	}
	notifier.failuresMutex.Lock()
	defer notifier.failuresMutex.Unlock()
	notifier.failures = append(notifier.failures, failure)
	if len(notifier.failures) > maxRecordedFailures {
		notifier.failures = notifier.failures[len(notifier.failures)-maxRecordedFailures:]
	}
}

func (notifier *Notifier) RecentFailures() []SendFailure {
	notifier.failuresMutex.Lock()
	defer notifier.failuresMutex.Unlock()
	out := make([]SendFailure, len(notifier.failures))
	for i := range notifier.failures {
		out[i] = notifier.failures[len(notifier.failures)-1-i]
	}
	return out
}

func (notifier *Notifier) ActiveSubscriptionCount() (int, error) {
	subscriptions, err := notifier.store.ActivePushSubscriptions(notifier.push.validLoginsUsedAfter())
	if err != nil {
		return 0, err
	}
	return len(subscriptions), nil
}

func (notifier *Notifier) PublicKey() string {
	return notifier.push.publicKey
}

func (notifier *Notifier) Subscribe(subscription store.PushSubscription, loginSessionID *int64) (bool, error) {
	if err := checkEndpoint(subscription.Endpoint); err != nil {
		return false, err
	}
	return notifier.store.SavePushSubscription(subscription, loginSessionID, time.Now())
}

func (notifier *Notifier) Unsubscribe(endpoint string) error {
	return notifier.store.DeletePushSubscription(endpoint)
}

func MacSupported() bool {
	return macSupported
}
