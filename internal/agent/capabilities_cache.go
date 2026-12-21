package agent

import (
	"bytes"
	"encoding/json"
	"log"
	"sync"
	"time"
)

// After a failed refresh, wait this long before starting the agent again for the same folder.
const capabilitiesRetryDelay = 5 * time.Minute

// CapabilitiesStore keeps what agents offered on disk, so the list survives a restart of Ducorin.
type CapabilitiesStore interface {
	AgentCapabilities(agentID, folder string) ([]byte, time.Time, bool, error)
	SaveAgentCapabilities(agentID, folder string, encoded []byte, fetchedAt time.Time) error
}

// CapabilitiesCache answers from the saved list at once and asks the agent again in the background
// when that list is old. Only one question per agent and folder runs at a time.
type CapabilitiesCache struct {
	store CapabilitiesStore

	mutex       sync.Mutex
	running     map[string]*capabilitiesCall
	retryAfter  map[string]time.Time
	subscribers map[chan struct{}]struct{}
}

type capabilitiesCall struct {
	done         chan struct{}
	capabilities Capabilities
	err          error
}

// NewCapabilitiesCache saves to store; with nil it keeps the lists in memory only.
func NewCapabilitiesCache(store CapabilitiesStore) *CapabilitiesCache {
	if store == nil {
		store = &memoryCapabilities{saved: map[string]savedCapabilities{}}
	}
	return &CapabilitiesCache{
		store:       store,
		running:     map[string]*capabilitiesCall{},
		retryAfter:  map[string]time.Time{},
		subscribers: map[chan struct{}]struct{}{},
	}
}

// Get returns what agentID offers in folder. ask starts the agent and is called only when nothing is
// saved (the caller waits) or the saved list is older than lifetime (in the background).
func (cache *CapabilitiesCache) Get(agentID, folder string, lifetime time.Duration, ask func() (Capabilities, error)) (Capabilities, error) {
	encoded, fetchedAt, ok, err := cache.store.AgentCapabilities(agentID, folder)
	if err != nil {
		log.Printf("read saved capabilities of %s: %v", agentID, err)
	}
	var saved Capabilities
	if ok && json.Unmarshal(encoded, &saved) == nil {
		if time.Since(fetchedAt) >= lifetime && cache.mayRetry(agentID, folder) {
			go cache.ask(agentID, folder, ask, encoded)
		}
		return saved, nil
	}
	return cache.ask(agentID, folder, ask, nil)
}

// Subscribe signals each time a background refresh saved a list that differs from the one shown before.
func (cache *CapabilitiesCache) Subscribe() (<-chan struct{}, func()) {
	signal := make(chan struct{}, 1)
	cache.mutex.Lock()
	cache.subscribers[signal] = struct{}{}
	cache.mutex.Unlock()
	return signal, func() {
		cache.mutex.Lock()
		delete(cache.subscribers, signal)
		cache.mutex.Unlock()
	}
}

func (cache *CapabilitiesCache) mayRetry(agentID, folder string) bool {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	return time.Now().After(cache.retryAfter[agentID+"\x00"+folder])
}

// ask runs one question per agent and folder; a second caller waits for the first one's answer.
// previous is the saved JSON shown until now, or nil when nothing was saved.
func (cache *CapabilitiesCache) ask(agentID, folder string, ask func() (Capabilities, error), previous []byte) (Capabilities, error) {
	key := agentID + "\x00" + folder
	cache.mutex.Lock()
	if call, ok := cache.running[key]; ok {
		cache.mutex.Unlock()
		<-call.done
		return call.capabilities, call.err
	}
	call := &capabilitiesCall{done: make(chan struct{})}
	cache.running[key] = call
	cache.mutex.Unlock()

	call.capabilities, call.err = ask()
	changed := false
	if call.err != nil {
		log.Printf("ask %s what it offers in %s: %v", agentID, folder, call.err)
	} else if encoded, err := json.Marshal(call.capabilities); err == nil {
		if err := cache.store.SaveAgentCapabilities(agentID, folder, encoded, time.Now()); err != nil {
			log.Printf("save capabilities of %s: %v", agentID, err)
		}
		changed = previous != nil && !bytes.Equal(previous, encoded)
	}

	cache.mutex.Lock()
	delete(cache.running, key)
	if call.err != nil {
		cache.retryAfter[key] = time.Now().Add(capabilitiesRetryDelay)
	} else {
		delete(cache.retryAfter, key)
	}
	if changed {
		for signal := range cache.subscribers {
			select {
			case signal <- struct{}{}:
			default:
			}
		}
	}
	cache.mutex.Unlock()
	close(call.done)
	return call.capabilities, call.err
}

type savedCapabilities struct {
	encoded   []byte
	fetchedAt time.Time
}

type memoryCapabilities struct {
	mutex sync.Mutex
	saved map[string]savedCapabilities
}

func (memory *memoryCapabilities) AgentCapabilities(agentID, folder string) ([]byte, time.Time, bool, error) {
	memory.mutex.Lock()
	defer memory.mutex.Unlock()
	saved, ok := memory.saved[agentID+"\x00"+folder]
	return saved.encoded, saved.fetchedAt, ok, nil
}

func (memory *memoryCapabilities) SaveAgentCapabilities(agentID, folder string, encoded []byte, fetchedAt time.Time) error {
	memory.mutex.Lock()
	defer memory.mutex.Unlock()
	memory.saved[agentID+"\x00"+folder] = savedCapabilities{encoded: encoded, fetchedAt: fetchedAt}
	return nil
}
