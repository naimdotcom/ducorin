package claude

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"tether/internal/agent"
	"time"
)

const (
	// Skills and commands change rarely; this keeps the list fresh without starting claude every time.
	capabilitiesLifetime = 10 * time.Minute
	capabilitiesTimeout  = 30 * time.Second
	usageLifetime        = 1 * time.Minute
)

// Commands that only make sense in the terminal's own interface.
var hiddenCommands = func() map[string]bool {
	hidden := map[string]bool{}
	if claudeManifest.Features.Commands != nil {
		for _, name := range claudeManifest.Features.Commands.Hide {
			hidden[name] = true
		}
	}
	return hidden
}()

type cachedCapabilities struct {
	capabilities agent.Capabilities
	at           time.Time
}

var errNoCapabilities = errors.New("Claude Code did not list its commands and models")

// Capabilities asks Claude Code what it offers in a project's folder, from a short-lived process that
// makes no API call and saves no session.
func (runner *Runner) Capabilities(project string) (agent.Capabilities, error) {
	if err := runner.setup(); err != nil {
		return agent.Capabilities{}, err
	}
	folder, err := runner.projectFolder(project)
	if err != nil {
		return agent.Capabilities{}, err
	}
	runner.capabilitiesMutex.Lock()
	defer runner.capabilitiesMutex.Unlock()
	if cached, ok := runner.capabilities[folder]; ok && time.Since(cached.at) < capabilitiesLifetime {
		return cached.capabilities, nil
	}
	capabilities, err := runner.askCapabilities(folder)
	if err != nil {
		return agent.Capabilities{}, err
	}
	runner.capabilities[folder] = cachedCapabilities{capabilities: capabilities, at: time.Now()}
	return capabilities, nil
}

func (runner *Runner) askCapabilities(folder string) (agent.Capabilities, error) {
	raw, err := runner.probeClaude(folder, nil, nil)
	if err != nil {
		return agent.Capabilities{}, err
	}
	var initialized initializeReply
	if err := json.Unmarshal(raw, &initialized); err != nil {
		return agent.Capabilities{}, err
	}
	return visibleCapabilities(initialized), nil
}

type cachedUsage struct {
	limits agent.PlanLimits
	at     time.Time
}

// UsageLimits asks Claude Code for the current subscription rate limits, cached briefly and with
// hooks disabled so the probe never triggers notifications.
func (runner *Runner) UsageLimits() (agent.PlanLimits, error) {
	if err := runner.setup(); err != nil {
		return agent.PlanLimits{}, err
	}
	runner.usageMutex.Lock()
	defer runner.usageMutex.Unlock()
	if runner.usageCache != nil && time.Since(runner.usageCache.at) < usageLifetime {
		return runner.usageCache.limits, nil
	}
	folder, err := os.UserHomeDir()
	if err != nil || folder == "" {
		folder = "."
	}
	raw, err := runner.probeClaude(
		folder,
		[]string{"--settings", `{"disableAllHooks":true}`},
		subtypeOnly{Subtype: "get_usage"},
	)
	if err != nil {
		return agent.PlanLimits{}, err
	}
	var limits agent.PlanLimits
	if err := json.Unmarshal(raw, &limits); err != nil {
		return agent.PlanLimits{}, err
	}
	runner.usageCache = &cachedUsage{limits: limits, at: time.Now()}
	return limits, nil
}

// probeClaude starts a short-lived claude process, sends initialize, and optionally sends a
// follow-up control request, returning the raw response JSON of the final request.
func (runner *Runner) probeClaude(folder string, extraArgs []string, followUp any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), capabilitiesTimeout)
	defer cancel()
	args := []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--no-session-persistence"}
	args = append(args, extraArgs...)
	command := exec.CommandContext(ctx, runner.claudePath, args...)
	command.Dir = folder
	command.Env = runner.environment
	agent.HideConsoleWindow(command)
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		return nil, err
	}
	defer command.Wait()
	defer cancel()
	defer stdin.Close()

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 16<<20)

	response, err := sendAndReadControl(stdin, scanner, subtypeOnly{Subtype: "initialize"})
	if err != nil {
		return nil, err
	}
	if followUp == nil {
		return response, nil
	}
	return sendAndReadControl(stdin, scanner, followUp)
}

func sendAndReadControl(stdin io.Writer, scanner *bufio.Scanner, payload any) (json.RawMessage, error) {
	request := newControlRequest(payload)
	encoded, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	if _, err := stdin.Write(append(encoded, '\n')); err != nil {
		return nil, err
	}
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
			return nil, errors.New("Claude Code: " + reply.Error)
		}
		return reply.Response, nil
	}
	return nil, errNoCapabilities
}

func visibleCapabilities(initialized initializeReply) agent.Capabilities {
	capabilities := agent.Capabilities{Commands: []agent.Command{}, Models: initialized.Models}
	if capabilities.Models == nil {
		capabilities.Models = []agent.Model{}
	}
	for _, command := range initialized.Commands {
		if strings.HasPrefix(command.Name, "_") || hiddenCommands[command.Name] {
			continue
		}
		capabilities.Commands = append(capabilities.Commands, command)
	}
	return capabilities
}
