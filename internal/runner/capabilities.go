package runner

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"time"
)

const (
	// Skills and commands change rarely; this keeps the list fresh without starting claude every time.
	capabilitiesLifetime = 10 * time.Minute
	capabilitiesTimeout  = 30 * time.Second
)

// Commands that only make sense in the terminal's own interface.
var hiddenCommands = map[string]bool{"config": true, "heapdump": true}

// Capabilities are the slash commands and models Claude Code offers in a project folder.
type Capabilities struct {
	Commands []Command `json:"commands"`
	Models   []Model   `json:"models"`
}

type cachedCapabilities struct {
	capabilities Capabilities
	at           time.Time
}

var errNoCapabilities = errors.New("Claude Code did not list its commands and models")

// Capabilities asks Claude Code what it offers in a project's folder, from a short-lived process that
// makes no API call and saves no session.
func (runner *Runner) Capabilities(project string) (Capabilities, error) {
	if err := runner.setup(); err != nil {
		return Capabilities{}, err
	}
	folder, err := runner.projectFolder(project)
	if err != nil {
		return Capabilities{}, err
	}
	runner.capabilitiesMutex.Lock()
	defer runner.capabilitiesMutex.Unlock()
	if cached, ok := runner.capabilities[folder]; ok && time.Since(cached.at) < capabilitiesLifetime {
		return cached.capabilities, nil
	}
	capabilities, err := runner.askCapabilities(folder)
	if err != nil {
		return Capabilities{}, err
	}
	runner.capabilities[folder] = cachedCapabilities{capabilities: capabilities, at: time.Now()}
	return capabilities, nil
}

func (runner *Runner) askCapabilities(folder string) (Capabilities, error) {
	ctx, cancel := context.WithTimeout(context.Background(), capabilitiesTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, runner.claudePath,
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--no-session-persistence")
	command.Dir = folder
	command.Env = runner.environment
	stdin, err := command.StdinPipe()
	if err != nil {
		return Capabilities{}, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return Capabilities{}, err
	}
	if err := command.Start(); err != nil {
		return Capabilities{}, err
	}
	defer command.Wait()
	defer cancel()
	defer stdin.Close()

	request := newControlRequest(subtypeOnly{Subtype: "initialize"})
	encoded, _ := json.Marshal(request)
	if _, err := stdin.Write(append(encoded, '\n')); err != nil {
		return Capabilities{}, err
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 16<<20)
	for scanner.Scan() {
		var message incoming
		if json.Unmarshal(scanner.Bytes(), &message) != nil || message.Type != "control_response" {
			continue
		}
		var reply controlReply
		if json.Unmarshal(message.Response, &reply) != nil || reply.RequestID != request.RequestID {
			continue
		}
		if reply.Subtype != "success" {
			return Capabilities{}, errors.New("Claude Code: " + reply.Error)
		}
		var initialized initializeReply
		if err := json.Unmarshal(reply.Response, &initialized); err != nil {
			return Capabilities{}, err
		}
		return visibleCapabilities(initialized), nil
	}
	return Capabilities{}, errNoCapabilities
}

func visibleCapabilities(initialized initializeReply) Capabilities {
	capabilities := Capabilities{Commands: []Command{}, Models: initialized.Models}
	if capabilities.Models == nil {
		capabilities.Models = []Model{}
	}
	for _, command := range initialized.Commands {
		if strings.HasPrefix(command.Name, "_") || hiddenCommands[command.Name] {
			continue
		}
		capabilities.Commands = append(capabilities.Commands, command)
	}
	return capabilities
}
