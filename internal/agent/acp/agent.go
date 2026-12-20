package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"tether/internal/agent"
	"tether/internal/agent/shared"
	"tether/internal/hooks"
)

const (
	// Starting an agent and opening a session; some check a login over the network first.
	setupTimeout = 90 * time.Second
	// Agents send their command list just after they make a session.
	commandsWait         = 2 * time.Second
	idleTimeout          = 30 * time.Minute
	capabilitiesLifetime = time.Hour
	previewInterval      = 300 * time.Millisecond
	maxPreviewBytes      = 4096
)

const (
	errBusy      = agent.Refusal("this agent is still working; wait for it to finish or stop it")
	errNoResume  = agent.Refusal("this agent can't reopen an earlier chat; start a new one")
	errNoImages  = agent.Refusal("this agent does not take pictures")
	errNotOnChat = agent.Refusal("this is not one of this agent's chats")
)

// Agent drives one manifest's program: one process for each chat that is open.
type Agent struct {
	manifest agent.Manifest
	host     shared.Host

	setupOnce sync.Once
	path      string

	mutex    sync.Mutex
	sessions map[string]*session // keyed "project/session"

	listMutex sync.Mutex
	listed    []agent.OutsideChat
	listedAt  time.Time
	// importMutex keeps two copies of one chat from being written at once.
	importMutex sync.Mutex

	capabilitiesMutex sync.Mutex
	capabilities      map[string]cachedCapabilities // keyed by folder
}

type cachedCapabilities struct {
	capabilities agent.Capabilities
	at           time.Time
}

var _ agent.Agent = (*Agent)(nil)

func New(manifest agent.Manifest, host shared.Host) *Agent {
	return &Agent{manifest: manifest, host: host, sessions: map[string]*session{}, capabilities: map[string]cachedCapabilities{}}
}

func (driver *Agent) Manifest() agent.Manifest { return driver.manifest }

func (driver *Agent) loginPath() string {
	driver.setupOnce.Do(func() { driver.path = agent.LoginShellPath() })
	return driver.path
}

// client is a running agent program and the connection to it.
type client struct {
	conn    *connection
	command *exec.Cmd
	stdin   io.Closer
	stderr  *shared.Tail
	info    initializeResult
}

// start runs the program in a folder and greets it; events receives what it sends.
func (driver *Agent) start(ctx context.Context, folder string, events handler, exited func(*client, error)) (*client, error) {
	program, err := agent.FindProgram(driver.manifest.Command.Name, driver.loginPath())
	if err != nil {
		return nil, err
	}
	command := exec.Command(program, driver.manifest.Command.Args...)
	command.Dir = folder
	command.Env = shared.Environment(driver.manifest.Environment, driver.loginPath())
	agent.HideConsoleWindow(command)
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	started := &client{conn: newConnection(stdin), command: command, stdin: stdin, stderr: &shared.Tail{}}
	command.Stderr = started.stderr
	if err := command.Start(); err != nil {
		return nil, err
	}
	go func() {
		started.conn.read(stdout, events)
		err := command.Wait()
		if exited != nil {
			exited(started, err)
		}
	}()
	// No file or terminal access is offered, so the agent uses its own tools and asks before them.
	err = started.conn.call(ctx, "initialize", map[string]any{
		"protocolVersion":    protocolVersion,
		"clientCapabilities": map[string]any{"fs": map[string]bool{"readTextFile": false, "writeTextFile": false}, "terminal": false},
	}, &started.info)
	if err != nil {
		started.kill()
		return nil, agent.Refusal(fmt.Sprintf("start %s: %v %s", driver.manifest.Name, err, started.stderr.LastLine()))
	}
	return started, nil
}

func (running *client) kill() {
	running.stdin.Close()
	running.command.Process.Kill()
}

// session is one chat's process. Its fields after mutex are guarded by it.
type session struct {
	driver        *Agent
	project, id   string
	agentSession  string
	folder        string
	chat          shared.Transcript
	client        *client
	context       context.Context
	cancelProcess context.CancelFunc

	mutex   sync.Mutex
	run     hooks.Run
	options choices
	// replaying is set while session/load sends the history that is already saved.
	replaying bool
	// importing is set while that history is being copied from a chat made outside Tether.
	importing   bool
	said        []map[string]any
	working     bool
	interrupted bool
	stopping    bool
	idleTimer   *time.Timer
	reply       strings.Builder
	thought     strings.Builder
	previewSent time.Time
	tools       map[string]*toolState
	title       string
	cancelAsks  context.CancelFunc
	asks        context.Context
}

