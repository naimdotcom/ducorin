package notify

import (
	"log"
	"strconv"
	"sync/atomic"
	"time"

	"tether/internal/store"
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
	Mac             bool `json:"mac"`
	Finished        bool `json:"finished"`
	AnswerFromPhone bool `json:"answerFromPhone"`
}

const (
	settingNotifyMac       = "notify_mac"
	settingNotifyFinished  = "notify_finished"
	settingAnswerFromPhone = "answer_from_phone"
)

// Notifier shows notifications on the Mac and pushes them to subscribed phones and browsers.
type Notifier struct {
	store *store.Store
	push  *pusher
}

// New needs validLoginsUsedAfter so only devices that are still signed in get pushes.
func New(database *store.Store, validLoginsUsedAfter func() time.Time) (*Notifier, error) {
	push, err := newPusher(database, validLoginsUsedAfter)
	if err != nil {
		return nil, err
	}
	startMac()
	return &Notifier{store: database, push: push}, nil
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
	go func() {
		if preferences.Mac && macSupported {
			if err := showOnMac(message); err != nil {
				log.Printf("mac notification: %v", err)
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
		}
	}
	return notifier.push.sendAll(message)
}

// Preferences default to on: someone who connected Claude Code wants to hear from it.
func (notifier *Notifier) Preferences() Preferences {
	read := func(key string) bool {
		value, ok, err := notifier.store.Setting(key)
		if err != nil || !ok {
			return true
		}
		return value == "true"
	}
	return Preferences{
		Mac:             read(settingNotifyMac),
		Finished:        read(settingNotifyFinished),
		AnswerFromPhone: read(settingAnswerFromPhone),
	}
}

func (notifier *Notifier) SetPreferences(preferences Preferences) error {
	return notifier.store.SetSettings(map[string]string{
		settingNotifyMac:       strconv.FormatBool(preferences.Mac),
		settingNotifyFinished:  strconv.FormatBool(preferences.Finished),
		settingAnswerFromPhone: strconv.FormatBool(preferences.AnswerFromPhone),
	})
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
