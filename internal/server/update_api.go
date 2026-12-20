package server

import (
	"log"
	"net/http"
	"sync"

	"tether/internal/auth"
	"tether/internal/hooks"
)

const restartWhenIdlePath = "/api/update/restart-when-idle"

// updateAPI lets the installer swap in a new version without cutting off a reply: Tether quits by
// itself at the first moment no chat it runs is busy.
type updateAPI struct {
	hub  *hooks.Hub
	quit func()
	once sync.Once
}

func (api *updateAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("POST "+restartWhenIdlePath, api.handleRestartWhenIdle)
}

func (api *updateAPI) handleRestartWhenIdle(writer http.ResponseWriter, request *http.Request) {
	if !auth.IsDirectLocal(request) {
		http.Error(writer, "only available on this computer", http.StatusForbidden)
		return
	}
	if api.quit == nil {
		http.Error(writer, "this Tether cannot restart itself", http.StatusNotImplemented)
		return
	}
	busy := api.hub.BusyChats()
	api.once.Do(func() { go api.quitWhenIdle() })
	writeJSON(writer, request, map[string]int{"busyChats": busy})
}

// quitWhenIdle re-checks on every change the hub reports (a turn ending, an answer, a queue emptying),
// so it needs no timer.
func (api *updateAPI) quitWhenIdle() {
	changed, stop := api.hub.Subscribe()
	defer stop()
	api.hub.SetUpdatePending(true)
	lastBusy := -1
	for {
		busy := api.hub.BusyChats()
		if busy == 0 {
			log.Printf("update ready: no chat is busy, quitting so the new version can start")
			api.quit()
			return
		}
		// The hub changes on every streamed word, so only a different count is worth a log line.
		if busy != lastBusy {
			log.Printf("update waiting for %d busy chat(s)", busy)
			lastBusy = busy
		}
		<-changed
	}
}
