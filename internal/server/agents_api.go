package server

import (
	"net/http"

	"ducorin/internal/agent"
)

type agentState string

const (
	agentReady        agentState = "ready"
	agentOff          agentState = "off"
	agentNotInstalled agentState = "notInstalled"
	agentRemoved      agentState = "removed"
)

type agentsAPI struct {
	agent agent.Agent
	// catalog lists add-ons that are off too; without it every agent is ready.
	catalog *agent.Catalog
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
	State               agentState     `json:"state"`
	InstallHelp         string         `json:"installHelp,omitempty"`
	Default             bool           `json:"default"`
}

func (api *agentsAPI) entries() ([]agent.Entry, error) {
	if api.catalog != nil {
		return api.catalog.Entries()
	}
	var turnedOn []agent.Agent
	if several, ok := api.agent.(agent.Multi); ok {
		turnedOn = several.Agents()
	} else if api.agent != nil {
		turnedOn = []agent.Agent{api.agent}
	}
	entries := make([]agent.Entry, len(turnedOn))
	for index, each := range turnedOn {
		entries[index] = agent.Entry{Manifest: each.Manifest(), Enabled: true}
	}
	return entries, nil
}

func (api *agentsAPI) handleList(writer http.ResponseWriter, request *http.Request) {
	entries, err := api.entries()
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	agents := []agentSummary{}
	hasDefault := false
	for _, entry := range entries {
		if entry.Problem != "" {
			continue
		}
		manifest := entry.Manifest
		state := agentReady
		switch {
		case entry.Removed:
			state = agentRemoved
		case !entry.Enabled:
			state = agentOff
		case api.installed != nil && !api.installed(manifest):
			state = agentNotInstalled
		}
		isDefault := state == agentReady && !hasDefault
		hasDefault = hasDefault || isDefault
		agents = append(agents, agentSummary{
			ID:                  manifest.ID,
			Name:                manifest.Name,
			Icon:                manifest.Icon,
			Protocol:            manifest.Protocol,
			Features:            manifest.Features,
			UnavailableFeatures: manifest.UnavailableFeatures(),
			State:               state,
			InstallHelp:         manifest.Command.InstallHelp,
			Default:             isDefault,
		})
	}
	writeJSON(writer, request, agents)
}
