// Package runner starts and drives Claude Code processes, so the phone can send messages to a session.
package runner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"tether/internal/hooks"
	"tether/internal/sessions"
)

const (
	// A process with nothing to do is stopped after this long; the next message starts it again.
	idleTimeout = 30 * time.Minute
	// Claude Code exits by itself once its input closes; this is how long it gets before it is killed.
	stopGrace = 10 * time.Second
	// Enough of stderr to say why a process failed.
	stderrTailBytes = 2048
)

var (
	ErrOutsideRoots   = errors.New("this folder is outside the folders Tether may run Claude in (allowedRoots in Tether's config.json)")
	ErrFolderMissing  = errors.New("the project folder no longer exists")
	ErrNotRunning     = errors.New("Tether is not running Claude for this session")
	ErrStopping       = errors.New("Claude is stopping for this session; try again in a moment")
	ErrStopped        = errors.New("Claude stopped for this session; send the message again")
	ErrEmptyMessage   = errors.New("the message is empty")
	errUnknownRequest = "Tether does not handle this request"
)

// Attention is where the runner reports what its sessions do and holds tool requests for the phone
// (hooks.Hub in the app).
type Attention interface {
	HoldForPhone(ctx context.Context, input hooks.Input) (hooks.Decision, bool)
	SetActivity(project, session string, status hooks.Status)
	SetTetherProcess(project, session string, running bool)
	SetProblem(project, session, message string)
}

type Runner struct {
	library      *sessions.Library
	attention    Attention
	allowedRoots []string

	setupOnce   sync.Once
	claudePath  string
	environment []string
	setupError  error

	mutex     sync.Mutex
	processes map[string]*process // keyed "project/session"
}

// New makes a runner; claudePath may be empty to look for claude the way the user's shell would.
func New(library *sessions.Library, attention Attention, allowedRoots []string, claudePath string) *Runner {
	return &Runner{
		library:      library,
		attention:    attention,
		allowedRoots: allowedRoots,
		claudePath:   claudePath,
		processes:    map[string]*process{},
	}
}

// setup finds claude and the environment once, on first use, because asking the login shell takes a moment.
func (runner *Runner) setup() error {
	runner.setupOnce.Do(func() {
		path := loginShellPath()
		runner.environment = childEnvironment(path)
		if runner.claudePath == "" {
			runner.claudePath, runner.setupError = findClaude(path)
		}
	})
	return runner.setupError
}

// Send gives Claude a message in a session, starting a process for it when none runs. While Claude is
// working, Claude Code queues the message itself.
func (runner *Runner) Send(project, session, text string) error {
	if strings.TrimSpace(text) == "" {
		return ErrEmptyMessage
	}
	proc, err := runner.processFor(project, session)
	if err != nil {
		return err
	}
	runner.attention.SetProblem(project, session, "")
	if proc.move(eventTurnStarted) == stateWorking {
		runner.attention.SetActivity(project, session, hooks.StatusWorking)
	}
	return proc.write(newUserMessage(text))
}

// Interrupt stops the turn Claude is working on, like Esc in Claude Code.
func (runner *Runner) Interrupt(project, session string) error {
	runner.mutex.Lock()
	proc := runner.processes[project+"/"+session]
	runner.mutex.Unlock()
	if proc == nil || proc.current() == stateStopping {
		return ErrNotRunning
	}
	proc.cancelAsks()
	return proc.write(newControlRequest(subtypeOnly{Subtype: "interrupt"}))
}

func (runner *Runner) processFor(project, session string) (*process, error) {
	if err := runner.setup(); err != nil {
		return nil, err
	}
	key := project + "/" + session
	runner.mutex.Lock()
	if proc, ok := runner.processes[key]; ok {
		runner.mutex.Unlock()
		if proc.current() == stateStopping {
			return nil, ErrStopping
		}
		return proc, nil
	}
	proc, err := runner.start(project, session)
	if err == nil {
		runner.processes[key] = proc
	}
	runner.mutex.Unlock()
	if err != nil {
		return nil, err
	}
	runner.attention.SetTetherProcess(project, session, true)
	go runner.follow(proc, proc.stdout)
	return proc, nil
}

