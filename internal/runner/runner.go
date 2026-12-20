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
	"tether/internal/store"
)

const (
	// A process with nothing to do is stopped after this long; the next message starts it again.
	idleTimeout = 30 * time.Minute
	// Claude Code exits by itself once its input closes; this is how long it gets before it is killed.
	stopGrace = 10 * time.Second
	// Enough of stderr to say why a process failed.
	stderrTailBytes = 2048
	// The typing preview is sent to the phone at most this often; the transcript has the full reply.
	previewInterval = 300 * time.Millisecond
	// Only the end of a long reply is previewed.
	maxPreviewBytes = 4096
)

var (
	ErrOutsideRoots   = errors.New("this folder is outside the folders Tether may run Claude in (allowedRoots in Tether's config.json)")
	ErrFolderMissing  = errors.New("the project folder no longer exists")
	ErrNotRunning     = errors.New("Tether is not running Claude for this session")
	ErrStopping       = errors.New("Claude is stopping for this session; try again in a moment")
	ErrStopped        = errors.New("Claude stopped for this session; send the message again")
	errUnknownRequest = "Tether does not handle this request"
)

// Attention is where the runner reports what its sessions do and holds tool requests for the phone
// (hooks.Hub in the app).
type Attention interface {
	HoldForPhone(ctx context.Context, input hooks.Input) (hooks.Decision, bool)
	SetActivity(project, session string, status hooks.Status)
	SetTetherProcess(project, session string, running bool)
	SetProblem(project, session, message string)
	SetRun(project, session string, run hooks.Run)
	SetQueue(project, session string, queue hooks.QueueState)
}

type Runner struct {
	library      *sessions.Library
	attention    Attention
	store        *store.Store
	allowedRoots []string

	setupOnce   sync.Once
	claudePath  string
	environment []string
	setupError  error

	mutex     sync.Mutex
	processes map[string]*process // keyed "project/session"
	// runs holds each session's chosen settings and what its process last reported, keyed "project/session".
	runs          map[string]hooks.Run
	savedSettings map[string]time.Time // updated_at of explicit user choices, keyed "project/session"
	adopted       map[string]adoptedFile
	queues        map[string]*sessionQueue // in-memory message queues, keyed "project/session"

	capabilitiesMutex sync.Mutex
	capabilities      map[string]cachedCapabilities // keyed by folder

	usageMutex sync.Mutex
	usageCache *cachedUsage

	filesMutex sync.Mutex
	files      map[string]cachedFiles // keyed by folder
}

type adoptedFile struct {
	size    int64
	modTime time.Time
}

// New makes a runner; claudePath may be empty to look for claude the way the user's shell would.
func New(library *sessions.Library, attention Attention, allowedRoots []string, claudePath string) *Runner {
	return &Runner{
		library:       library,
		attention:     attention,
		allowedRoots:  allowedRoots,
		claudePath:    claudePath,
		processes:     map[string]*process{},
		runs:          map[string]hooks.Run{},
		savedSettings: map[string]time.Time{},
		adopted:       map[string]adoptedFile{},
		queues:        map[string]*sessionQueue{},
		capabilities:  map[string]cachedCapabilities{},
		files:         map[string]cachedFiles{},
	}
}

