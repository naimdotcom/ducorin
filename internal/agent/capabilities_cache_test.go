package agent

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func modelsNamed(names ...string) Capabilities {
	capabilities := Capabilities{Commands: []Command{}, Models: []Model{}}
	for _, name := range names {
		capabilities.Models = append(capabilities.Models, Model{Value: name})
	}
	return capabilities
}

func TestCapabilitiesAskedOnceThenSaved(t *testing.T) {
	cache := NewCapabilitiesCache(nil)
	var asked atomic.Int32
	ask := func() (Capabilities, error) {
		asked.Add(1)
		return modelsNamed("pro"), nil
	}
	for range 3 {
		got, err := cache.Get("antigravity", "/work", time.Hour, ask)
		if err != nil || len(got.Models) != 1 || got.Models[0].Value != "pro" {
			t.Fatalf("got %+v, %v", got, err)
		}
	}
	if asked.Load() != 1 {
		t.Errorf("asked %d times, want 1", asked.Load())
	}
}

func TestCapabilitiesSavedListShownWhileRefreshing(t *testing.T) {
	cache := NewCapabilitiesCache(nil)
	cache.store.SaveAgentCapabilities("antigravity", "/work", []byte(`{"commands":[],"models":[{"value":"old"}]}`), time.Now().Add(-2*time.Hour))
	changed, stop := cache.Subscribe()
	defer stop()

	release := make(chan struct{})
	got, err := cache.Get("antigravity", "/work", time.Hour, func() (Capabilities, error) {
		<-release
		return modelsNamed("new"), nil
	})
	if err != nil || got.Models[0].Value != "old" {
		t.Fatalf("got %+v, %v; want the saved list at once", got, err)
	}
	close(release)
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("no signal after the refresh changed the list")
	}
	got, _ = cache.Get("antigravity", "/work", time.Hour, func() (Capabilities, error) {
		t.Error("asked again although the list is fresh")
		return Capabilities{}, nil
	})
	if got.Models[0].Value != "new" {
		t.Errorf("got %+v after refresh", got)
	}
}

func TestCapabilitiesOneQuestionForManyCallers(t *testing.T) {
	cache := NewCapabilitiesCache(nil)
	var asked atomic.Int32
	release := make(chan struct{})
	ask := func() (Capabilities, error) {
		asked.Add(1)
		<-release
		return modelsNamed("pro"), nil
	}
	var waiting sync.WaitGroup
	for range 5 {
		waiting.Go(func() {
			if _, err := cache.Get("claude", "/work", time.Hour, ask); err != nil {
				t.Error(err)
			}
		})
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	waiting.Wait()
	if asked.Load() != 1 {
		t.Errorf("asked %d times, want 1", asked.Load())
	}
}

func TestCapabilitiesFoldersDoNotWaitForEachOther(t *testing.T) {
	cache := NewCapabilitiesCache(nil)
	stuck := make(chan struct{})
	defer close(stuck)
	go cache.Get("antigravity", "/slow", time.Hour, func() (Capabilities, error) {
		<-stuck
		return Capabilities{}, nil
	})
	done := make(chan struct{})
	go func() {
		cache.Get("antigravity", "/fast", time.Hour, func() (Capabilities, error) { return modelsNamed("pro"), nil })
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("a slow folder held up another folder")
	}
}

func TestCapabilitiesFailedRefreshWaitsBeforeRetrying(t *testing.T) {
	cache := NewCapabilitiesCache(nil)
	cache.store.SaveAgentCapabilities("antigravity", "/work", []byte(`{"commands":[],"models":[]}`), time.Now().Add(-2*time.Hour))
	var asked atomic.Int32
	failed := make(chan struct{}, 1)
	ask := func() (Capabilities, error) {
		asked.Add(1)
		failed <- struct{}{}
		return Capabilities{}, errors.New("not logged in")
	}
	if _, err := cache.Get("antigravity", "/work", time.Hour, ask); err != nil {
		t.Fatal(err)
	}
	<-failed
	for !cache.waitingToRetry("antigravity", "/work") {
		time.Sleep(time.Millisecond)
	}
	if _, err := cache.Get("antigravity", "/work", time.Hour, ask); err != nil {
		t.Fatal(err)
	}
	if asked.Load() != 1 {
		t.Errorf("asked %d times, want 1 (retry should wait)", asked.Load())
	}
}

func (cache *CapabilitiesCache) waitingToRetry(agentID, folder string) bool {
	return !cache.mayRetry(agentID, folder)
}
