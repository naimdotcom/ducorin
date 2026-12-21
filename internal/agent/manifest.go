// Package agent parses and validates agent add-on manifests.
package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxManifestBytes = 64 * 1024

var (
	idPattern          = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	bareProgramPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	envNamePattern     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	choiceIDPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:@/\[\]-]{0,79}$`)
	argTokenPattern    = regexp.MustCompile(`\{[^}]*\}`)
)

var allowedArgTokens = map[string]bool{
	"{prompt}":  true,
	"{session}": true,
	"{model}":   true,
	"{mode}":    true,
	"{effort}":  true,
	"{folder}":  true,
}

// Modes with these in their name skip approvals, so they stay hidden even when an add-on forgets to say so.
var unsafeModeNames = []string{"full-access", "full_access", "fullaccess", "yolo", "bypass", "dangerously"}

// ForbiddenMode reports whether Ducorin must never offer or start a mode.
func ForbiddenMode(mode string, neverOffer []string) bool {
	lower := strings.ToLower(mode)
	return slices.Contains(neverOffer, mode) || slices.ContainsFunc(unsafeModeNames, func(name string) bool { return strings.Contains(lower, name) })
}

type Manifest struct {
	Format      int         `json:"format"`
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Icon        string      `json:"icon,omitempty"`
	Protocol    string      `json:"protocol"`
	Command     Program     `json:"command"`
	Environment Environment `json:"environment,omitempty"`
	Features    Features    `json:"features"`
	Notes       string      `json:"notes,omitempty"`
}

type Program struct {
	Name        string   `json:"name"`
	Args        []string `json:"args,omitempty"`
	VersionArgs []string `json:"versionArgs,omitempty"`
	Needs       []string `json:"needs,omitempty"`
	InstallHelp string   `json:"installHelp,omitempty"`
}

type Environment struct {
	Set    map[string]string `json:"set,omitempty"`
	Remove []string          `json:"remove,omitempty"`
}

type ChatFeature struct {
	Streaming bool `json:"streaming"`
}

type ImagesFeature struct {
	Types        []string `json:"types,omitempty"`
	MaxCount     int      `json:"maxCount,omitempty"`
	MaxMegabytes int      `json:"maxMegabytes,omitempty"`
}

type PermissionsFeature struct {
	AlwaysAllow bool `json:"alwaysAllow"`
}

type HistoryFeature struct {
	From string `json:"from"`
}

type UsageFeature struct {
	Cost       bool `json:"cost"`
	PlanLimits bool `json:"planLimits"`
}

type Choice struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

type ChoiceFeature struct {
	From       string   `json:"from"`
	Label      string   `json:"label,omitempty"`
	Choices    []Choice `json:"choices,omitempty"`
	NeverOffer []string `json:"neverOffer,omitempty"`
	Hide       []string `json:"hide,omitempty"`
}

type Features struct {
	Chat            *ChatFeature        `json:"chat,omitempty"`
	Images          *ImagesFeature      `json:"images,omitempty"`
	Stop            bool                `json:"stop,omitempty"`
	Resume          bool                `json:"resume,omitempty"`
	FileMentions    bool                `json:"fileMentions,omitempty"`
	Permissions     *PermissionsFeature `json:"permissions,omitempty"`
	Questions       bool                `json:"questions,omitempty"`
	Plans           bool                `json:"plans,omitempty"`
	History         *HistoryFeature     `json:"history,omitempty"`
	OutsideSessions bool                `json:"outsideSessions,omitempty"`
	Usage           *UsageFeature       `json:"usage,omitempty"`
	CommitMessages  bool                `json:"commitMessages,omitempty"`
	Models          *ChoiceFeature      `json:"models,omitempty"`
	Effort          *ChoiceFeature      `json:"effort,omitempty"`
	Modes           *ChoiceFeature      `json:"modes,omitempty"`
	Commands        *ChoiceFeature      `json:"commands,omitempty"`

	unavailable []string
}

func (features *Features) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return fmt.Errorf("features: must be an object")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("features: %w", err)
	}
	*features = Features{}
	for name, value := range raw {
		var err error
		switch name {
		case "chat":
			err = decodeStrict(value, &features.Chat)
		case "images":
			err = decodeStrict(value, &features.Images)
		case "stop":
			err = decodeStrict(value, &features.Stop)
		case "resume":
			err = decodeStrict(value, &features.Resume)
		case "fileMentions":
			err = decodeStrict(value, &features.FileMentions)
		case "permissions":
			err = decodeStrict(value, &features.Permissions)
		case "questions":
			err = decodeStrict(value, &features.Questions)
		case "plans":
			err = decodeStrict(value, &features.Plans)
		case "history":
			err = decodeStrict(value, &features.History)
		case "outsideSessions":
			err = decodeStrict(value, &features.OutsideSessions)
		case "usage":
			err = decodeStrict(value, &features.Usage)
		case "commitMessages":
			err = decodeStrict(value, &features.CommitMessages)
		case "models":
			err = decodeStrict(value, &features.Models)
		case "effort":
			err = decodeStrict(value, &features.Effort)
		case "modes":
			err = decodeStrict(value, &features.Modes)
		case "commands":
			err = decodeStrict(value, &features.Commands)
		default:
			features.unavailable = append(features.unavailable, name)
		}
		if err != nil {
			return fmt.Errorf("features.%s: %w", name, err)
		}
	}
	slices.Sort(features.unavailable)
	return nil
}

func decodeStrict(raw json.RawMessage, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

// Parse decodes and validates a JSON agent manifest.
func Parse(data []byte) (Manifest, error) {
	if len(data) > maxManifestBytes {
		return Manifest{}, fmt.Errorf("manifest: exceeds %d byte limit", maxManifestBytes)
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return Manifest{}, fmt.Errorf("manifest: expected a JSON object")
	}

	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("manifest: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return Manifest{}, fmt.Errorf("manifest: unexpected data after JSON object")
	}

	if err := validateManifest(manifest); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// UnavailableFeatures returns the sorted names of features in the manifest that Ducorin does not know.
func (manifest Manifest) UnavailableFeatures() []string {
	if len(manifest.Features.unavailable) == 0 {
		return nil
	}
	return slices.Clone(manifest.Features.unavailable)
}

func validateManifest(manifest Manifest) error {
	if manifest.Format != 1 {
		return fmt.Errorf("format: must be 1, got %d", manifest.Format)
	}
	if !idPattern.MatchString(manifest.ID) {
		return fmt.Errorf("id: must match ^[a-z0-9][a-z0-9-]{0,39}$")
	}
	if manifest.Name == "" || utf8.RuneCountInString(manifest.Name) > 60 {
		return fmt.Errorf("name: must be 1 to 60 characters")
	}
	if manifest.Icon != "" && !idPattern.MatchString(manifest.Icon) {
		return fmt.Errorf("icon: must match ^[a-z0-9][a-z0-9-]{0,39}$")
	}
	switch manifest.Protocol {
	case "claude", "acp", "command":
	default:
		return fmt.Errorf("protocol: must be \"claude\", \"acp\", or \"command\"")
	}
	if err := validateCommand(manifest.Command); err != nil {
		return err
	}
	if err := validateEnvironment(manifest.Environment); err != nil {
		return err
	}
	if err := validateFeatures(manifest.Protocol, manifest.Features); err != nil {
		return err
	}
	return validatePlaceholders(manifest)
}

// validatePlaceholders checks that Ducorin has a value for everything the arguments ask for.
func validatePlaceholders(manifest Manifest) error {
	used := map[string]bool{}
	for _, arg := range manifest.Command.Args {
		for _, token := range argTokenPattern.FindAllString(arg, -1) {
			used[token] = true
		}
	}
	if manifest.Protocol != "command" {
		if len(used) > 0 {
			return fmt.Errorf("command.args: placeholders only work with protocol \"command\"")
		}
		return nil
	}
	features := manifest.Features
	for _, entry := range []struct {
		token, feature string
		present        bool
	}{
		{"{model}", "models", features.Models != nil},
		{"{mode}", "modes", features.Modes != nil},
		{"{effort}", "effort", features.Effort != nil},
	} {
		if used[entry.token] && !entry.present {
			return fmt.Errorf("command.args: %s needs features.%s with choices", entry.token, entry.feature)
		}
	}
	if features.Resume && !used["{session}"] {
		return fmt.Errorf("features.resume: protocol \"command\" needs {session} in command.args to continue a chat")
	}
	if features.Images != nil {
		return fmt.Errorf("features.images: protocol \"command\" cannot send pictures")
	}
	return nil
}

func validateCommand(command Program) error {
	if !validCommandName(command.Name) {
		return fmt.Errorf("command.name: must be a bare program name or absolute path")
	}
	if command.InstallHelp != "" && !strings.HasPrefix(command.InstallHelp, "https://") {
		return fmt.Errorf("command.installHelp: must be an https:// link")
	}
	for _, need := range command.Needs {
		if !validCommandName(need) {
			return fmt.Errorf("command.needs: %q must be a bare program name or absolute path", need)
		}
	}
	for _, arg := range command.Args {
		if hasDisallowedArgChars(arg) {
			return fmt.Errorf("command.args: contains disallowed character or sequence")
		}
		for _, token := range argTokenPattern.FindAllString(arg, -1) {
			if !allowedArgTokens[token] {
				return fmt.Errorf("command.args: unsupported placeholder %s", token)
			}
		}
	}
	for _, arg := range command.VersionArgs {
		if hasDisallowedArgChars(arg) {
			return fmt.Errorf("command.versionArgs: contains disallowed character or sequence")
		}
	}
	return nil
}

func validCommandName(name string) bool {
	if name == "" {
		return false
	}
	return bareProgramPattern.MatchString(name) || filepath.IsAbs(name)
}

func hasDisallowedArgChars(arg string) bool {
	return strings.Contains(arg, "$(") || strings.ContainsAny(arg, ";|&`><\n\r\x00")
}