type toolState struct {
	call     toolCall
	content  json.RawMessage
	written  bool
	finished bool
	asked    bool
}

func (chat *session) key() string { return chat.project + "/" + chat.id }

func (driver *Agent) newSession(project, folder string) *session {
	processContext, cancel := context.WithCancel(context.Background())
	chat := &session{driver: driver, project: project, folder: folder, context: processContext, cancelProcess: cancel,
		tools: map[string]*toolState{}, run: hooks.Run{Agent: driver.manifest.ID}}
	chat.asks, chat.cancelAsks = context.WithCancel(processContext)
	return chat
}

// open starts a chat's program and makes a new ACP session, or reopens the one named.
func (chat *session) open(resume string) error {
	driver := chat.driver
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	running, err := driver.start(ctx, chat.folder, chat, chat.exited)
	if err != nil {
		return err
	}
	chat.client = running
	params := sessionParams{SessionID: resume, Cwd: chat.folder, McpServers: []struct{}{}}
	method := "session/new"
	if resume != "" {
		switch {
		case chat.importing && running.info.AgentCapabilities.LoadSession:
			method = "session/load"
		case running.info.AgentCapabilities.SessionCapabilities.Resume != nil && !chat.importing:
			method = "session/resume"
		case running.info.AgentCapabilities.LoadSession:
			method = "session/load"
			chat.mutex.Lock()
			chat.replaying = true
			chat.mutex.Unlock()
		default:
			running.kill()
			return errNoResume
		}
	}
	var setup sessionSetup
	if err := running.conn.call(ctx, method, params, &setup); err != nil {
		running.kill()
		return agent.Refusal(fmt.Sprintf("open a %s chat: %v", driver.manifest.Name, err))
	}
	chat.mutex.Lock()
	chat.replaying = false
	chat.agentSession = resume
	if resume == "" {
		chat.agentSession = setup.SessionID
	}
	chat.options = setup.choices()
	chat.mutex.Unlock()
	if chat.agentSession == "" {
		running.kill()
		return agent.Refusal(driver.manifest.Name + " did not make a session")
	}
	return nil
}

func (driver *Agent) neverOffer() []string {
	if driver.manifest.Features.Modes == nil {
		return nil
	}
	return driver.manifest.Features.Modes.NeverOffer
}

// apply switches the running session to the chosen settings. An empty model or effort keeps the agent's
// own; an empty mode is the first one Tether offers, which is what the phone shows as selected.
func (chat *session) apply(settings agent.Settings) error {
	chat.mutex.Lock()
	options := maps.Clone(chat.options)
	chat.mutex.Unlock()
	neverOffer := chat.driver.neverOffer()
	if agent.ForbiddenMode(settings.Mode, neverOffer) {
		return agent.ErrInvalidSettings
	}
	mode := settings.Mode
	if offered := options[categoryMode].Options; mode == "" && len(offered) > 0 {
		index := slices.IndexFunc(offered, func(each option) bool { return !agent.ForbiddenMode(each.Value, neverOffer) })
		if index < 0 {
			return agent.Refusal(chat.driver.manifest.Name + " only offers modes that skip approvals")
		}
		mode = offered[index].Value
	}
	wanted := []struct{ category, value, oldMethod, oldName string }{
		{categoryModel, settings.Model, "session/set_model", "modelId"},
		{categoryMode, mode, "session/set_mode", "modeId"},
		{categoryEffort, settings.Effort, "", ""},
	}
	for _, change := range wanted {
		current := options[change.category]
		if change.value == "" || change.value == current.CurrentValue {
			continue
		}
		if !options.has(change.category, change.value) {
			return agent.ErrInvalidSettings
		}
		method, params := change.oldMethod, map[string]string{"sessionId": chat.agentSession, change.oldName: change.value}
		if current.ID != "" {
			method, params = "session/set_config_option", map[string]string{"sessionId": chat.agentSession, "configId": current.ID, "value": change.value}
		}
		ctx, cancel := context.WithTimeout(chat.context, setupTimeout)
		var changed sessionSetup
		err := chat.client.conn.call(ctx, method, params, &changed)
		cancel()
		if err != nil {
			return agent.Refusal(fmt.Sprintf("%s: %v", chat.driver.manifest.Name, err))
		}
		current.CurrentValue = change.value
		options[change.category] = current
		// A new model can come with its own thinking levels.
		maps.Copy(options, sessionSetup{ConfigOptions: changed.ConfigOptions}.choices())
		chat.mutex.Lock()
		chat.options = maps.Clone(options)
		chat.mutex.Unlock()
	}
	chat.mutex.Lock()
	chat.run.Model, chat.run.Mode, chat.run.Effort = settings.Model, mode, settings.Effort
	chat.showActiveModel()
	run, id := chat.run, chat.id
	chat.mutex.Unlock()
	if id != "" {
		chat.driver.host.Attention.SetRun(chat.project, id, run)
	}
	return nil
}

