package agent

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Agent is one coding agent that Ducorin can start and drive.
type Agent interface {
	Manifest() Manifest
	NewSession(project string, settings Settings, message Message) (string, error)
	Send(project, session string, message Message) error
	Interrupt(project, session string) error
	RemoveQueued(project, session, item string) error
	ClearQueue(project, session string)
	SendNext(project, session string) error
	Configure(project, session string, settings Settings) error
	Adopt(project, session string)
	Capabilities(project string) (Capabilities, error)
	Files(project, query string) ([]string, error)
	UsageLimits() (PlanLimits, error)
	StopAll() int
	// Version returns the agent's program path and what it reports as its version.
	Version(ctx context.Context) (string, string, error)
}

// Settings are how an agent runs a session; an empty field keeps the agent's own default.
type Settings struct {
	Model  string `json:"model"`
	Mode   string `json:"mode"`
	Effort string `json:"effort"`
	// Agent picks who runs a new chat; an existing chat keeps the agent it started with.
	Agent string `json:"agent,omitempty"`
}

// ErrNotInstalled matches any error made by NotInstalled.
var ErrNotInstalled = errors.New("the agent is not installed on this computer")

type notInstalledError string

func (message notInstalledError) Error() string        { return string(message) }
func (message notInstalledError) Is(target error) bool { return target == ErrNotInstalled }

// NotInstalled is an ErrNotInstalled that says which program is missing.
func NotInstalled(message string) error { return notInstalledError(message) }

var (
	ErrOutsideRoots  = errors.New("this folder is outside the folders Ducorin may run Claude in (allowedRoots in Ducorin's config.json)")
	ErrFolderMissing = errors.New("the project folder no longer exists")
	ErrNotRunning    = errors.New("Ducorin is not running Claude for this session")
	ErrStopping      = errors.New("Claude is stopping for this session; try again in a moment")
	ErrStopped       = errors.New("Claude stopped for this session; send the message again")
)

var (
	ErrQueueEmpty        = errors.New("there are no queued messages")
	ErrQueueItemNotFound = errors.New("queued message not found")
)

var ErrInvalidSettings = errors.New("unknown model, permission mode or effort level")

// Message is what the phone sends Claude: text, and pictures such as screenshots or photos.
type Message struct {
	Text   string  `json:"text"`
	Images []Image `json:"images"`
}

// Image is a picture as base64, the way the Messages API takes it.
type Image struct {
	MediaType string `json:"mediaType"`
	Data      string `json:"data"`
}

const (
	maxImages = 4
	// The Messages API refuses larger images.
	maxImageBytes = 5 << 20
)

var (
	ErrEmptyMessage = errors.New("the message is empty")
	ErrInvalidImage = fmt.Errorf("pictures must be PNG, JPEG, GIF or WebP, at most %d per message and %d MB each", maxImages, maxImageBytes>>20)
)

var imageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

func (message Message) Validate() error {
	if strings.TrimSpace(message.Text) == "" && len(message.Images) == 0 {
		return ErrEmptyMessage
	}
	if len(message.Images) > maxImages {
		return ErrInvalidImage
	}
	for _, image := range message.Images {
		if !imageTypes[image.MediaType] || base64.StdEncoding.DecodedLen(len(image.Data)) > maxImageBytes {
			return ErrInvalidImage
		}
		if _, err := base64.StdEncoding.DecodeString(image.Data); err != nil {
			return ErrInvalidImage
		}
	}
	return nil
}

type Command struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	ArgumentHint string `json:"argumentHint"`
}

type Model struct {
	Value                 string   `json:"value"`
	DisplayName           string   `json:"displayName"`
	Description           string   `json:"description"`
	SupportedEffortLevels []string `json:"supportedEffortLevels"`
	SupportsAutoMode      bool     `json:"supportsAutoMode"`
}

// Capabilities are the slash commands and models an agent offers in a project folder.
type Capabilities struct {
	Commands []Command `json:"commands"`
	Models   []Model   `json:"models"`
	// Modes is set by agents that report their own permission modes.
	Modes []Choice `json:"modes,omitempty"`
}

// RateLimitWindow is one utilization window (5-hour or 7-day) of a subscription.
type RateLimitWindow struct {
	Utilization float64 `json:"utilization"`
	ResetsAt    string  `json:"resets_at"`
}

// RateLimits holds the current subscription utilization windows.
type RateLimits struct {
	FiveHour *RateLimitWindow `json:"five_hour,omitempty"`
	SevenDay *RateLimitWindow `json:"seven_day,omitempty"`
}

// PlanLimits is the response an agent reports.
type PlanLimits struct {
	SubscriptionType    string     `json:"subscription_type"`
	RateLimitsAvailable bool       `json:"rate_limits_available"`
	RateLimits          RateLimits `json:"rate_limits"`
}

// Refusal is an error whose message is meant for the person using the phone.
type Refusal string

func (refusal Refusal) Error() string { return string(refusal) }

// OutsideChat is a chat an agent keeps that was started, or has grown, outside Ducorin.
type OutsideChat struct {
	Agent     string    `json:"agent"`
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Folder    string    `json:"-"`
	UpdatedAt time.Time `json:"updatedAt"`
	// Session is Ducorin's copy when there is one, which is then behind.
	Session string `json:"session,omitempty"`
}

// Importer is an agent whose own chats Ducorin can show and copy in.
type Importer interface {
	OutsideChats(project string) ([]OutsideChat, error)
	Import(project, chat string) (string, error)
}

// Importers is the Importer for several agents.
type Importers interface {
	OutsideChats(project string) []OutsideChat
	Import(agentID, project, chat string) (string, error)
}
