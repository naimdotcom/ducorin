package notify

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"tether/internal/store"
)

func TestCheckEndpoint(t *testing.T) {
	allowed := []string{
		"https://fcm.googleapis.com/fcm/send/abc",
		"https://updates.push.services.mozilla.com/wpush/v2/abc",
		"https://web.push.apple.com/abc",
		"https://wns2-par02p.notify.windows.com/w/?token=abc",
	}
	for _, endpoint := range allowed {
		if err := checkEndpoint(endpoint); err != nil {
			t.Errorf("%s refused: %v", endpoint, err)
		}
	}
	refused := []string{
		"http://fcm.googleapis.com/fcm/send/abc",
		"https://fcm.googleapis.com:8443/x",
		"https://evilfcm.googleapis.com.attacker.net/x",
		"https://notfcm.googleapis.com.evil/x",
		"https://192.168.1.1/x",
		"https://user@fcm.googleapis.com/x",
		"file:///etc/passwd",
		"",
	}
	for _, endpoint := range refused {
		if checkEndpoint(endpoint) == nil {
			t.Errorf("%s accepted", endpoint)
		}
	}
}

func TestGoneResponseExpiresPushSubscription(t *testing.T) {
	database, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	pushServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusGone)
	}))
	defer pushServer.Close()

	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authSecret := make([]byte, 16)
	if _, err := rand.Read(authSecret); err != nil {
		t.Fatal(err)
	}
	sub := store.PushSubscription{
		Endpoint: pushServer.URL + "/send/dead",
		P256dh:   base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(authSecret),
	}
	now := time.Now()
	if expired, err := database.SavePushSubscription(sub, nil, now); err != nil || expired {
		t.Fatalf("save: expired=%v err=%v", expired, err)
	}

	pusher, err := newPusher(database, func() time.Time { return now.Add(-time.Hour) })
	if err != nil {
		t.Fatal(err)
	}
	pusher.client = pushServer.Client()

	result := pusher.send([]byte(`{"title":"Tether"}`), sub, webpush.UrgencyHigh)
	if result.OK || result.Status != http.StatusGone {
		t.Fatalf("send result = %+v, want status 410 and OK=false", result)
	}

	active, err := database.ActivePushSubscriptions(now.Add(-time.Hour))
	if err != nil || len(active) != 0 {
		t.Fatalf("active after 410: len=%d err=%v", len(active), err)
	}
	if expired, err := database.SavePushSubscription(sub, nil, now); err != nil || !expired {
		t.Fatalf("re-save expired endpoint: expired=%v err=%v", expired, err)
	}
}