func (chat *session) showActiveModel() {
	if current := chat.options[categoryModel].CurrentValue; current != "" {
		chat.run.ActiveModel = chat.options.name(categoryModel, current)
	}
}

func (driver *Agent) live(key string) *session {
	driver.mutex.Lock()
	defer driver.mutex.Unlock()
	return driver.sessions[key]
}

// register makes a chat's process the one for it, unless another call got there first.
func (driver *Agent) register(chat *session) *session {
	driver.mutex.Lock()
	if existing := driver.sessions[chat.key()]; existing != nil {
		driver.mutex.Unlock()
		chat.close()
		return existing
	}
	driver.sessions[chat.key()] = chat
	driver.mutex.Unlock()
	chat.mutex.Lock()
	chat.idleTimer = time.AfterFunc(idleTimeout, chat.closeIfIdle)
	chat.mutex.Unlock()
	driver.host.Attention.SetTetherProcess(chat.project, chat.id, true)
	return chat
}

// sessionFor returns the chat's process, reopening the chat when none runs.
func (driver *Agent) sessionFor(project, id string) (*session, error) {
	if chat := driver.live(project + "/" + id); chat != nil {
		return chat, nil
	}
	owner, agentSession := driver.host.Library.SessionAgent(project, id)
	if owner != driver.manifest.ID {
		return nil, errNotOnChat
	}
	path, err := driver.host.Library.SessionPath(project, id)
	if err != nil {
		return nil, err
	}
	folder, err := driver.host.ProjectFolder(project)
	if err != nil {
		return nil, err
	}
	chat := driver.newSession(project, folder)
	chat.id, chat.chat = id, shared.Transcript{Path: path, Cwd: folder, Agent: driver.manifest.Name}
	chat.title = driver.host.Library.SessionAITitle(project, id)
	if err := chat.open(agentSession); err != nil {
		return nil, err
	}
	saved := driver.host.SavedSettings(project, id)
	if err := chat.apply(saved); err != nil {
		log.Printf("restore settings for %s: %v", chat.key(), err)
		if err := chat.apply(agent.Settings{}); err != nil {
			chat.close()
			return nil, err
		}
	}
	return driver.register(chat), nil
}

// sessionName names a chat's file after the agent's own session ID, unless that is anything unusual.
func sessionName(agentSession string) string {
	if agentSession != filepath.Base(agentSession) || strings.ContainsAny(agentSession, `/\.`) || len(agentSession) > 100 {
		return shared.RandomID()
	}
	return agentSession
}

func (driver *Agent) NewSession(project string, settings agent.Settings, message agent.Message) (string, error) {
	if err := message.Validate(); err != nil {
		return "", err
	}
	folder, err := driver.host.ProjectFolder(project)
	if err != nil {
		return "", err
	}
	chat := driver.newSession(project, folder)
	if err := chat.open(""); err != nil {
		return "", err
	}
	if err := chat.apply(settings); err != nil {
		chat.close()
		return "", err
	}
	id := sessionName(chat.agentSession)
	directory := filepath.Join(driver.host.ChatsRoot, project)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		chat.close()
		return "", err
	}
	chat.mutex.Lock()
	chat.id = id
	chat.chat = shared.Transcript{Path: filepath.Join(directory, id+".jsonl"), Cwd: folder, Agent: driver.manifest.Name}
	chat.mutex.Unlock()
	chat.chat.Append(map[string]any{"type": "agent-session", "agent": driver.manifest.ID, "agentSession": chat.agentSession})
	driver.host.SaveSettings(project, chat.id, settings)
	chat = driver.register(chat)
	driver.host.Attention.SetRun(project, chat.id, chat.snapshot())
	return chat.id, chat.send(message)
}

