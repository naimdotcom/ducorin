package server

import (
	"net/http"
	"strconv"

	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

type historyAPI struct {
	store   *store.Store
	library *sessions.Library
}

// historyEntry adds the agent that asked, read from the chat, so old rows get it without a migration.
type historyEntry struct {
	store.ApprovalHistoryEntry
	Agent string `json:"agent"`
}

func (api *historyAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/history", api.handleHistory)
}

func (api *historyAPI) handleHistory(writer http.ResponseWriter, request *http.Request) {
	if api.store == nil {
		writeJSON(writer, request, []store.ApprovalHistoryEntry{})
		return
	}
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	entries, err := api.store.ApprovalHistory(limit)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	agents := map[string]string{}
	withAgents := make([]historyEntry, 0, len(entries))
	for _, entry := range entries {
		key := entry.ProjectID + "/" + entry.SessionID
		agentID, known := agents[key]
		if !known {
			agentID = "claude"
			if api.library != nil {
				if recorded, _ := api.library.SessionAgent(entry.ProjectID, entry.SessionID); recorded != "" {
					agentID = recorded
				}
			}
			agents[key] = agentID
		}
		withAgents = append(withAgents, historyEntry{ApprovalHistoryEntry: entry, Agent: agentID})
	}
	writeJSON(writer, request, withAgents)
}
