package notify

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"tether/internal/store"
)

const (
	settingVAPIDPublicKey  = "vapid_public_key"
	settingVAPIDPrivateKey = "vapid_private_key"
	// Push services want a contact in the signed header; this one deliberately names no person.
	vapidSubscriber = "mailto:notifications@tether.invalid"
	pushTimeout     = 15 * time.Second
	// A notification that could not be delivered within an hour (phone off) is out of date; drop it.
	pushTimeToLive = 3600
	maxBodyLength  = 300
)

// Browsers hand out push addresses at these services. Accepting only them stops a signed-in device
// from making this Mac send requests to arbitrary addresses (for example inside the home network).
var pushServiceHosts = []string{
	"fcm.googleapis.com",
	"push.services.mozilla.com",
	"notify.windows.com",
	"push.apple.com",
}

var ErrBadEndpoint = errors.New("push address is not from a known push service")

func checkEndpoint(endpoint string) error {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme != "https" || parsed.Port() != "" || parsed.User != nil {
		return ErrBadEndpoint
	}
	host := parsed.Hostname()
	for _, allowed := range pushServiceHosts {
		if host == allowed || strings.HasSuffix(host, "."+allowed) {
			return nil
		}
	}
	return ErrBadEndpoint
}

// pusher sends Web Push messages. The payload is encrypted for each browser (RFC 8291), so the push
// service (Google for Android Chrome) only passes it on and cannot read it.
type pusher struct {
	store                *store.Store
	validLoginsUsedAfter func() time.Time
	publicKey            string
	privateKey           string
	client               *http.Client
}

// The key pair identifies this Mac to push services. It is created once and kept in the database:
// someone who could read it could at most send notifications to these same devices.
func newPusher(database *store.Store, validLoginsUsedAfter func() time.Time) (*pusher, error) {
	publicKey, hasPublic, err := database.Setting(settingVAPIDPublicKey)
	if err != nil {
		return nil, err
	}
	privateKey, hasPrivate, err := database.Setting(settingVAPIDPrivateKey)
	if err != nil {
		return nil, err
	}
	if !hasPublic || !hasPrivate {
		privateKey, publicKey, err = webpush.GenerateVAPIDKeys()
		if err != nil {
			return nil, err
		}
		if err := database.SetSettings(map[string]string{settingVAPIDPublicKey: publicKey, settingVAPIDPrivateKey: privateKey}); err != nil {
			return nil, err
		}
	}
	return &pusher{
		store:                database,
		validLoginsUsedAfter: validLoginsUsedAfter,
		publicKey:            publicKey,
		privateKey:           privateKey,
		client:               &http.Client{Timeout: pushTimeout},
	}, nil
}

func (push *pusher) sendAll(message Message) {
	subscriptions, err := push.store.ActivePushSubscriptions(push.validLoginsUsedAfter())
	if err != nil {
		log.Printf("read push subscriptions: %v", err)
		return
	}
	if len([]rune(message.Body)) > maxBodyLength {
		message.Body = string([]rune(message.Body)[:maxBodyLength]) + "…"
	}
	payload, err := json.Marshal(message)
	if err != nil {
		return
	}
	urgency := webpush.UrgencyNormal
	if message.Kind != KindFinished {
		urgency = webpush.UrgencyHigh // delivered at once even when the phone is dozing
	}
	var group sync.WaitGroup
	for _, subscription := range subscriptions {
		group.Add(1)
		go func() {
			defer group.Done()
			push.send(payload, subscription, urgency)
		}()
	}
	group.Wait()
}

func (push *pusher) send(payload []byte, subscription store.PushSubscription, urgency webpush.Urgency) {
	ctx, cancel := context.WithTimeout(context.Background(), pushTimeout)
	defer cancel()
	response, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: subscription.Endpoint,
		Keys:     webpush.Keys{P256dh: subscription.P256dh, Auth: subscription.Auth},
	}, &webpush.Options{
		HTTPClient:      push.client,
		Subscriber:      vapidSubscriber,
		TTL:             pushTimeToLive,
		Urgency:         urgency,
		VAPIDPublicKey:  push.publicKey,
		VAPIDPrivateKey: push.privateKey,
	})
	if err != nil {
		log.Printf("push to %s: %v", hostOf(subscription.Endpoint), err)
		return
	}
	response.Body.Close()
	switch {
	case response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone:
		// The browser dropped this subscription (app uninstalled, permission revoked).
		if err := push.store.DeletePushSubscription(subscription.Endpoint); err != nil {
			log.Printf("delete push subscription: %v", err)
		}
	case response.StatusCode >= 300:
		log.Printf("push to %s: status %d", hostOf(subscription.Endpoint), response.StatusCode)
	}
}

// Endpoints carry a per-device token; logs get only the service name.
func hostOf(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "push service"
	}
	return parsed.Hostname()
}
