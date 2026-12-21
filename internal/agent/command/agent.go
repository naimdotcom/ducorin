// Package command drives CLIs that take one message, print the reply and exit. It can't ask before
// tools run, so what the program may do is decided by its own arguments and settings.
package command

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"ducorin/internal/agent"
	"ducorin/internal/agent/shared"
	"ducorin/internal/hooks"
)

const (
	previewInterval = 300 * time.Millisecond
	maxPreviewBytes = 4096
	maxReplyBytes   = 1 << 20
	// How long a program's leftover children may keep its output open after it ends.
	outputWait = 2 * time.Second
)

const (
	errBusy      = agent.Refusal("this agent is still working; wait for it to finish or stop it")
	errNoResume  = agent.Refusal("this agent can't continue a chat; start a new one")
	errNoImages  = agent.Refusal("this agent does not take pictures")
	errNotOnChat = agent.Refusal("this is not one of this agent's chats")
	errBatchFile = agent.Refusal("this program is a Windows batch file, which can't take the message as an argument safely; remove {prompt} from the add-on so it is sent on standard input")
)

// Colours and cursor moves that CLIs print even into a pipe.
var terminalCodes = regexp.MustCompile(`\x1b(\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)|[@-_])`)

// Agent runs one process for each message.
type Agent struct {
	manifest agent.Manifest
	host     shared.Host

	setupOnce sync.Once
	path      string

	mutex   sync.Mutex
	running map[string]*turn // keyed "project/session"
}

var _ agent.Agent = (*Agent)(nil)

func New(manifest agent.Manifest, host shared.Host) *Agent {
	return &Agent{manifest: manifest, host: host, running: map[string]*turn{}}
}

func (driver *Agent) Manifest() agent.Manifest { return driver.manifest }

func (driver *Agent) loginPath() string {
	driver.setupOnce.Do(func() { driver.path = agent.LoginShellPath() })
	return driver.path
}

type turn struct {
	project, id string
	chat        shared.Transcript
	cancel      context.CancelFunc
	done        chan struct{}
	attention   shared.Attention

	mutex       sync.Mutex
	run         hooks.Run
	reply       []byte
	previewSent time.Time
}

// Write receives the program's standard output.
func (current *turn) Write(data []byte) (int, error) {
	current.mutex.Lock()
	current.reply = append(current.reply, data[:min(len(data), maxReplyBytes-len(current.reply))]...)
	if time.Since(current.previewSent) < previewInterval {
		current.mutex.Unlock()
		return len(data), nil
	}
	preview := clean(current.reply)
	current.run.Preview = strings.ToValidUTF8(preview[max(0, len(preview)-maxPreviewBytes):], "")
	current.previewSent = time.Now()
	run := current.run
	current.mutex.Unlock()
	current.attention.SetRun(current.project, current.id, run)
	return len(data), nil
}

func clean(output []byte) string {
	return strings.ToValidUTF8(strings.ReplaceAll(terminalCodes.ReplaceAllString(string(output), ""), "\r\n", "\n"), "")
}

// choose returns the wanted choice, or the first one, which is the add-on's default.
func choose(feature *agent.ChoiceFeature, wanted string) (string, error) {
	if feature == nil || len(feature.Choices) == 0 {
		if wanted != "" {
			return "", agent.ErrInvalidSettings
		}
		return "", nil
	}
	if wanted == "" {
		return feature.Choices[0].ID, nil
	}
	if !slices.ContainsFunc(feature.Choices, func(choice agent.Choice) bool { return choice.ID == wanted }) {
		return "", agent.ErrInvalidSettings
	}
	return wanted, nil
}

func (driver *Agent) resolve(settings agent.Settings) (hooks.Run, error) {
	features := driver.manifest.Features
	run := hooks.Run{Agent: driver.manifest.ID}
	var err error
	if run.Model, err = choose(features.Models, settings.Model); err != nil {
		return run, err
	}
	if run.Mode, err = choose(features.Modes, settings.Mode); err != nil {
		return run, err
	}
	if run.Effort, err = choose(features.Effort, settings.Effort); err != nil {
		return run, err
	}
	if run.Model != "" {
		index := slices.IndexFunc(features.Models.Choices, func(choice agent.Choice) bool { return choice.ID == run.Model })
		run.ActiveModel = features.Models.Choices[index].Label
	}
	return run, nil
}