func validateEnvironment(environment Environment) error {
	for name := range environment.Set {
		if !envNamePattern.MatchString(name) {
			return fmt.Errorf("environment.set: invalid variable name %q", name)
		}
		if isProtectedEnvVar(name) {
			return fmt.Errorf("environment.set: cannot set protected variable %q", name)
		}
	}
	for _, name := range environment.Remove {
		if !envNamePattern.MatchString(name) {
			return fmt.Errorf("environment.remove: invalid variable name %q", name)
		}
	}
	return nil
}

func isProtectedEnvVar(name string) bool {
	upper := strings.ToUpper(name)
	return upper == "PATH" ||
		upper == "HOME" ||
		upper == "NODE_OPTIONS" ||
		strings.HasPrefix(upper, "DYLD_") ||
		strings.HasPrefix(upper, "LD_") ||
		strings.HasSuffix(upper, "_PROXY")
}

func validateFeatures(protocol string, features Features) error {
	if features.History != nil {
		if features.History.From != "agent" && features.History.From != "file" {
			return fmt.Errorf("features.history.from: must be \"agent\" or \"file\"")
		}
	}

	choiceFeatures := []struct {
		name    string
		feature *ChoiceFeature
	}{
		{"models", features.Models},
		{"effort", features.Effort},
		{"modes", features.Modes},
		{"commands", features.Commands},
	}
	for _, entry := range choiceFeatures {
		if entry.feature == nil {
			continue
		}
		if err := validateChoiceFeature(protocol, entry.name, entry.feature); err != nil {
			return err
		}
	}

	if protocol == "command" && (features.Permissions != nil || features.Questions || features.Plans) {
		return fmt.Errorf("features: protocol \"command\" cannot ask for permissions, questions or plan approval")
	}

	if protocol != "claude" {
		if features.Usage != nil && (features.Usage.Cost || features.Usage.PlanLimits) {
			return fmt.Errorf("features.usage: only supported for protocol \"claude\"")
		}
		if features.OutsideSessions {
			return fmt.Errorf("features.outsideSessions: only supported for protocol \"claude\"")
		}
		if features.CommitMessages && protocol != "acp" {
			return fmt.Errorf("features.commitMessages: only supported for protocol \"claude\" or \"acp\"")
		}
	}
	return nil
}

