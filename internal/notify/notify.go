package notify

import (
	"log"
	"strconv"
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
	return &Notifier{store: database, push: push}, nil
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

func (notifier *Notifier) Subscribe(subscription store.PushSubscription, loginSessionID *int64) error {
	if err := checkEndpoint(subscription.Endpoint); err != nil {
		return err
	}
	return notifier.store.SavePushSubscription(subscription, loginSessionID, time.Now())
}

func (notifier *Notifier) Unsubscribe(endpoint string) error {
	return notifier.store.DeletePushSubscription(endpoint)
}

func MacSupported() bool {
	return macSupported
}