func (driver *Agent) Send(project, id string, message agent.Message) error {
	if err := message.Validate(); err != nil {
		return err
	}
	chat, err := driver.sessionFor(project, id)
	if err != nil {
		return err
	}
	return chat.send(message)
}

func (chat *session) snapshot() hooks.Run {
	chat.mutex.Lock()
	defer chat.mutex.Unlock()
	return chat.run
}

// send starts a turn; the reply arrives as updates until the prompt call returns.
func (chat *session) send(message agent.Message) error {
	if len(message.Images) > 0 && !chat.client.info.AgentCapabilities.PromptCapabilities.Image {
		return errNoImages
	}
	chat.mutex.Lock()
	if chat.stopping {
		chat.mutex.Unlock()
		return agent.ErrStopping
	}
	if chat.working {
		chat.mutex.Unlock()
		return errBusy
	}
	chat.working, chat.interrupted = true, false
	if chat.asks.Err() != nil {
		chat.asks, chat.cancelAsks = context.WithCancel(chat.context)
	}
	chat.mutex.Unlock()

	prompt := []contentBlock{}
	saved := []map[string]any{}
	for _, image := range message.Images {
		prompt = append(prompt, contentBlock{Type: "image", Data: image.Data, MimeType: image.MediaType})
		saved = append(saved, map[string]any{"type": "image"})
	}
	if strings.TrimSpace(message.Text) != "" {
		prompt = append(prompt, contentBlock{Type: "text", Text: message.Text})
		saved = append(saved, map[string]any{"type": "text", "text": message.Text})
	}
	chat.chat.Message("user", saved)
	host := chat.driver.host
	host.Attention.SetProblem(chat.project, chat.id, "")
	host.Attention.SetActivity(chat.project, chat.id, hooks.StatusWorking)
	wait, err := chat.client.conn.send("session/prompt", promptParams{SessionID: chat.agentSession, Prompt: prompt})
	if err != nil {
		chat.finishTurn(err)
		return agent.ErrStopped
	}
	go func() {
		var result promptResult
		err := wait(chat.context, &result)
		if result.Usage != nil && (result.Usage.InputTokens > 0 || result.Usage.OutputTokens > 0 || result.Usage.CachedReadTokens > 0 || result.Usage.CachedWriteTokens > 0) {
			chat.mutex.Lock()
			model := chat.run.ActiveModel
			if model == "" {
				model = chat.run.Model
			}
			chat.mutex.Unlock()
			chat.chat.Append(map[string]any{
				"type":  "usage",
				"agent": chat.driver.manifest.ID,
				"model": model,
				"usage": map[string]any{
					"input_tokens":                result.Usage.InputTokens,
					"output_tokens":               result.Usage.OutputTokens,
					"cache_read_input_tokens":     result.Usage.CachedReadTokens,
					"cache_creation_input_tokens": result.Usage.CachedWriteTokens,
				},
			})
		}
		chat.finishTurn(err)
	}()
	return nil
}

func (chat *session) finishTurn(failure error) {
	chat.mutex.Lock()
	last := chat.reply.String()
	chat.flush()
	chat.working = false
	chat.run.Preview = ""
	run, interrupted, stopping := chat.run, chat.interrupted, chat.stopping
	if chat.idleTimer != nil {
		chat.idleTimer.Reset(idleTimeout)
	}
	chat.mutex.Unlock()

	host := chat.driver.host
	host.Attention.SetRun(chat.project, chat.id, run)
	switch {
	case stopping:
		return
	case failure != nil && !interrupted:
		host.Attention.SetProblem(chat.project, chat.id, chat.driver.manifest.Name+": "+failure.Error())
		host.Attention.SetActivity(chat.project, chat.id, hooks.StatusIdle)
	case interrupted:
		host.Attention.SetActivity(chat.project, chat.id, hooks.StatusIdle)
	default:
		if asked, found := chat.unaskedQuestions(); found {
			go chat.askPerson(asked, last)
			return
		}
		host.Attention.Handle(hooks.Input{Event: "Stop", SessionID: chat.id, TranscriptPath: chat.chat.Path, Cwd: chat.folder, LastAssistantMessage: last})
	}
}

