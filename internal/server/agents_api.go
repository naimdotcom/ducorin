package server

import (
	"net/http"

	"tether/internal/agent"
)

type agentsAPI struct {
	agent agent.Agent
}

func (api *agentsAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/agents", api.handleList)
}

// The command and environment stay on the computer: an add-on may keep secrets there.
type agentSummary struct {
	ID                  string         `json:"id"`
	Name                string         `json:"name"`
	Icon                string         `json:"icon,omitempty"`
	Protocol            string         `json:"protocol"`
	Features            agent.Features `json:"features"`
	UnavailableFeatures []string       `json:"unavailableFeatures,omitempty"`
	Default             bool           `json:"default"`
}

func (api *agentsAPI) handleList(writer http.ResponseWriter, request *http.Request) {
	agents := []agentSummary{}
	if api.agent != nil {
		manifest := api.agent.Manifest()
		agents = append(agents, agentSummary{
			ID:                  manifest.ID,
			Name:                manifest.Name,
			Icon:                manifest.Icon,
			Protocol:            manifest.Protocol,
			Features:            manifest.Features,
			UnavailableFeatures: manifest.UnavailableFeatures(),
			Default:             true,
		})
	}
	writeJSON(writer, request, agents)
}
