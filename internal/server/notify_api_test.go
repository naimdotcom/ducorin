package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ducorin/internal/auth"
	"ducorin/internal/network"
	"ducorin/internal/notify"
	"ducorin/internal/store"
)

type memorySecrets struct{ secret string }

func (secrets *memorySecrets) Load() (string, error)    { return secrets.secret, nil }
func (secrets *memorySecrets) Save(secret string) error { secrets.secret = secret; return nil }

func TestSubscribeAnswersExpiredForDeadEndpoint(t *testing.T) {
	dir := t.TempDir()
	database, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	authenticator, err := auth.New(database, &memorySecrets{})
	if err != nil {
		t.Fatal(err)
	}
	notifier, err := notify.New(database, authenticator.ValidLoginsUsedAfter)
	if err != nil {
		t.Fatal(err)
	}
	api := &notifyAPI{
		notifier:     notifier,
		auth:         authenticator,
		certificates: network.NewCertificates(dir),
	}

	body := `{"endpoint":"https://fcm.googleapis.com/fcm/send/sub-1","keys":{"p256dh":"p256","auth":"auth"}}`
	post := func(payload string) map[string]bool {
		t.Helper()
		request := httptest.NewRequest("POST", "/api/push/subscribe", strings.NewReader(payload))
		recorder := httptest.NewRecorder()
		api.handleSubscribe(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
		}
		var resp map[string]bool
		if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp
	}

	if resp := post(body); !resp["ok"] || resp["expired"] {
		t.Fatalf("first subscribe = %v, want ok=true", resp)
	}
	if err := database.ExpirePushSubscription("https://fcm.googleapis.com/fcm/send/sub-1", time.Now()); err != nil {
		t.Fatal(err)
	}
	if resp := post(body); !resp["expired"] || resp["ok"] {
		t.Fatalf("dead subscribe = %v, want expired=true", resp)
	}

	freshBody := `{"endpoint":"https://fcm.googleapis.com/fcm/send/sub-2","keys":{"p256dh":"p256-2","auth":"auth-2"}}`
	if resp := post(freshBody); !resp["ok"] || resp["expired"] {
		t.Fatalf("fresh subscribe = %v, want ok=true", resp)
	}
}