// flushSaid saves what the person said in a chat being imported.
func (chat *session) flushSaid() {
	if len(chat.said) > 0 {
		chat.chat.Message("user", chat.said)
		chat.said = nil
	}
}

// finishOpenTools gives imported tool calls that never reported an end their output; the caller holds the mutex.
func (chat *session) finishOpenTools() {
	for id, state := range chat.tools {
		if state.written && !state.finished {
			chat.recordTool(toolCall{ToolCallID: id, Status: "completed"}, nil)
		}
	}
}

// flush saves the text collected so far; the caller holds the chat's mutex.
func (chat *session) flush() {
	chat.flushSaid()
	if chat.thought.Len() > 0 {
		chat.chat.Block("assistant", map[string]any{"type": "thinking", "thinking": chat.thought.String()})
		chat.thought.Reset()
	}
	if chat.reply.Len() > 0 {
		chat.chat.Block("assistant", map[string]any{"type": "text", "text": chat.reply.String()})
		chat.reply.Reset()
	}
}

func (chat *session) notify(method string, params json.RawMessage) {
	if method != "session/update" {
		return
	}
	var received updateParams
	if json.Unmarshal(params, &received) != nil {
		return
	}
	chat.mutex.Lock()
	if chat.replaying {
		chat.mutex.Unlock()
		return
	}
	before := chat.run
	change := received.Update
	if chat.importing && change.Kind != "user_message_chunk" {
		chat.flushSaid()
	}
	switch change.Kind {
	case "user_message_chunk":
		if !chat.importing {
			break
		}
		if chat.reply.Len() > 0 || chat.thought.Len() > 0 {
			chat.flush()
		}
		var block contentBlock
		json.Unmarshal(change.Content, &block)
		switch {
		case block.Type == "image":
			chat.said = append(chat.said, map[string]any{"type": "image"})
		case block.Text != "":
			chat.said = append(chat.said, map[string]any{"type": "text", "text": block.Text})
		}
	case "agent_message_chunk", "agent_thought_chunk":
		var block contentBlock
		json.Unmarshal(change.Content, &block)
		if change.Kind == "agent_thought_chunk" {
			chat.thought.WriteString(block.Text)
			break
		}
		chat.reply.WriteString(block.Text)
		if !chat.importing && time.Since(chat.previewSent) >= previewInterval {
			preview := chat.reply.String()
			preview = preview[max(0, len(preview)-maxPreviewBytes):]
			chat.run.Preview, chat.previewSent = strings.ToValidUTF8(preview, ""), time.Now()
		}
	case "tool_call", "tool_call_update":
		chat.run.Preview = ""
		chat.recordTool(change.toolCall, change.Content)
	case "session_info_update":
		chat.recordTitle(change.Title)
	case "usage_update":
		chat.run.ContextUsed, chat.run.ContextWindow = change.Used, change.Size
	case "current_mode_update":
		chat.run.Mode = change.CurrentModeID
	case "config_option_update":
		for category, each := range (sessionSetup{ConfigOptions: change.ConfigOptions}).choices() {
			if chat.options != nil {
				chat.options[category] = each
			}
		}
		chat.showActiveModel()
	}
	run, id := chat.run, chat.id
	chat.mutex.Unlock()
	if run != before && id != "" {
		chat.driver.host.Attention.SetRun(chat.project, id, run)
	}
}

// recordTitle saves the title the agent gave the chat, so the list shows it instead of the first prompt; the caller holds the mutex.
func (chat *session) recordTitle(title string) {
	title = strings.TrimSpace(title)
	if title == "" || title == chat.title || chat.importing || chat.chat.Path == "" {
		return
	}
	chat.chat.Append(map[string]any{"type": "ai-title", "aiTitle": title})
	chat.title = title
}

