package server

import "net/http"

type previewAPI struct {
	server *Server
}

func (api *previewAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/preview", api.handleStatus)
}

// previewStatus does not list the computer's open ports: the user types the port, so a phone never sees
// what else runs on the computer.
type previewStatus struct {
	// Origin is where previews open; "" when the phone cannot connect (Problem says why).
	Origin  string `json:"origin"`
	Problem string `json:"problem"`
}

func (api *previewAPI) handleStatus(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, request, previewStatus{
		Origin:  api.server.PreviewOrigin(),
		Problem: api.server.PhoneProblem(),
	})
}