// SetStore attaches the database and loads any persisted per-chat settings into memory and the hub.
func (runner *Runner) SetStore(database *store.Store) {
	runner.mutex.Lock()
	runner.store = database
	runner.mutex.Unlock()
	if database == nil {
		return
	}
	saved, err := database.AllChatRunSettings()
	if err != nil {
		log.Printf("load chat run settings: %v", err)
		return
	}
	type loadedRun struct {
		project, session string
		run              hooks.Run
	}
	var loaded []loadedRun
	runner.mutex.Lock()
	for _, entry := range saved {
		key := entry.ProjectID + "/" + entry.SessionID
		run := runner.runs[key]
		run.Model = entry.Model
		run.Mode = entry.Mode
		run.Effort = entry.Effort
		runner.runs[key] = run
		runner.savedSettings[key] = entry.UpdatedAt
		loaded = append(loaded, loadedRun{project: entry.ProjectID, session: entry.SessionID, run: run})
	}
	runner.mutex.Unlock()
	for _, item := range loaded {
		runner.attention.SetRun(item.project, item.session, item.run)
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

// ClaudeVersion returns the resolved claude executable path and its --version output.
func (runner *Runner) ClaudeVersion(ctx context.Context) (string, string, error) {
	if err := runner.setup(); err != nil {
		return runner.claudePath, "", err
	}
	command := exec.CommandContext(ctx, runner.claudePath, claudeManifest.Command.VersionArgs...)
	command.Env = runner.environment
	hideConsoleWindow(command)
	output, err := command.CombinedOutput()
	if err != nil {
		return runner.claudePath, "", err
	}
	return runner.claudePath, strings.TrimSpace(string(output)), nil
}

// ClaudeCommand returns the resolved claude executable path and child environment.
func (runner *Runner) ClaudeCommand() (string, []string, error) {
	if err := runner.setup(); err != nil {
		return "", nil, err
	}
	return runner.claudePath, append([]string(nil), runner.environment...), nil
}

// Send gives Claude a message in a session, starting a process for it when none runs. While Claude is
// working (or a paused queue already holds messages), the message is added to Tether's in-memory queue.
func (runner *Runner) Send(project, session string, message Message) error {
	if err := message.validate(); err != nil {
		return err
	}
	if err := runner.setup(); err != nil {
		return err
	}
	runner.Adopt(project, session)
	key := project + "/" + session
	runner.mutex.Lock()
	proc := runner.processes[key]
	if proc != nil && proc.current() == stateStopping {
		runner.mutex.Unlock()
		return ErrStopping
	}
	q := runner.queues[key]
	if (proc != nil && proc.current() == stateWorking) || (q != nil && len(q.items) > 0) {
		runner.enqueueLocked(key, message)
		snapshot := runner.queueSnapshotLocked(key)
		runner.mutex.Unlock()
		runner.attention.SetQueue(project, session, snapshot)
		return nil
	}
	var started bool
	if proc == nil {
		var err error
		proc, err = runner.start(project, session, false, runner.runs[key])
		if err != nil {
			runner.mutex.Unlock()
			return err
		}
		runner.processes[key] = proc
		started = true
	}
	proc.move(eventTurnStarted)
	runner.mutex.Unlock()

	if started {
		runner.attention.SetTetherProcess(project, session, true)
		go runner.follow(proc, proc.stdout)
	}
	return runner.deliverStarted(proc, message)
}

// NewSession starts a new chat in a project with the given settings and first message, and returns its ID.
func (runner *Runner) NewSession(project string, settings Settings, message Message) (string, error) {
	if err := message.validate(); err != nil {
		return "", err
	}
	if err := settings.validate(); err != nil {
		return "", err
	}
	session := newSessionID()
	runner.update(project, session, func(run *hooks.Run) {
		run.Model, run.Mode, run.Effort = settings.Model, settings.Mode, settings.Effort
	})
	proc, err := runner.processFor(project, session, true)
	if err != nil {
		runner.forget(project, session)
		return "", err
	}
	runner.saveSettings(project, session, settings)
	return session, runner.deliver(proc, message)
}

func (runner *Runner) deliver(proc *process, message Message) error {
	proc.move(eventTurnStarted)
	return runner.deliverStarted(proc, message)
}

func (runner *Runner) deliverStarted(proc *process, message Message) error {
	runner.attention.SetProblem(proc.project, proc.session, "")
	runner.attention.SetActivity(proc.project, proc.session, hooks.StatusWorking)
	return proc.write(newUserMessage(message))
}

// Configure changes a session's model, permission mode and effort. A running process gets the change
// at once; otherwise it applies when Claude next starts for the session.
func (runner *Runner) Configure(project, session string, settings Settings) error {
	if err := settings.validate(); err != nil {
		return err
	}
	runner.mutex.Lock()
	proc := runner.processes[project+"/"+session]
	runner.mutex.Unlock()
	if proc == nil {
		if _, err := runner.library.SessionPath(project, session); err != nil {
			return err
		}
		runner.Adopt(project, session)
	}
	var before hooks.Run
	runner.update(project, session, func(run *hooks.Run) {
		before = *run
		run.Model, run.Mode, run.Effort = settings.Model, settings.Mode, settings.Effort
	})
	runner.saveSettings(project, session, settings)
	if proc == nil || proc.current() == stateStopping {
		return nil
	}
	if settings.Model != before.Model {
		if err := proc.write(newControlRequest(setModelRequest{Subtype: "set_model", Model: orDefault(settings.Model)})); err != nil {
			return err
		}
	}
	if settings.Mode != before.Mode {
		if err := proc.write(newControlRequest(setModeRequest{Subtype: "set_permission_mode", Mode: orDefault(settings.Mode)})); err != nil {
			return err
		}
	}
	if settings.Effort != before.Effort && settings.Effort != "" {
		flags := flagSettingsRequest{Subtype: "apply_flag_settings", Settings: map[string]any{"effortLevel": settings.Effort}}
		if err := proc.write(newControlRequest(flags)); err != nil {
			return err
		}
	}
	return nil
}

// update changes a session's run record and tells the phone when it changed.
func (runner *Runner) update(project, session string, change func(run *hooks.Run)) {
	key := project + "/" + session
	runner.mutex.Lock()
	run := runner.runs[key]
	before := run
	change(&run)
	runner.runs[key] = run
	runner.mutex.Unlock()
	if run != before {
		runner.attention.SetRun(project, session, run)
	}
}

// forget drops the settings of a new chat that never started.
func (runner *Runner) forget(project, session string) {
	runner.mutex.Lock()
	delete(runner.runs, project+"/"+session)
	runner.mutex.Unlock()
	runner.attention.SetRun(project, session, hooks.Run{})
}

func (runner *Runner) saveSettings(project, session string, settings Settings) {
	now := time.Now()
	key := project + "/" + session
	runner.mutex.Lock()
	runner.savedSettings[key] = now
	database := runner.store
	runner.mutex.Unlock()
	if database == nil {
		return
	}
	if err := database.SetChatRunSettings(project, session, settings.Model, settings.Mode, settings.Effort, now); err != nil {
		log.Printf("save chat run settings for %s/%s: %v", project, session, err)
	}
}

// Adopt reads the session transcript's last turn and updates run settings when no Tether process is
// running and either nothing is saved or a newer non-Tether turn occurred.
func (runner *Runner) Adopt(project, session string) {
	key := project + "/" + session
	runner.mutex.Lock()
	if runner.processes[key] != nil {
		runner.mutex.Unlock()
		return
	}
	runner.mutex.Unlock()

	path, err := runner.library.SessionPath(project, session)
	if err != nil {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		return
	}

	runner.mutex.Lock()
	if runner.processes[key] != nil {
		runner.mutex.Unlock()
		return
	}
	if prev, ok := runner.adopted[key]; ok && prev.size == info.Size() && prev.modTime.Equal(info.ModTime()) {
		runner.mutex.Unlock()
		return
	}
	runner.mutex.Unlock()

	turn, err := runner.library.LastTurn(project, session)
	if err != nil {
		return
	}

	runner.mutex.Lock()
	if runner.processes[key] != nil {
		runner.mutex.Unlock()
		return
	}
	runner.adopted[key] = adoptedFile{size: info.Size(), modTime: info.ModTime()}

	savedAt, hasSaved := runner.savedSettings[key]
	adopt := !hasSaved || (turn.Entrypoint != claudeManifest.Environment.Set["CLAUDE_CODE_ENTRYPOINT"] && !turn.Timestamp.IsZero() && turn.Timestamp.After(savedAt))

	run := runner.runs[key]
	before := run
	if adopt {
		run.Model = validModel(turn.Model)
		run.Mode = validMode(turn.PermissionMode)
		run.Effort = validEffort(turn.Effort)
	}
	if run.ActiveModel == "" && turn.Model != "" {
		run.ActiveModel = turn.Model
	}
	runner.runs[key] = run
	changed := run != before
	runner.mutex.Unlock()

	// An older saved choice must not come back after a restart once a newer turn has replaced it.
	if adopt && hasSaved {
		runner.saveSettings(project, session, Settings{Model: run.Model, Mode: run.Mode, Effort: run.Effort})
	}
	if changed {
		runner.attention.SetRun(project, session, run)
	}
}

func validModel(model string) string {
	if model != "" && modelPattern.MatchString(model) {
		return model
	}
	return ""
}

func validMode(mode string) string {
	if allowedModes[mode] {
		return mode
	}
	return ""
}

func validEffort(effort string) string {
	if allowedEfforts[effort] {
		return effort
	}
	return ""
}

// Interrupt stops the turn Claude is working on, like Esc in Claude Code.
func (runner *Runner) Interrupt(project, session string) error {
	key := project + "/" + session
	runner.mutex.Lock()
	proc := runner.processes[key]
	if proc == nil || proc.current() == stateStopping {
		runner.mutex.Unlock()
		return ErrNotRunning
	}
	proc.interrupted = true
	var queueSnapshot *hooks.QueueState
	if q := runner.queues[key]; q != nil && len(q.items) > 0 && !q.paused {
		q.paused = true
		snap := q.snapshot()
		queueSnapshot = &snap
	}
	runner.mutex.Unlock()
	if queueSnapshot != nil {
		runner.attention.SetQueue(project, session, *queueSnapshot)
	}
	proc.cancelAsks()
	return proc.write(newControlRequest(subtypeOnly{Subtype: "interrupt"}))
}

// StopAll interrupts and stops every Claude process Tether currently runs, returning how many were stopped.
func (runner *Runner) StopAll() int {
	runner.mutex.Lock()
	procs := make([]*process, 0, len(runner.processes))
	for _, proc := range runner.processes {
		// A turn that ends while stopping must not pull the next message off the queue.
		proc.interrupted = true
		procs = append(procs, proc)
	}
	paused := map[string]hooks.QueueState{}
	for key, queue := range runner.queues {
		queue.paused = true
		paused[key] = queue.snapshot()
	}
	runner.mutex.Unlock()
	for key, snapshot := range paused {
		project, session, _ := strings.Cut(key, "/")
		runner.attention.SetQueue(project, session, snapshot)
	}
	stopped := 0
	for _, proc := range procs {
		if proc.current() == stateStopping {
			continue
		}
		proc.cancelAsks()
		_ = proc.write(newControlRequest(subtypeOnly{Subtype: "interrupt"}))
		runner.stop(proc)
		stopped++
	}
	return stopped
}

// processFor returns the session's process, starting one when none runs; fresh starts a new session.
func (runner *Runner) processFor(project, session string, fresh bool) (*process, error) {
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
	proc, err := runner.start(project, session, fresh, runner.runs[key])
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

func (runner *Runner) start(project, session string, fresh bool, run hooks.Run) (*process, error) {
	transcriptPath, err := runner.library.SessionPath(project, session)
	if fresh {
		transcriptPath, err = runner.library.NewSessionPath(project, session)
	}
	if err != nil {
		return nil, err
	}
	folder, err := runner.projectFolder(project)
	if err != nil {
		return nil, err
	}
	arguments := []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--permission-prompt-tool", "stdio"}
	arguments = append(arguments, startArguments(run)...)
	// "--resume=" keeps an ID that starts with "-" from reading as an option.
	if fresh {
		arguments = append(arguments, "--session-id="+session)
	} else {
		arguments = append(arguments, "--resume="+session)
	}
	command := exec.Command(runner.claudePath, arguments...)
	command.Dir = folder
	command.Env = runner.environment
	hideConsoleWindow(command)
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

// projectFolder is the project's folder, if Tether may run Claude there.
func (runner *Runner) projectFolder(project string) (string, error) {
	folder, err := runner.library.ProjectPath(project)
	if err != nil {
		return "", err
	}
	return runner.allowedFolder(folder)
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
		// The mode changes by itself too, for example when Claude leaves plan mode.
		var save *Settings
		runner.update(proc.project, proc.session, func(run *hooks.Run) {
			if message.PermissionMode != "" {
				if message.PermissionMode != run.Mode && allowedModes[message.PermissionMode] {
					save = &Settings{Model: run.Model, Mode: message.PermissionMode, Effort: run.Effort}
				}
				run.Mode = message.PermissionMode
			}
			if message.Subtype == "init" && message.Model != "" {
				run.ActiveModel = message.Model
			}
		})
		if save != nil {
			runner.saveSettings(proc.project, proc.session, *save)
		}
	case "stream_event":
		if message.ParentToolUseID == nil {
			runner.handleStream(proc, message.Event)
		}
	case "assistant":
		// The finished message is in the transcript now, so the preview of it goes.
		if message.ParentToolUseID == nil {
			runner.setPreview(proc, "")
		}
	case "result":
		turnError := message.IsError || (message.Subtype != "" && message.Subtype != "success")
		key := proc.key()
		runner.mutex.Lock()
		wasInterrupted := proc.interrupted
		proc.interrupted = false
		q := runner.queues[key]
		var next *queuedMessage
		var queueSnapshot *hooks.QueueState
		var becameIdle bool
		if q != nil && len(q.items) > 0 {
			if wasInterrupted || turnError || q.paused {
				if !q.paused {
					q.paused = true
					snap := q.snapshot()
					queueSnapshot = &snap
				}
				becameIdle = proc.move(eventTurnEnded) == stateIdle
			} else {
				popped := q.items[0]
				q.items = q.items[1:]
				if len(q.items) == 0 {
					delete(runner.queues, key)
				}
				next = &popped
				snap := runner.queueSnapshotLocked(key)
				queueSnapshot = &snap
			}
		} else {
			becameIdle = proc.move(eventTurnEnded) == stateIdle
		}
		runner.mutex.Unlock()

		if becameIdle {
			runner.attention.SetActivity(proc.project, proc.session, hooks.StatusIdle)
		}
		if queueSnapshot != nil {
			runner.attention.SetQueue(proc.project, proc.session, *queueSnapshot)
		}
		proc.idleTimer.Reset(idleTimeout)
		proc.preview = ""
		runner.update(proc.project, proc.session, func(run *hooks.Run) {
			run.Preview = ""
			// Helper models (titles, summaries) are listed too; the chat's own model sets the window.
			if usage, ok := message.ModelUsage[run.ActiveModel]; ok && usage.ContextWindow > 0 {
				run.ContextWindow = usage.ContextWindow
			}
		})
		if next != nil {
			if err := runner.deliverStarted(proc, next.message); err != nil {
				log.Printf("deliver queued message for %s: %v", key, err)
			}
		}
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

// handleStream follows the reply as Claude writes it: how full the context is, and a typing preview.
func (runner *Runner) handleStream(proc *process, raw json.RawMessage) {
	var event streamEvent
	if json.Unmarshal(raw, &event) != nil {
		return
	}
	switch event.Type {
	case "message_start":
		proc.preview = ""
		runner.update(proc.project, proc.session, func(run *hooks.Run) {
			run.ContextUsed = event.Message.Usage.contextSize()
			run.Preview = ""
		})
	case "content_block_delta":
		if event.Delta.Type != "text_delta" {
			return
		}
		proc.preview += event.Delta.Text
		if len(proc.preview) > maxPreviewBytes {
			proc.preview = proc.preview[len(proc.preview)-maxPreviewBytes:]
		}
		if time.Since(proc.previewSent) >= previewInterval {
			runner.setPreview(proc, proc.preview)
		}
	}
}

// setPreview is only called from the goroutine that reads the process's output.
func (runner *Runner) setPreview(proc *process, preview string) {
	proc.preview = preview
	proc.previewSent = time.Now()
	runner.update(proc.project, proc.session, func(run *hooks.Run) { run.Preview = strings.ToValidUTF8(preview, "") })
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
	var queueSnapshot *hooks.QueueState
	if q, ok := runner.queues[proc.key()]; ok && len(q.items) > 0 && !q.paused {
		q.paused = true
		snap := q.snapshot()
		queueSnapshot = &snap
	}
	runner.mutex.Unlock()
	if queueSnapshot != nil {
		runner.attention.SetQueue(proc.project, proc.session, *queueSnapshot)
	}
	runner.attention.SetTetherProcess(proc.project, proc.session, false)
	runner.attention.SetActivity(proc.project, proc.session, hooks.StatusIdle)
	runner.update(proc.project, proc.session, func(run *hooks.Run) { run.Preview = "" })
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

	// The reply being written and when the phone last saw it; used only by the output goroutine.
	preview     string
	previewSent time.Time

	mutex       sync.Mutex
	state       state
	interrupted bool
	asks        map[string]context.CancelFunc // tool requests waiting for the phone, by request ID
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
