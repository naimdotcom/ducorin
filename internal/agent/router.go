package agent

import (
	"context"
	"log"
	"slices"
	"sync"
)

// ErrAgentOff is what a chat answers when its agent has been turned off or removed.
const ErrAgentOff = Refusal("this chat's agent is turned off (Settings > Add-ons on your computer)")

// ErrNoAgent is what a new chat answers when no agent is turned on.
const ErrNoAgent = Refusal("no coding agent is turned on (Settings > Add-ons on your computer)")

// Multi is an Agent that stands for several.
type Multi interface {
	Agents() []Agent
	CapabilitiesOf(id, project string) (Capabilities, error)
}

// Router sends each request to the agent that owns the chat.
type Router struct {
	// files lists a project's files, which needs no agent to be turned on.
	files Agent
	// sessionAgent is the ID saved in a chat, "" for a chat made by the first agent, Claude Code.
	sessionAgent func(project, session string) string

	mutex  sync.RWMutex
	agents []Agent
}

func NewRouter(files Agent, sessionAgent func(project, session string) string) *Router {
	return &Router{files: files, sessionAgent: sessionAgent}
}

// SetAgents replaces the turned-on agents; the processes of the ones taken away are stopped.
func (router *Router) SetAgents(agents []Agent) {
	router.mutex.Lock()
	before := router.agents
	router.agents = agents
	router.mutex.Unlock()
	for _, old := range before {
		kept := false
		for _, each := range agents {
			kept = kept || each == old
		}
		if !kept {
			old.StopAll()
		}
	}
}

func (router *Router) Agents() []Agent {
	router.mutex.RLock()
	defer router.mutex.RUnlock()
	return append([]Agent(nil), router.agents...)
}

func (router *Router) byID(id string) (Agent, error) {
	agents := router.Agents()
	if len(agents) == 0 && id == "" {
		return nil, ErrNoAgent
	}
	if id == "" {
		return agents[0], nil
	}
	for _, each := range agents {
		if each.Manifest().ID == id {
			return each, nil
		}
	}
	return nil, ErrAgentOff
}

func (router *Router) forSession(project, session string) (Agent, error) {
	id := router.sessionAgent(project, session)
	if id == "" {
		id = router.files.Manifest().ID
	}
	return router.byID(id)
}

func (router *Router) Manifest() Manifest {
	if first, err := router.byID(""); err == nil {
		return first.Manifest()
	}
	return router.files.Manifest()
}

func (router *Router) NewSession(project string, settings Settings, message Message) (string, error) {
	chosen, err := router.byID(settings.Agent)
	if err != nil {
		return "", err
	}
	return chosen.NewSession(project, settings, message)
}

func (router *Router) Send(project, session string, message Message) error {
	chosen, err := router.forSession(project, session)
	if err != nil {
		return err
	}
	return chosen.Send(project, session, message)
}

func (router *Router) Interrupt(project, session string) error {
	chosen, err := router.forSession(project, session)
	if err != nil {
		return err
	}
	return chosen.Interrupt(project, session)
}

func (router *Router) RemoveQueued(project, session, item string) error {
	chosen, err := router.forSession(project, session)
	if err != nil {
		return err
	}
	return chosen.RemoveQueued(project, session, item)
}

func (router *Router) ClearQueue(project, session string) {
	if chosen, err := router.forSession(project, session); err == nil {
		chosen.ClearQueue(project, session)
	}
}

func (router *Router) SendNext(project, session string) error {
	chosen, err := router.forSession(project, session)
	if err != nil {
		return err
	}
	return chosen.SendNext(project, session)
}

func (router *Router) Configure(project, session string, settings Settings) error {
	chosen, err := router.forSession(project, session)
	if err != nil {
		return err
	}
	return chosen.Configure(project, session, settings)
}

func (router *Router) Adopt(project, session string) {
	if chosen, err := router.forSession(project, session); err == nil {
		chosen.Adopt(project, session)
	}
}

func (router *Router) Capabilities(project string) (Capabilities, error) {
	return router.CapabilitiesOf("", project)
}

func (router *Router) CapabilitiesOf(id, project string) (Capabilities, error) {
	chosen, err := router.byID(id)
	if err != nil {
		return Capabilities{}, err
	}
	return chosen.Capabilities(project)
}

func (router *Router) Files(project, query string) ([]string, error) {
	return router.files.Files(project, query)
}

func (router *Router) UsageLimits() (PlanLimits, error) {
	chosen, err := router.byID(router.files.Manifest().ID)
	if err != nil {
		return PlanLimits{}, err
	}
	return chosen.UsageLimits()
}

func (router *Router) StopAll() int {
	stopped := 0
	for _, each := range router.Agents() {
		stopped += each.StopAll()
	}
	return stopped
}

func (router *Router) Version(ctx context.Context) (string, string, error) {
	return router.files.Version(ctx)
}

// OutsideChats asks every agent at once; one that fails only leaves its own chats out.
func (router *Router) OutsideChats(project string) []OutsideChat {
	var (
		group sync.WaitGroup
		mutex sync.Mutex
		chats = []OutsideChat{}
	)
	for _, each := range router.Agents() {
		importer, ok := each.(Importer)
		if !ok {
			continue
		}
		group.Add(1)
		go func() {
			defer group.Done()
			found, err := importer.OutsideChats(project)
			if err != nil {
				log.Printf("list %s chats: %v", each.Manifest().Name, err)
				return
			}
			mutex.Lock()
			defer mutex.Unlock()
			chats = append(chats, found...)
		}()
	}
	group.Wait()
	slices.SortFunc(chats, func(a, b OutsideChat) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	return chats
}

func (router *Router) Import(agentID, project, chat string) (string, error) {
	chosen, err := router.byID(agentID)
	if err != nil {
		return "", err
	}
	importer, ok := chosen.(Importer)
	if !ok {
		return "", Refusal(chosen.Manifest().Name + " chats cannot be copied into Ducorin")
	}
	return importer.Import(project, chat)
}
