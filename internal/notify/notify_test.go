package notify

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"ducorin/internal/store"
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

	pusher, err := newPusher(database, func() time.Time { return now.Add(-time.Hour) }, nil)
	if err != nil {
		t.Fatal(err)
	}
	pusher.client = pushServer.Client()

	result := pusher.send([]byte(`{"title":"Ducorin"}`), sub, webpush.UrgencyHigh)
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

func TestIsQuietHours(t *testing.T) {
	at := func(hour, minute int) time.Time {
		return time.Date(2026, 12, 16, hour, minute, 0, 0, time.Local)
	}
	cases := []struct {
		name  string
		prefs Preferences
		now   time.Time
		want  bool
	}{
		{
			name:  "disabled",
			prefs: Preferences{QuietHoursEnabled: false, QuietHoursStart: "22:00", QuietHoursEnd: "08:00"},
			now:   at(23, 0),
			want:  false,
		},
		{
			name:  "same day inside",
			prefs: Preferences{QuietHoursEnabled: true, QuietHoursStart: "09:00", QuietHoursEnd: "17:00"},
			now:   at(12, 30),
			want:  true,
		},
		{
			name:  "same day at start",
			prefs: Preferences{QuietHoursEnabled: true, QuietHoursStart: "09:00", QuietHoursEnd: "17:00"},
			now:   at(9, 0),
			want:  true,
		},
		{
			name:  "same day at end",
			prefs: Preferences{QuietHoursEnabled: true, QuietHoursStart: "09:00", QuietHoursEnd: "17:00"},
			now:   at(17, 0),
			want:  false,
		},
		{
			name:  "cross midnight before midnight",
			prefs: Preferences{QuietHoursEnabled: true, QuietHoursStart: "22:00", QuietHoursEnd: "08:00"},
			now:   at(23, 15),
			want:  true,
		},
		{
			name:  "cross midnight after midnight",
			prefs: Preferences{QuietHoursEnabled: true, QuietHoursStart: "22:00", QuietHoursEnd: "08:00"},
			now:   at(3, 0),
			want:  true,
		},
		{
			name:  "cross midnight outside",
			prefs: Preferences{QuietHoursEnabled: true, QuietHoursStart: "22:00", QuietHoursEnd: "08:00"},
			now:   at(21, 59),
			want:  false,
		},
		{
			name:  "equal start and end",
			prefs: Preferences{QuietHoursEnabled: true, QuietHoursStart: "22:00", QuietHoursEnd: "22:00"},
			now:   at(22, 0),
			want:  false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsQuietHours(tc.prefs, tc.now); got != tc.want {
				t.Fatalf("IsQuietHours() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPreferencesQuietHoursAndMute(t *testing.T) {
	database, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	notifier, err := New(database, time.Now)
	if err != nil {
		t.Fatal(err)
	}

	defaults := notifier.Preferences()
	if defaults.QuietHoursEnabled || defaults.QuietHoursStart != "22:00" || defaults.QuietHoursEnd != "08:00" || !defaults.QuietHoursAllowNeedsYou {
		t.Fatalf("unexpected defaults: %+v", defaults)
	}

	updated := Preferences{
		Mac:                     true,
		Finished:                true,
		AnswerFromPhone:         true,
		QuietHoursEnabled:       true,
		QuietHoursStart:         "23:30",
		QuietHoursEnd:           "07:15",
		QuietHoursAllowNeedsYou: false,
	}
	if err := notifier.SetPreferences(updated); err != nil {
		t.Fatalf("SetPreferences: %v", err)
	}
	if got := notifier.Preferences(); got != updated {
		t.Fatalf("Preferences() = %+v, want %+v", got, updated)
	}

	bad := updated
	bad.QuietHoursStart = "25:00"
	if err := notifier.SetPreferences(bad); !errors.Is(err, ErrInvalidQuietHours) {
		t.Fatalf("SetPreferences(bad) = %v, want ErrInvalidQuietHours", err)
	}

	if err := notifier.SetProjectMuted("proj-a", true); err != nil {
		t.Fatal(err)
	}
	if !notifier.IsProjectMuted("proj-a") || notifier.IsProjectMuted("proj-b") {
		t.Fatalf("muted = %v", notifier.MutedProjects())
	}
	if err := notifier.SetProjectMuted("proj-a", false); err != nil {
		t.Fatal(err)
	}
	if notifier.IsProjectMuted("proj-a") {
		t.Fatalf("proj-a still muted after unmute")
	}
}

func TestRecentFailuresRingBuffer(t *testing.T) {
	database, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	notifier, err := New(database, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxRecordedFailures+5; i++ {
		notifier.recordFailure(SendFailure{Channel: "push", Error: fmt.Sprintf("err-%d", i)})
	}
	failures := notifier.RecentFailures()
	if len(failures) != maxRecordedFailures {
		t.Fatalf("len(RecentFailures) = %d, want %d", len(failures), maxRecordedFailures)
	}
	wantLatest := fmt.Sprintf("err-%d", maxRecordedFailures+4)
	if failures[0].Error != wantLatest {
		t.Fatalf("latest failure = %q, want %q", failures[0].Error, wantLatest)
	}
}
