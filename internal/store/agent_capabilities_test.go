package store

import (
	"testing"
	"time"
)

func TestAgentCapabilitiesRoundTrip(t *testing.T) {
	database := openTestStore(t)
	if _, _, ok, err := database.AgentCapabilities("antigravity", "/work/app"); err != nil || ok {
		t.Fatalf("empty store: ok=%v err=%v", ok, err)
	}
	first := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	if err := database.SaveAgentCapabilities("antigravity", "/work/app", []byte(`{"models":[]}`), first); err != nil {
		t.Fatal(err)
	}
	later := first.Add(time.Hour)
	if err := database.SaveAgentCapabilities("antigravity", "/work/app", []byte(`{"models":[{"value":"pro"}]}`), later); err != nil {
		t.Fatal(err)
	}
	encoded, fetchedAt, ok, err := database.AgentCapabilities("antigravity", "/work/app")
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if string(encoded) != `{"models":[{"value":"pro"}]}` || !fetchedAt.Equal(later) {
		t.Errorf("got %s at %v", encoded, fetchedAt)
	}
	if _, _, ok, _ := database.AgentCapabilities("claude", "/work/app"); ok {
		t.Errorf("another agent's row was returned")
	}
}
