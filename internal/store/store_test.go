package store

import (
	"path/filepath"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	database, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func TestPushSubscriptionExpiration(t *testing.T) {
	database := openTestStore(t)
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	dead := PushSubscription{
		Endpoint: "https://fcm.googleapis.com/fcm/send/dead",
		P256dh:   "key1",
		Auth:     "auth1",
	}

	expired, err := database.SavePushSubscription(dead, nil, now)
	if err != nil || expired {
		t.Fatalf("initial save: expired=%v err=%v", expired, err)
	}
	active, err := database.ActivePushSubscriptions(now.Add(-time.Hour))
	if err != nil || len(active) != 1 {
		t.Fatalf("active before expire: len=%d err=%v", len(active), err)
	}

	if err := database.ExpirePushSubscription(dead.Endpoint, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	active, err = database.ActivePushSubscriptions(now.Add(-time.Hour))
	if err != nil || len(active) != 0 {
		t.Fatalf("active after expire: len=%d err=%v", len(active), err)
	}

	// Re-posting the same dead endpoint reports expired and does not resurrect it.
	expired, err = database.SavePushSubscription(dead, nil, now.Add(2*time.Minute))
	if err != nil || !expired {
		t.Fatalf("re-save dead endpoint: expired=%v err=%v", expired, err)
	}
	active, err = database.ActivePushSubscriptions(now.Add(-time.Hour))
	if err != nil || len(active) != 0 {
		t.Fatalf("active after re-save: len=%d err=%v", len(active), err)
	}

	// A fresh endpoint is accepted and active.
	fresh := PushSubscription{
		Endpoint: "https://fcm.googleapis.com/fcm/send/fresh",
		P256dh:   "key2",
		Auth:     "auth2",
	}
	expired, err = database.SavePushSubscription(fresh, nil, now.Add(3*time.Minute))
	if err != nil || expired {
		t.Fatalf("save fresh endpoint: expired=%v err=%v", expired, err)
	}
	active, err = database.ActivePushSubscriptions(now.Add(-time.Hour))
	if err != nil || len(active) != 1 || active[0].Endpoint != fresh.Endpoint {
		t.Fatalf("active with fresh endpoint: %+v err=%v", active, err)
	}
}