func (runner *Runner) start(project, session string) (*process, error) {
	transcriptPath, err := runner.library.SessionPath(project, session)
	if err != nil {
		return nil, err
	}
	folder, err := runner.library.ProjectPath(project)
	if err != nil {
		return nil, err
	}
	folder, err = runner.allowedFolder(folder)
	if err != nil {
		return nil, err
	}
	// "--resume=" keeps an ID that starts with "-" from reading as an option.
	command := exec.Command(runner.claudePath,
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--permission-prompt-tool", "stdio", "--resume="+session)
	command.Dir = folder
	command.Env = runner.environment
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr := &tailBuffer{}
	command.Stderr = stderr
	if err := command.Start(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	proc := &process{
		project:        project,
		session:        session,
		transcriptPath: transcriptPath,
		folder:         folder,
		command:        command,
		stdin:          stdin,
		stdout:         stdout,
		stderr:         stderr,
		ctx:            ctx,
		cancel:         cancel,
		state:          stateIdle,
		asks:           map[string]context.CancelFunc{},
	}
	proc.idleTimer = time.AfterFunc(idleTimeout, func() { runner.stopIfIdle(proc) })
	return proc, nil
}

// allowedFolder resolves symlinks first, so a link inside an allowed root can't point outside it.
func (runner *Runner) allowedFolder(folder string) (string, error) {
	real, err := filepath.EvalSymlinks(folder)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrFolderMissing
	}
	if err != nil {
		return "", err
	}
	for _, root := range runner.allowedRoots {
		realRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		if real == realRoot || strings.HasPrefix(real, realRoot+string(filepath.Separator)) {
			return real, nil
		}
	}
	return "", ErrOutsideRoots
}

// follow reads the process's output until it ends, then cleans up after it.
func (runner *Runner) follow(proc *process, stdout io.Reader) {
	reader := bufio.NewReaderSize(stdout, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			runner.handle(proc, line)
		}
		if err != nil {
			break
		}
	}
	runner.exited(proc, proc.command.Wait())
}

func (runner *Runner) handle(proc *process, line []byte) {
	var message incoming
	if json.Unmarshal(line, &message) != nil {
		return
	}
	switch message.Type {
	case "system":
		// Claude Code announces every turn with an init message, queued messages included.
		if message.Subtype == "init" && proc.move(eventTurnStarted) == stateWorking {
			runner.attention.SetActivity(proc.project, proc.session, hooks.StatusWorking)
		}
	case "result":
		if proc.move(eventTurnEnded) == stateIdle {
			runner.attention.SetActivity(proc.project, proc.session, hooks.StatusIdle)
		}
		proc.idleTimer.Reset(idleTimeout)
	case "control_request":
		var request toolRequest
		json.Unmarshal(message.Request, &request)
		if request.Subtype != "can_use_tool" {
			proc.write(errorResponse(message.RequestID, errUnknownRequest))
			return
		}
		go runner.ask(proc, message.RequestID, request)
	case "control_cancel_request":
		proc.cancelAsk(message.RequestID)
	}
}

// ask holds a tool request for the phone and sends back the answer.
func (runner *Runner) ask(proc *process, requestID string, request toolRequest) {
	ctx, cancel := context.WithCancel(proc.ctx)
	defer cancel()
	proc.addAsk(requestID, cancel)
	defer proc.removeAsk(requestID)
	decision, answered := runner.attention.HoldForPhone(ctx, hooks.Input{
		SessionID:             proc.session,
		TranscriptPath:        proc.transcriptPath,
		Cwd:                   proc.folder,
		Event:                 "PermissionRequest",
		ToolName:              request.ToolName,
		ToolInput:             request.Input,
		PermissionSuggestions: request.PermissionSuggestions,
	})
	if proc.ctx.Err() != nil {
		return
	}
	if !answered {
		decision = hooks.Decision{Behavior: "deny", Message: "The request was withdrawn before anyone answered it in Tether."}
	}
	if decision.Behavior == "allow" && len(decision.UpdatedInput) == 0 {
		decision.UpdatedInput = request.Input
	}
	proc.write(decisionResponse(requestID, decision))
}

func (runner *Runner) stopIfIdle(proc *process) {
	if proc.idleAndQuiet() {
		runner.stop(proc)
	}
}