func validateChoiceFeature(protocol, name string, feature *ChoiceFeature) error {
	if feature.From != "agent" && feature.From != "file" {
		return fmt.Errorf("features.%s.from: must be \"agent\" or \"file\"", name)
	}
	if protocol == "command" && feature.From == "agent" {
		return fmt.Errorf("features.%s.from: protocol \"command\" cannot use \"agent\"", name)
	}
	if feature.From == "file" && len(feature.Choices) == 0 {
		return fmt.Errorf("features.%s.choices: must not be empty when from is \"file\"", name)
	}
	for _, choice := range feature.Choices {
		if !choiceIDPattern.MatchString(choice.ID) {
			return fmt.Errorf("features.%s.choices: invalid choice id %q", name, choice.ID)
		}
		if slices.Contains(feature.NeverOffer, choice.ID) {
			return fmt.Errorf("features.%s.choices: choice %q is in neverOffer", name, choice.ID)
		}
		if protocol == "command" && name == "modes" && ForbiddenMode(choice.ID, nil) {
			return fmt.Errorf("features.modes.choices: %q skips approvals and is not allowed", choice.ID)
		}
		if protocol == "claude" && name == "modes" && (choice.ID == "bypassPermissions" || choice.ID == "dontAsk") {
			return fmt.Errorf("features.modes.choices: %q is not allowed for protocol \"claude\"", choice.ID)
		}
	}
	return nil
}