// recordTool saves a call once it can be shown and its result once it ends; the caller holds the mutex.
func (chat *session) recordTool(call toolCall, content json.RawMessage) {
	if chat.chat.Path == "" || call.ToolCallID == "" {
		return
	}
	state := chat.tools[call.ToolCallID]
	if state == nil {
		state = &toolState{}
		chat.tools[call.ToolCallID] = state
	}
	mergeCall(&state.call, call)
	if len(content) > 0 {
		state.content = content
	}
	done := state.call.Status == "completed" || state.call.Status == "failed"
	if !state.written {
		chat.flush()
		name, input := describeTool(state.call)
		chat.chat.Block("assistant", map[string]any{"type": "tool_use", "id": call.ToolCallID, "name": name, "input": input})
		state.written = true
	}
	if done && !state.finished {
		state.finished = true
		text, hunks := toolOutput(state.content, state.call.RawOutput)
		chat.chat.Append(map[string]any{
			"type": "user",
			"message": map[string]any{"content": []map[string]any{{
				"type": "tool_result", "tool_use_id": call.ToolCallID, "content": text, "is_error": state.call.Status == "failed",
			}}},
			"toolUseResult": map[string]any{"structuredPatch": hunks},
		})
	}
}

// mergeCall keeps what earlier updates said: each one carries only what changed.
func mergeCall(known *toolCall, update toolCall) {
	if update.Name != "" {
		known.Name = update.Name
	}
	if update.Title != "" {
		known.Title = update.Title
	}
	if update.ToolKind != "" {
		known.ToolKind = update.ToolKind
	}
	if update.Status != "" {
		known.Status = update.Status
	}
	if len(update.RawInput) > 0 {
		known.RawInput = update.RawInput
	}
	if len(update.RawOutput) > 0 {
		known.RawOutput = update.RawOutput
	}
	if len(update.Locations) > 0 {
		known.Locations = update.Locations
	}
}

// request answers the only thing Tether lets an agent ask of it: permission to run a tool.
func (chat *session) request(method string, params json.RawMessage) (any, error) {
	if method != "session/request_permission" {
		return nil, &rpcError{Code: methodNotFound, Message: "Tether does not handle " + method}
	}
	var asked permissionParams
	if err := json.Unmarshal(params, &asked); err != nil {
		return nil, err
	}
	chat.mutex.Lock()
	chat.recordTool(asked.ToolCall.toolCall, asked.ToolCall.Content)
	call := asked.ToolCall.toolCall
	if state := chat.tools[call.ToolCallID]; state != nil {
		call = state.call
	}
	asks := chat.asks
	chat.mutex.Unlock()

	name, input := describeTool(call)
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	decision, answered := chat.driver.host.Attention.HoldForPhone(asks, hooks.Input{
		SessionID: chat.id, TranscriptPath: chat.chat.Path, Cwd: chat.folder,
		Event: "PermissionRequest", ToolName: name, ToolInput: encoded,
	})
	var result permissionResult
	result.Outcome.Outcome = "cancelled"
	if !answered {
		return result, nil
	}
	// Only a one-time answer is sent: "always" would widen what the agent does without asking.
	kind := "reject_once"
	if decision.Behavior == "allow" {
		kind = "allow_once"
	}
	for _, offered := range asked.Options {
		if offered.Kind == kind {
			result.Outcome.Outcome, result.Outcome.OptionID = "selected", offered.OptionID
		}
	}
	return result, nil
}

func (chat *session) exited(running *client, waitError error) {
	chat.mutex.Lock()
	stopping := chat.stopping
	chat.stopping = true
	chat.flush()
	if chat.idleTimer != nil {
		chat.idleTimer.Stop()
	}
	chat.mutex.Unlock()
	chat.cancelProcess()

	driver := chat.driver
	driver.mutex.Lock()
	registered := driver.sessions[chat.key()] == chat
	if registered {
		delete(driver.sessions, chat.key())
	}
	driver.mutex.Unlock()
	if !registered {
		return
	}
	driver.host.Attention.SetTetherProcess(chat.project, chat.id, false)
	driver.host.Attention.SetActivity(chat.project, chat.id, hooks.StatusIdle)
	if !stopping {
		problem := running.stderr.LastLine()
		if problem == "" && waitError != nil {
			problem = waitError.Error()
		}
		driver.host.Attention.SetProblem(chat.project, chat.id, driver.manifest.Name+" stopped: "+problem)
	}
}

func (chat *session) close() {
	chat.mutex.Lock()
	chat.stopping = true
	chat.mutex.Unlock()
	chat.cancelProcess()
	if chat.client != nil {
		chat.client.kill()
	}
}

func (chat *session) closeIfIdle() {
	if !chat.isWorking() {
		chat.close()
	}
}

func (chat *session) interrupt() error {
	chat.mutex.Lock()
	chat.interrupted = true
	cancel := chat.cancelAsks
	chat.mutex.Unlock()
	cancel()
	return chat.client.conn.notify("session/cancel", map[string]string{"sessionId": chat.agentSession})
}

