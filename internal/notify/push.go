package notify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"ducorin/internal/store"
)

const (
	settingVAPIDPublicKey  = "vapid_public_key"
	settingVAPIDPrivateKey = "vapid_private_key"
	// webpush-go v1.4.0 prepends "mailto:" to Subscriber itself; including it here doubles the scheme.
	vapidSubscriber = "notifications@ducorin.invalid"
	pushTimeout     = 15 * time.Second
	// A notification that could not be delivered within an hour (phone off) is out of date; drop it.
	pushTimeToLive = 3600
	maxBodyLength  = 300
	maxErrorBody   = 512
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
	onFailure            func(SendFailure)
	publicKey            string
	privateKey           string
	client               *http.Client
}

// The key pair identifies this Mac to push services. It is created once and kept in the database:
// someone who could read it could at most send notifications to these same devices.
func newPusher(database *store.Store, validLoginsUsedAfter func() time.Time, onFailure func(SendFailure)) (*pusher, error) {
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
		onFailure:            onFailure,
		publicKey:            publicKey,
		privateKey:           privateKey,
		client:               &http.Client{Timeout: pushTimeout},
	}, nil
}

func (push *pusher) sendAll(message Message) SendReport {
	subscriptions, err := push.store.ActivePushSubscriptions(push.validLoginsUsedAfter())
	if err != nil {
		log.Printf("read push subscriptions: %v", err)
		return SendReport{Results: []PushResult{{Error: err.Error()}}}
	}
	if len([]rune(message.Body)) > maxBodyLength {
		message.Body = string([]rune(message.Body)[:maxBodyLength]) + "…"
	}
	payload, err := json.Marshal(message)
	if err != nil {
		return SendReport{Results: []PushResult{{Error: err.Error()}}}
	}
	results := make([]PushResult, len(subscriptions))
	var group sync.WaitGroup
	for index, subscription := range subscriptions {
		group.Add(1)
		go func() {
			defer group.Done()
			results[index] = push.send(payload, subscription, webpush.UrgencyHigh)
		}()
	}
	group.Wait()
	delivered := 0
	for _, result := range results {
		if result.OK {
			delivered++
		}
	}
	return SendReport{Total: len(subscriptions), Delivered: delivered, Results: results}
}

func (push *pusher) send(payload []byte, subscription store.PushSubscription, urgency webpush.Urgency) PushResult {
	host := hostOf(subscription.Endpoint)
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
		log.Printf("push to %s: %v", host, err)
		push.recordFailure(host, 0, err.Error())
		return PushResult{Host: host, Error: err.Error()}
	}
	bodyBytes, _ := io.ReadAll(io.LimitReader(response.Body, maxErrorBody))
	response.Body.Close()
	bodyText := strings.TrimSpace(string(bodyBytes))
	switch {
	case response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone:
		log.Printf("push to %s: status %d (%s); expiring subscription", host, response.StatusCode, bodyText)
		// The browser or push service dropped this subscription; remember it is dead so the client replaces it.
		if err := push.store.ExpirePushSubscription(subscription.Endpoint, time.Now()); err != nil {
			log.Printf("expire push subscription: %v", err)
		}
		push.recordFailure(host, response.StatusCode, bodyText)
		return PushResult{Host: host, Status: response.StatusCode, Error: bodyText}
	case response.StatusCode >= 300:
		log.Printf("push to %s: status %d: %s", host, response.StatusCode, bodyText)
		push.recordFailure(host, response.StatusCode, bodyText)
		return PushResult{Host: host, Status: response.StatusCode, Error: bodyText}
	default:
		log.Printf("push to %s: status %d", host, response.StatusCode)
		return PushResult{Host: host, Status: response.StatusCode, OK: true}
	}
}

func (push *pusher) recordFailure(host string, status int, errText string) {
	if push.onFailure == nil {
		return
	}
	if errText == "" && status != 0 {
		errText = http.StatusText(status)
	}
	push.onFailure(SendFailure{
		Channel: "push",
		Target:  host,
		Status:  status,
		Error:   errText,
	})
}

// Endpoints carry a per-device token; logs get only the service name.
func hostOf(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "push service"
	}
	return parsed.Hostname()
}
