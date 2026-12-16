package sessions

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/fsnotify/fsnotify"
)

// Change says that a session file was created or written.
type Change struct {
	Project string `json:"project"`
	Session string `json:"session"`
}

// Watcher reports changes to session files as they happen, so the phone updates live while
// VS Code or the CLI writes a session.
type Watcher struct {
	root    string
	watcher *fsnotify.Watcher

	mutex       sync.Mutex
	subscribers map[chan Change]struct{}
}

const subscriberBuffer = 256

func Watch(root string) (*Watcher, error) {
	fileWatcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	watcher := &Watcher{root: root, watcher: fileWatcher, subscribers: map[chan Change]struct{}{}}
	if err := fileWatcher.Add(root); err != nil {
		log.Printf("watch %s: %v (live updates off until restart)", root, err)
	}
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if entry.IsDir() {
			watcher.addProject(filepath.Join(root, entry.Name()))
		}
	}
	go watcher.run()
	return watcher, nil
}

func (watcher *Watcher) addProject(dir string) {
	if err := watcher.watcher.Add(dir); err != nil {
		log.Printf("watch %s: %v", dir, err)
	}
}

func (watcher *Watcher) run() {
	for {
		select {
		case event, ok := <-watcher.watcher.Events:
			if !ok {
				return
			}
			watcher.handle(event)
		case err, ok := <-watcher.watcher.Errors:
			if !ok {
				return
			}
			log.Printf("watch error: %v", err)
		}
	}
}

func (watcher *Watcher) handle(event fsnotify.Event) {
	if !event.Has(fsnotify.Create) && !event.Has(fsnotify.Write) {
		return
	}
	parent := filepath.Dir(event.Name)
	if parent == watcher.root {
		if info, err := os.Lstat(event.Name); err == nil && info.IsDir() {
			watcher.addProject(event.Name)
			watcher.broadcast(Change{Project: filepath.Base(event.Name)})
		}
		return
	}
	if filepath.Dir(parent) != watcher.root || !strings.HasSuffix(event.Name, ".jsonl") {
		return
	}
	watcher.broadcast(Change{
		Project: filepath.Base(parent),
		Session: strings.TrimSuffix(filepath.Base(event.Name), ".jsonl"),
	})
}

// broadcast never blocks the watcher: a subscriber that has fallen 256 changes behind skips this one,
// which is harmless because each change only tells the page to fetch what is new.
func (watcher *Watcher) broadcast(change Change) {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()
	for subscriber := range watcher.subscribers {
		select {
		case subscriber <- change:
		default:
		}
	}
}

// Subscribe returns a channel of changes and a function that stops them.
func (watcher *Watcher) Subscribe() (<-chan Change, func()) {
	channel := make(chan Change, subscriberBuffer)
	watcher.mutex.Lock()
	watcher.subscribers[channel] = struct{}{}
	watcher.mutex.Unlock()
	return channel, func() {
		watcher.mutex.Lock()
		delete(watcher.subscribers, channel)
		watcher.mutex.Unlock()
	}
}