// arguments fills the placeholders. The message is given on standard input when no argument asks for it.
func arguments(templates []string, run hooks.Run, session, folder, prompt string) (args []string, usesPrompt bool) {
	replacer := strings.NewReplacer("{prompt}", prompt, "{session}", session, "{model}", run.Model,
		"{mode}", run.Mode, "{effort}", run.Effort, "{folder}", folder)
	for _, template := range templates {
		usesPrompt = usesPrompt || strings.Contains(template, "{prompt}")
		arg := replacer.Replace(template)
		// A message starting with a dash must not be read as an option.
		if strings.HasPrefix(template, "{prompt}") && strings.HasPrefix(prompt, "-") {
			arg = " " + arg
		}
		args = append(args, arg)
	}
	return args, usesPrompt
}

func (driver *Agent) NewSession(project string, settings agent.Settings, message agent.Message) (string, error) {
	if err := validate(message); err != nil {
		return "", err
	}
	folder, err := driver.host.ProjectFolder(project)
	if err != nil {
		return "", err
	}
	run, err := driver.resolve(settings)
	if err != nil {
		return "", err
	}
	directory := filepath.Join(driver.host.ChatsRoot, project)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", err
	}
	id := shared.RandomID()
	chat := shared.Transcript{Path: filepath.Join(directory, id+".jsonl"), Cwd: folder, Agent: driver.manifest.Name}
	return id, driver.start(project, id, chat, run, message.Text, func() {
		chat.Append(map[string]any{"type": "agent-session", "agent": driver.manifest.ID, "agentSession": id})
		driver.host.SaveSettings(project, id, settings)
	})
}

func validate(message agent.Message) error {
	if len(message.Images) > 0 {
		return errNoImages
	}
	return message.Validate()
}

func (driver *Agent) Send(project, id string, message agent.Message) error {
	if err := validate(message); err != nil {
		return err
	}
	owner, _ := driver.host.Library.SessionAgent(project, id)
	if owner != driver.manifest.ID {
		return errNotOnChat
	}
	if !driver.manifest.Features.Resume {
		return errNoResume
	}
	path, err := driver.host.Library.SessionPath(project, id)
	if err != nil {
		return err
	}
	folder, err := driver.host.ProjectFolder(project)
	if err != nil {
		return err
	}
	run, err := driver.resolve(driver.host.SavedSettings(project, id))
	if err != nil {
		// The add-on's choices changed since this chat saved its own.
		if run, err = driver.resolve(agent.Settings{}); err != nil {
			return err
		}
	}
	chat := shared.Transcript{Path: path, Cwd: folder, Agent: driver.manifest.Name}
	return driver.start(project, id, chat, run, message.Text, func() {})
}

// start runs the program for one message. opened saves what a new chat needs, once the program runs.
func (driver *Agent) start(project, id string, chat shared.Transcript, run hooks.Run, prompt string, opened func()) error {
	program, err := agent.FindProgram(driver.manifest.Command.Name, driver.loginPath())
	if err != nil {
		return err
	}
	args, usesPrompt := arguments(driver.manifest.Command.Args, run, id, chat.Cwd, prompt)
	extension := strings.ToLower(filepath.Ext(program))
	if usesPrompt && runtime.GOOS == "windows" && (extension == ".cmd" || extension == ".bat") {
		return errBatchFile
	}

	ctx, cancel := context.WithCancel(context.Background())
	current := &turn{project: project, id: id, chat: chat, run: run, cancel: cancel, done: make(chan struct{}), attention: driver.host.Attention}
	key := project + "/" + id

	process := exec.CommandContext(ctx, program, args...)
	process.Dir = chat.Cwd
	process.Env = shared.Environment(driver.manifest.Environment, driver.loginPath())
	agent.HideConsoleWindow(process)
	agent.KillWithChildren(process)
	process.WaitDelay = outputWait
	if !usesPrompt {
		process.Stdin = strings.NewReader(prompt)
	}
	stderr := &shared.Tail{}
	process.Stdout, process.Stderr = current, stderr

	driver.mutex.Lock()
	if driver.running[key] != nil {
		driver.mutex.Unlock()
		cancel()
		return errBusy
	}
	driver.running[key] = current
	driver.mutex.Unlock()

	// Held so that no output is reported before the chat is saved and shown as working.
	current.mutex.Lock()
	defer current.mutex.Unlock()
	if err := process.Start(); err != nil {
		cancel()
		driver.forget(key)
		return agent.Refusal("start " + driver.manifest.Name + ": " + err.Error())
	}
	opened()
	chat.Message("user", []map[string]any{{"type": "text", "text": prompt}})
	attention := driver.host.Attention
	attention.SetDucorinProcess(project, id, true)
	attention.SetProblem(project, id, "")
	attention.SetRun(project, id, run)
	attention.SetActivity(project, id, hooks.StatusWorking)

	go func() {
		failure := process.Wait()
		// A child left holding the output open is not a failure of the program.
		if errors.Is(failure, exec.ErrWaitDelay) {
			failure = nil
		}
		driver.finish(key, current, failure, ctx.Err() != nil, stderr.LastLine())
		cancel()
		close(current.done)
	}()
	return nil
}

