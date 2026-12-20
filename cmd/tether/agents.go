package main

import (
	"log"
	"sync"

	"tether/internal/agent"
	"tether/internal/agent/acp"
	"tether/internal/agent/claude"
	"tether/internal/agent/command"
	"tether/internal/agent/shared"
)

// agentSet keeps the router in step with the add-ons that are turned on.
type agentSet struct {
	catalog *agent.Catalog
	router  *agent.Router
	claude  *claude.Runner
	host    shared.Host
	path    func() string

	mutex   sync.Mutex
	drivers map[string]agent.Agent
}

func newAgentSet(catalog *agent.Catalog, claudeRunner *claude.Runner, host shared.Host) *agentSet {
	set := &agentSet{
		catalog: catalog,
		claude:  claudeRunner,
		host:    host,
		path:    sync.OnceValue(agent.LoginShellPath),
		drivers: map[string]agent.Agent{},
	}
	set.router = agent.NewRouter(claudeRunner, func(project, session string) string {
		id, _ := host.Library.SessionAgent(project, session)
		return id
	})
	set.refresh()
	return set
}

// refresh keeps the drivers of agents that stay, so their open chats carry on.
func (set *agentSet) refresh() {
	entries, err := set.catalog.Entries()
	if err != nil {
		log.Printf("read add-ons: %v", err)
		return
	}
	set.mutex.Lock()
	defer set.mutex.Unlock()
	drivers := map[string]agent.Agent{}
	var turnedOn []agent.Agent
	for _, entry := range entries {
		if !entry.Enabled || entry.Removed || entry.Problem != "" {
			continue
		}
		switch entry.Manifest.Protocol {
		case "claude":
			turnedOn = append(turnedOn, set.claude)
		case "acp", "command":
			driver := set.drivers[entry.Manifest.ID]
			if driver == nil {
				if entry.Manifest.Protocol == "acp" {
					driver = acp.New(entry.Manifest, set.host)
				} else {
					driver = command.New(entry.Manifest, set.host)
				}
			}
			drivers[entry.Manifest.ID] = driver
			turnedOn = append(turnedOn, driver)
		}
	}
	set.drivers = drivers
	set.router.SetAgents(turnedOn)
}

// program is where an agent's command is on this computer.
func (set *agentSet) program(manifest agent.Manifest) (string, error) {
	if manifest.Protocol == "claude" {
		path, _, err := set.claude.ClaudeCommand()
		return path, err
	}
	return agent.FindProgram(manifest.Command.Name, set.path())
}

// ClaudeCommand is Claude Code for jobs outside a chat, such as commit messages, while it is turned on.
func (set *agentSet) ClaudeCommand() (string, []string, error) {
	for _, each := range set.router.Agents() {
		if each.Manifest().Protocol == "claude" {
			return set.claude.ClaudeCommand()
		}
	}
	return "", nil, agent.ErrAgentOff
}
