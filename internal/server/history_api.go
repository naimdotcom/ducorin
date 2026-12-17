package server

import (
	"net/http"
	"strconv"

	"tether/internal/store"
)

type historyAPI struct {
	store *store.Store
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
	writeJSON(writer, request, entries)
}
