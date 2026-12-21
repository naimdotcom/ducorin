package server

import (
	"errors"
	"net/http"

	"ducorin/internal/preview"
)

type previewAPI struct {
	server *Server
}

func (api *previewAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/preview/ports", api.handlePorts)
}

type previewPorts struct {
	Ports []preview.Port `json:"ports"`
	// Origin is where previews open; "" when the phone cannot connect (Problem says why).
	Origin  string `json:"origin"`
	Problem string `json:"problem"`
	// Listing is false when this system cannot list ports; a typed port still works.
	Listing bool `json:"listing"`
}

func (api *previewAPI) handlePorts(writer http.ResponseWriter, request *http.Request) {
	ports, err := preview.ListPorts(request.Context(), api.server.port, api.server.previewPort)
	listing := true
	if errors.Is(err, preview.ErrUnsupported) {
		ports, listing = []preview.Port{}, false
	} else if err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, previewPorts{
		Ports:   ports,
		Origin:  api.server.PreviewOrigin(),
		Problem: api.server.PhoneProblem(),
		Listing: listing,
	})
}