func (driver *Agent) Interrupt(project, id string) error {
	chat := driver.live(project + "/" + id)
	if chat == nil {
		return agent.ErrNotRunning
	}
	return chat.interrupt()
}

func (driver *Agent) StopAll() int {
	driver.mutex.Lock()
	open := make([]*session, 0, len(driver.sessions))
	for _, chat := range driver.sessions {
		open = append(open, chat)
	}
	driver.mutex.Unlock()
	for _, chat := range open {
		chat.interrupt()
		chat.close()
	}
	return len(open)
}

// Configure changes a chat's settings, now when it is open and otherwise when it is next reopened.
func (driver *Agent) Configure(project, id string, settings agent.Settings) error {
	if agent.ForbiddenMode(settings.Mode, driver.neverOffer()) {
		return agent.ErrInvalidSettings
	}
	if chat := driver.live(project + "/" + id); chat != nil {
		if err := chat.apply(settings); err != nil {
			return err
		}
	} else {
		driver.host.Attention.SetRun(project, id, hooks.Run{Agent: driver.manifest.ID, Model: settings.Model, Mode: settings.Mode, Effort: settings.Effort})
	}
	driver.host.SaveSettings(project, id, settings)
	return nil
}

// Capabilities asks the agent what it offers in a folder, from a process that sends no prompt.
func (driver *Agent) Capabilities(project string) (agent.Capabilities, error) {
	folder, err := driver.host.ProjectFolder(project)
	if err != nil {
		return agent.Capabilities{}, err
	}
	driver.capabilitiesMutex.Lock()
	defer driver.capabilitiesMutex.Unlock()
	if cached, ok := driver.capabilities[folder]; ok && time.Since(cached.at) < capabilitiesLifetime {
		return cached.capabilities, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	probe := &probe{commands: make(chan []agent.Command, 1)}
	running, err := driver.start(ctx, folder, probe, nil)
	if err != nil {
		return agent.Capabilities{}, err
	}
	defer running.kill()
	var setup sessionSetup
	if err := running.conn.call(ctx, "session/new", sessionParams{Cwd: folder, McpServers: []struct{}{}}, &setup); err != nil {
		return agent.Capabilities{}, err
	}
	var commands []agent.Command
	select {
	case commands = <-probe.commands:
	case <-time.After(commandsWait):
	}
	capabilities := setup.choices().capabilities(driver.neverOffer(), commands)
	driver.capabilities[folder] = cachedCapabilities{capabilities: capabilities, at: time.Now()}
	return capabilities, nil
}

// probe listens only for the command list.
type probe struct{ commands chan []agent.Command }

func (listener *probe) notify(_ string, params json.RawMessage) {
	var received updateParams
	if json.Unmarshal(params, &received) != nil || received.Update.Kind != "available_commands_update" {
		return
	}
	commands := []agent.Command{}
	for _, command := range received.Update.Commands {
		commands = append(commands, agent.Command{Name: command.Name, Description: command.Description})
	}
	select {
	case listener.commands <- commands:
	default:
	}
}

func (listener *probe) request(method string, _ json.RawMessage) (any, error) {
	return nil, &rpcError{Code: methodNotFound, Message: "Tether does not handle " + method}
}

// Version returns the program's path and what it says its version is.
func (driver *Agent) Version(ctx context.Context) (string, string, error) {
	return shared.Version(ctx, driver.manifest, driver.loginPath())
}

// Messages are not queued for ACP agents yet, so there is never a queue to change.
func (driver *Agent) RemoveQueued(string, string, string) error { return agent.ErrQueueItemNotFound }
func (driver *Agent) ClearQueue(string, string)                 {}
func (driver *Agent) SendNext(string, string) error             { return agent.ErrQueueEmpty }

// Adopt is for chats another program also writes to, which these are not.
func (driver *Agent) Adopt(string, string) {}

func (driver *Agent) Files(string, string) ([]string, error) { return []string{}, nil }

func (driver *Agent) UsageLimits() (agent.PlanLimits, error) {
	return agent.PlanLimits{}, errors.New(driver.manifest.Name + " does not report plan limits")
}

func (chat *session) isWorking() bool {
	chat.mutex.Lock()
	defer chat.mutex.Unlock()
	return chat.working
}
