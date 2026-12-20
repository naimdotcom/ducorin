package server

import (
	"net/http"

	"tether/internal/agent"
)

type agentsAPI struct {
	agent agent.Agent
	// installed reports whether an agent's program is on this computer; nil means all are.
	installed func(agent.Manifest) bool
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
	var turnedOn []agent.Agent
	if several, ok := api.agent.(agent.Multi); ok {
		turnedOn = several.Agents()
	} else if api.agent != nil {
		turnedOn = []agent.Agent{api.agent}
	}
	agents := []agentSummary{}
	for _, each := range turnedOn {
		manifest := each.Manifest()
		if api.installed != nil && !api.installed(manifest) {
			continue
		}
		agents = append(agents, agentSummary{
			ID:                  manifest.ID,
			Name:                manifest.Name,
			Icon:                manifest.Icon,
			Protocol:            manifest.Protocol,
			Features:            manifest.Features,
			UnavailableFeatures: manifest.UnavailableFeatures(),
			Default:             len(agents) == 0,
		})
	}
	writeJSON(writer, request, agents)
}