func (runner *Runner) stop(proc *process) {
	proc.move(eventStop)
	proc.stdin.Close()
	time.AfterFunc(stopGrace, func() {
		if proc.ctx.Err() == nil {
			proc.command.Process.Kill()
		}
	})
}

func (runner *Runner) exited(proc *process, waitError error) {
	stopping := proc.current() == stateStopping
	proc.cancel()
	proc.idleTimer.Stop()
	runner.mutex.Lock()
	if runner.processes[proc.key()] == proc {
		delete(runner.processes, proc.key())
	}
	runner.mutex.Unlock()
	runner.attention.SetTetherProcess(proc.project, proc.session, false)
	runner.attention.SetActivity(proc.project, proc.session, hooks.StatusIdle)
	if waitError != nil && !stopping {
		problem := lastLine(proc.stderr.String())
		if problem == "" {
			problem = waitError.Error()
		}
		log.Printf("claude for %s stopped: %v: %s", proc.key(), waitError, problem)
		runner.attention.SetProblem(proc.project, proc.session, "Claude stopped: "+problem)
	}
}

// state is what a process is doing. It changes only through move, which uses nextState.
type state string

const (
	stateIdle     state = "idle"
	stateWorking  state = "working"
	stateStopping state = "stopping"
)

type event int

const (
	eventTurnStarted event = iota
	eventTurnEnded
	eventStop
)

func nextState(current state, happened event) state {
	if current == stateStopping {
		return stateStopping
	}
	switch happened {
	case eventTurnStarted:
		return stateWorking
	case eventTurnEnded:
		return stateIdle
	default:
		return stateStopping
	}
}

type process struct {
	project, session, transcriptPath, folder string

	command *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.Reader
	stderr  *tailBuffer
	// ctx ends when the process does; tool requests waiting for the phone end with it.
	ctx       context.Context
	cancel    context.CancelFunc
	idleTimer *time.Timer

	writeMutex sync.Mutex

	mutex sync.Mutex
	state state
	asks  map[string]context.CancelFunc // tool requests waiting for the phone, by request ID
}

func (proc *process) key() string { return proc.project + "/" + proc.session }

func (proc *process) write(message any) error {
	encoded, err := json.Marshal(message)
	if err != nil {
		return err
	}
	proc.writeMutex.Lock()
	defer proc.writeMutex.Unlock()
	if _, err := proc.stdin.Write(append(encoded, '\n')); err != nil {
		return ErrStopped
	}
	return nil
}

// move applies an event and returns the new state, or "" when the state did not change.
func (proc *process) move(happened event) state {
	proc.mutex.Lock()
	defer proc.mutex.Unlock()
	next := nextState(proc.state, happened)
	if next == proc.state {
		return ""
	}
	proc.state = next
	return next
}

func (proc *process) current() state {
	proc.mutex.Lock()
	defer proc.mutex.Unlock()
	return proc.state
}

func (proc *process) idleAndQuiet() bool {
	proc.mutex.Lock()
	defer proc.mutex.Unlock()
	return proc.state == stateIdle && len(proc.asks) == 0
}

func (proc *process) addAsk(requestID string, cancel context.CancelFunc) {
	proc.mutex.Lock()
	proc.asks[requestID] = cancel
	proc.mutex.Unlock()
}

func (proc *process) removeAsk(requestID string) {
	proc.mutex.Lock()
	delete(proc.asks, requestID)
	proc.mutex.Unlock()
}

func (proc *process) cancelAsk(requestID string) {
	proc.mutex.Lock()
	cancel := proc.asks[requestID]
	proc.mutex.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (proc *process) cancelAsks() {
	proc.mutex.Lock()
	cancels := make([]context.CancelFunc, 0, len(proc.asks))
	for _, cancel := range proc.asks {
		cancels = append(cancels, cancel)
	}
	proc.mutex.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

// tailBuffer keeps the last stderrTailBytes written to it.
type tailBuffer struct {
	mutex sync.Mutex
	data  []byte
}

func (buffer *tailBuffer) Write(data []byte) (int, error) {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	buffer.data = append(buffer.data, data...)
	if extra := len(buffer.data) - stderrTailBytes; extra > 0 {
		buffer.data = buffer.data[extra:]
	}
	return len(data), nil
}

func (buffer *tailBuffer) String() string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return string(buffer.data)
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
