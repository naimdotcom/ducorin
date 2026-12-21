// Package shared holds what every protocol driver needs from the rest of Ducorin.
package shared

import (
	"context"
	"log"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"ducorin/internal/agent"
	"ducorin/internal/hooks"
	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

const tailBytes = 2048

// Host is what the drivers share with the rest of Ducorin.
type Host struct {
	Library   *sessions.Library
	Attention Attention
	Store     *store.Store
	// ChatsRoot is where chats are saved, one folder per project as under ~/.claude/projects.
	ChatsRoot    string
	AllowedRoots []string
	// Capabilities keeps what agents offer per folder; drivers make a memory-only one when it is nil.
	Capabilities *agent.CapabilitiesCache
}

// Attention is what a driver needs from hooks.Hub.
type Attention interface {
	HoldForPhone(ctx context.Context, input hooks.Input) (hooks.Decision, bool)
	Handle(input hooks.Input)
	SetActivity(project, session string, status hooks.Status)
	SetDucorinProcess(project, session string, running bool)
	SetProblem(project, session, message string)
	SetRun(project, session string, run hooks.Run)
}

// ProjectFolder is the project's folder, if agents may run there.
func (host Host) ProjectFolder(project string) (string, error) {
	folder, err := host.Library.ProjectPath(project)
	if err != nil {
		return "", err
	}
	return agent.AllowedFolder(folder, host.AllowedRoots)
}

func (host Host) SavedSettings(project, id string) agent.Settings {
	if host.Store == nil {
		return agent.Settings{}
	}
	saved, err := host.Store.AllChatRunSettings()
	if err != nil {
		log.Printf("load chat run settings: %v", err)
	}
	for _, each := range saved {
		if each.ProjectID == project && each.SessionID == id {
			return agent.Settings{Model: each.Model, Mode: each.Mode, Effort: each.Effort}
		}
	}
	return agent.Settings{}
}

func (host Host) SaveSettings(project, id string, settings agent.Settings) {
	if host.Store == nil {
		return
	}
	if err := host.Store.SetChatRunSettings(project, id, settings.Model, settings.Mode, settings.Effort, time.Now()); err != nil {
		log.Printf("save chat run settings for %s/%s: %v", project, id, err)
	}
}

// Environment is Ducorin's own, changed the way the manifest asks, with the given PATH.
func Environment(configured agent.Environment, path string) []string {
	var environment []string
	for _, variable := range os.Environ() {
		name, _, _ := strings.Cut(variable, "=")
		_, set := configured.Set[name]
		if !set && !strings.EqualFold(name, "PATH") && !slices.Contains(configured.Remove, name) {
			environment = append(environment, variable)
		}
	}
	for name, value := range configured.Set {
		environment = append(environment, name+"="+value)
	}
	return append(environment, "PATH="+path)
}

// Version returns the program's path and what it says its version is.
func Version(ctx context.Context, manifest agent.Manifest, path string) (string, string, error) {
	program, err := agent.FindProgram(manifest.Command.Name, path)
	if err != nil {
		return "", "", err
	}
	command := exec.CommandContext(ctx, program, manifest.Command.VersionArgs...)
	command.Env = Environment(manifest.Environment, path)
	agent.HideConsoleWindow(command)
	output, err := command.CombinedOutput()
	return program, strings.TrimSpace(string(output)), err
}

// Tail keeps the end of what a program writes to standard error.
type Tail struct {
	mutex sync.Mutex
	data  []byte
}

func (tail *Tail) Write(data []byte) (int, error) {
	tail.mutex.Lock()
	defer tail.mutex.Unlock()
	tail.data = append(tail.data, data...)
	tail.data = tail.data[max(0, len(tail.data)-tailBytes):]
	return len(data), nil
}

func (tail *Tail) LastLine() string {
	tail.mutex.Lock()
	defer tail.mutex.Unlock()
	lines := strings.Split(strings.TrimSpace(string(tail.data)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