func (driver *Agent) forget(key string) {
	driver.mutex.Lock()
	defer driver.mutex.Unlock()
	delete(driver.running, key)
}

func (driver *Agent) finish(key string, current *turn, failure error, stopped bool, lastError string) {
	current.mutex.Lock()
	reply := strings.TrimSpace(clean(current.reply))
	current.run.Preview = ""
	run := current.run
	current.mutex.Unlock()
	if reply != "" {
		current.chat.Block("assistant", map[string]any{"type": "text", "text": reply})
	}
	driver.forget(key)

	attention := driver.host.Attention
	attention.SetRun(current.project, current.id, run)
	attention.SetDucorinProcess(current.project, current.id, false)
	switch {
	case stopped:
		attention.SetActivity(current.project, current.id, hooks.StatusIdle)
	case failure != nil:
		if lastError == "" {
			lastError = failure.Error()
		}
		attention.SetProblem(current.project, current.id, driver.manifest.Name+": "+lastError)
		attention.SetActivity(current.project, current.id, hooks.StatusIdle)
	default:
		attention.Handle(hooks.Input{Event: "Stop", SessionID: current.id, TranscriptPath: current.chat.Path, Cwd: current.chat.Cwd, LastAssistantMessage: reply})
	}
}

func (driver *Agent) Interrupt(project, id string) error {
	driver.mutex.Lock()
	current := driver.running[project+"/"+id]
	driver.mutex.Unlock()
	if current == nil {
		return agent.ErrNotRunning
	}
	current.cancel()
	return nil
}

// StopAll returns once the stopped replies are saved.
func (driver *Agent) StopAll() int {
	driver.mutex.Lock()
	open := make([]*turn, 0, len(driver.running))
	for _, current := range driver.running {
		open = append(open, current)
	}
	driver.mutex.Unlock()
	for _, current := range open {
		current.cancel()
		<-current.done
	}
	return len(open)
}

// Configure sets what the next message runs with.
func (driver *Agent) Configure(project, id string, settings agent.Settings) error {
	run, err := driver.resolve(settings)
	if err != nil {
		return err
	}
	driver.mutex.Lock()
	busy := driver.running[project+"/"+id] != nil
	driver.mutex.Unlock()
	driver.host.SaveSettings(project, id, settings)
	// A running reply keeps showing what it was started with.
	if !busy {
		driver.host.Attention.SetRun(project, id, run)
	}
	return nil
}

// Capabilities are the choices written in the add-on; no program is run for them.
func (driver *Agent) Capabilities(string) (agent.Capabilities, error) {
	features := driver.manifest.Features
	capabilities := agent.Capabilities{Commands: []agent.Command{}, Models: []agent.Model{}, Modes: []agent.Choice{}}
	efforts := []string{}
	if features.Effort != nil {
		for _, effort := range features.Effort.Choices {
			efforts = append(efforts, effort.ID)
		}
	}
	if features.Models != nil {
		for _, model := range features.Models.Choices {
			capabilities.Models = append(capabilities.Models, agent.Model{
				Value: model.ID, DisplayName: model.Label, Description: model.Description, SupportedEffortLevels: efforts,
			})
		}
	}
	if features.Modes != nil {
		capabilities.Modes = append(capabilities.Modes, features.Modes.Choices...)
	}
	if features.Commands != nil {
		for _, command := range features.Commands.Choices {
			capabilities.Commands = append(capabilities.Commands, agent.Command{Name: command.ID, Description: command.Description})
		}
	}
	return capabilities, nil
}

func (driver *Agent) Version(ctx context.Context) (string, string, error) {
	return shared.Version(ctx, driver.manifest, driver.loginPath())
}

// Messages are not queued for these agents, so there is never a queue to change.
func (driver *Agent) RemoveQueued(string, string, string) error { return agent.ErrQueueItemNotFound }
func (driver *Agent) ClearQueue(string, string)                 {}
func (driver *Agent) SendNext(string, string) error             { return agent.ErrQueueEmpty }

// Adopt is for chats another program also writes to, which these are not.
func (driver *Agent) Adopt(string, string) {}

func (driver *Agent) Files(string, string) ([]string, error) { return []string{}, nil }

func (driver *Agent) UsageLimits() (agent.PlanLimits, error) {
	return agent.PlanLimits{}, errors.New(driver.manifest.Name + " does not report plan limits")
}
