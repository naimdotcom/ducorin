package runner

import (
	"errors"
	"regexp"

	"tether/internal/agent"
	"tether/internal/hooks"
)

// Settings are how Claude runs a session; an empty field keeps Claude Code's own default.
type Settings struct {
	Model  string `json:"model"`
	Mode   string `json:"mode"`
	Effort string `json:"effort"`
}

var ErrInvalidSettings = errors.New("unknown model, permission mode or effort level")

var claudeManifest = agent.Claude()

// bypassPermissions and dontAsk are left out on purpose: the phone never turns permission checks off.
var allowedModes = choiceIDSet(claudeManifest.Features.Modes)

var allowedEfforts = choiceIDSet(claudeManifest.Features.Effort)

func choiceIDSet(feature *agent.ChoiceFeature) map[string]bool {
	set := map[string]bool{}
	if feature == nil {
		return set
	}
	for _, choice := range feature.Choices {
		set[choice.ID] = true
	}
	return set
}

// Model names are aliases ("opus") or IDs ("claude-opus-4-8[1m]"); nothing that could read as an option.
var modelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._\[\]-]{0,79}$`)

func (settings Settings) validate() error {
	if settings.Model != "" && !modelPattern.MatchString(settings.Model) {
		return ErrInvalidSettings
	}
	if settings.Mode != "" && !allowedModes[settings.Mode] {
		return ErrInvalidSettings
	}
	if settings.Effort != "" && !allowedEfforts[settings.Effort] {
		return ErrInvalidSettings
	}
	return nil
}

// startArguments are the claude options for a session's chosen settings.
func startArguments(run hooks.Run) []string {
	var arguments []string
	if run.Model != "" {
		arguments = append(arguments, "--model="+run.Model)
	}
	// A mode Claude reported but Tether does not offer (bypassPermissions from the user's own settings)
	// is not passed on: the process then starts in whatever mode those settings choose.
	if allowedModes[run.Mode] {
		arguments = append(arguments, "--permission-mode="+run.Mode)
	}
	if run.Effort != "" {
		arguments = append(arguments, "--effort="+run.Effort)
	}
	return arguments
}

func orDefault(value string) string {
	if value == "" {
		return "default"
	}
	return value
}
