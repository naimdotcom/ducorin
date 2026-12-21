package server

import (
	"errors"
	"net/http"

	"ducorin/internal/auth"
	"ducorin/internal/network"
	"ducorin/internal/notify"
	"ducorin/internal/store"
)

type notifyAPI struct {
	notifier     *notify.Notifier
	auth         *auth.Auth
	certificates *network.Certificates
}

func (api *notifyAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/notifications", api.handleStatus)
	mux.HandleFunc("PUT /api/notifications", api.handleSetPreferences)
	mux.HandleFunc("POST /api/push/subscribe", api.handleSubscribe)
	mux.HandleFunc("POST /api/push/unsubscribe", api.handleUnsubscribe)
	mux.HandleFunc("POST /api/push/test", api.handleTest)
}

type notificationStatus struct {
	Preferences  notify.Preferences `json:"preferences"`
	PublicKey    string             `json:"publicKey"`
	MacSupported bool               `json:"macSupported"`
	// TailscaleHTTPS says whether phones can get notifications at all; Problem says why not.
	TailscaleHTTPS bool   `json:"tailscaleHttps"`
	HTTPSAddress   string `json:"httpsAddress,omitempty"`
	Problem        string `json:"problem,omitempty"`
}

func (api *notifyAPI) handleStatus(writer http.ResponseWriter, request *http.Request) {
	var domain string
	if api.certificates != nil {
		domain = api.certificates.Domain()
	}
	status := notificationStatus{
		Preferences:    api.notifier.Preferences(),
		PublicKey:      api.notifier.PublicKey(),
		MacSupported:   notify.MacSupported(),
		TailscaleHTTPS: domain != "",
	}
	if domain == "" && api.certificates != nil {
		status.Problem = api.certificates.Problem()
	}
	writeJSON(writer, request, status)
}

func (api *notifyAPI) handleSetPreferences(writer http.ResponseWriter, request *http.Request) {
	var preferences notify.Preferences
	if !readJSON(writer, request, &preferences, 1024) {
		return
	}
	if err := api.notifier.SetPreferences(preferences); err != nil {
		if errors.Is(err, notify.ErrInvalidQuietHours) {
			writeMessage(writer, http.StatusBadRequest, err.Error())
			return
		}
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, preferences)
}

type subscriptionBody struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func (api *notifyAPI) handleSubscribe(writer http.ResponseWriter, request *http.Request) {
	var body subscriptionBody
	if !readJSON(writer, request, &body, 8*1024) {
		return
	}
	if body.Keys.P256dh == "" || body.Keys.Auth == "" {
		writeMessage(writer, http.StatusBadRequest, "subscription keys missing")
		return
	}
	// A phone's subscription belongs to its login, so signing the phone out also stops its notifications.
	var loginSessionID *int64
	if id, ok := api.auth.LoginSessionID(request); ok {
		loginSessionID = &id
	}
	subscription := store.PushSubscription{Endpoint: body.Endpoint, P256dh: body.Keys.P256dh, Auth: body.Keys.Auth}
	expired, err := api.notifier.Subscribe(subscription, loginSessionID)
	if err != nil {
		if errors.Is(err, notify.ErrBadEndpoint) {
			writeMessage(writer, http.StatusBadRequest, err.Error())
			return
		}
		writeAPIError(writer, err)
		return
	}
	if expired {
		writeJSON(writer, request, map[string]bool{"expired": true})
		return
	}
	writeJSON(writer, request, map[string]bool{"ok": true})
}

func (api *notifyAPI) handleUnsubscribe(writer http.ResponseWriter, request *http.Request) {
	var body subscriptionBody
	if !readJSON(writer, request, &body, 8*1024) {
		return
	}
	if err := api.notifier.Unsubscribe(body.Endpoint); err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, map[string]bool{"ok": true})
}

func (api *notifyAPI) handleTest(writer http.ResponseWriter, request *http.Request) {
	report := api.notifier.SendSync(notify.Message{
		Kind:  notify.KindTest,
		Title: "Ducorin",
		Body:  "Notifications work. You'll hear this when an agent needs you.",
		URL:   "/settings",
		Tag:   "test",
	})
	writeJSON(writer, request, report)
}
