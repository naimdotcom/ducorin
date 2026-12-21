package claude

import (
	"bufio"
	"context"
	"ducorin/internal/agent"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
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

var errNoCapabilities = errors.New("Claude Code did not list its commands and models")

// Capabilities is what Claude Code offers in a project's folder: the saved list, or asked from a
// short-lived process that makes no API call and saves no session.
func (runner *Runner) Capabilities(project string) (agent.Capabilities, error) {
	if err := runner.setup(); err != nil {
		return agent.Capabilities{}, err
	}
	folder, err := runner.projectFolder(project)
	if err != nil {
		return agent.Capabilities{}, err
	}
	return runner.capabilities.Get(claudeManifest.ID, folder, capabilitiesLifetime, func() (agent.Capabilities, error) {
		return runner.askCapabilities(folder)
	})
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

// UsageLimits returns the last subscription rate limits Claude Code reported. When they are older than
// usageLifetime they are asked for again in the background; only the very first call waits for claude.
func (runner *Runner) UsageLimits() (agent.PlanLimits, error) {
	if err := runner.setup(); err != nil {
		return agent.PlanLimits{}, err
	}
	runner.usageMutex.Lock()
	cached := runner.usageCache
	if cached != nil {
		if time.Since(cached.at) >= usageLifetime && !runner.usageRefreshing {
			runner.usageRefreshing = true
			go runner.refreshUsageLimits()
		}
		runner.usageMutex.Unlock()
		return cached.limits, nil
	}
	runner.usageMutex.Unlock()
	return runner.refreshUsageLimits()
}

func (runner *Runner) refreshUsageLimits() (agent.PlanLimits, error) {
	runner.usageAskMutex.Lock()
	defer runner.usageAskMutex.Unlock()
	runner.usageMutex.Lock()
	cached := runner.usageCache
	runner.usageMutex.Unlock()
	if cached != nil && time.Since(cached.at) < usageLifetime {
		return cached.limits, nil
	}
	limits, err := runner.askUsageLimits()
	runner.usageMutex.Lock()
	runner.usageRefreshing = false
	if err == nil {
		runner.usageCache = &cachedUsage{limits: limits, at: time.Now()}
	}
	runner.usageMutex.Unlock()
	if err != nil {
		log.Printf("ask Claude Code for plan limits: %v", err)
	}
	return limits, err
}

// askUsageLimits runs claude with hooks disabled, so the probe never triggers notifications.
func (runner *Runner) askUsageLimits() (agent.PlanLimits, error) {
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
