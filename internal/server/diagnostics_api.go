package server

import (
	"context"
	"ducorin/internal/agent"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"ducorin/internal/auth"
	"ducorin/internal/hooks"
	"ducorin/internal/network"
	"ducorin/internal/notify"
)

// Version is Ducorin's reported version; release builds may override it via -ldflags.
var Version = "0.1.0"

const (
	diagnosticsLogLines    = 100
	diagnosticsLogMaxBytes = 64 * 1024
	claudeVersionTimeout   = 5 * time.Second
)

type DiagnosticStatus string

const (
	DiagnosticOK      DiagnosticStatus = "ok"
	DiagnosticWarning DiagnosticStatus = "warning"
	DiagnosticProblem DiagnosticStatus = "problem"
)

type DiagnosticCheck struct {
	ID      string           `json:"id"`
	Label   string           `json:"label"`
	Status  DiagnosticStatus `json:"status"`
	Detail  string           `json:"detail"`
	FixHint string           `json:"fixHint,omitempty"`
}

type DiagnosticsReport struct {
	GeneratedAt    time.Time            `json:"generatedAt"`
	Hostname       string               `json:"hostname"`
	Checks         []DiagnosticCheck    `json:"checks"`
	RecentFailures []notify.SendFailure `json:"recentFailures"`
	LogTail        []string             `json:"logTail"`
}

type diagnosticsAPI struct {
	server             *Server
	runner             agent.Agent
	notifier           *notify.Notifier
	certificates       *network.Certificates
	claudeSettingsPath string
	hookURL            string
	logPath            string
	tailscaleIP        func() string
}

func (api *diagnosticsAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/diagnostics", api.handleDiagnostics)
}

func (api *diagnosticsAPI) handleDiagnostics(writer http.ResponseWriter, request *http.Request) {
	checks := []DiagnosticCheck{
		api.checkDucorinVersion(),
	}
	checks = append(checks, api.checkAgents(request.Context())...)

	tailscaleCheck, tailscaleIP := api.checkTailscale()
	checks = append(checks, tailscaleCheck)
	checks = append(checks, api.checkCertificate(tailscaleIP))
	checks = append(checks, api.checkPushSubscriptions())
	checks = append(checks, api.checkQuietHours())
	failuresCheck, failures := api.checkRecentFailures()
	checks = append(checks, failuresCheck)

	logLines := readLogTail(api.logPath, diagnosticsLogLines)
	for i, line := range logLines {
		logLines[i] = redactLogLine(line)
	}

	writeJSON(writer, request, DiagnosticsReport{
		GeneratedAt:    time.Now(),
		Hostname:       auth.ComputerName(),
		Checks:         checks,
		RecentFailures: failures,
		LogTail:        logLines,
	})
}

// checkAgents has one check for each agent that is turned on; the hooks are Claude Code's alone.
func (api *diagnosticsAPI) checkAgents(ctx context.Context) []DiagnosticCheck {
	several, ok := api.runner.(agent.Multi)
	if !ok {
		return []DiagnosticCheck{api.checkClaude(ctx), api.checkHooks()}
	}
	var checks []DiagnosticCheck
	for _, each := range several.Agents() {
		manifest := each.Manifest()
		if manifest.Protocol == "claude" {
			checks = append(checks, api.checkClaude(ctx), api.checkHooks())
			continue
		}
		check := DiagnosticCheck{ID: manifest.ID, Label: manifest.Name, Status: DiagnosticOK}
		probeCtx, cancel := context.WithTimeout(ctx, claudeVersionTimeout)
		path, version, err := each.Version(probeCtx)
		cancel()
		switch {
		case errors.Is(err, agent.ErrNotInstalled):
			check.Status, check.Detail = DiagnosticProblem, err.Error()
			check.FixHint = "Install it, or turn this agent off in Settings > Add-ons."
		case version != "":
			check.Detail = fmt.Sprintf("%s (%s)", version, path)
		default:
			check.Detail = path
		}
		checks = append(checks, check)
	}
	if len(checks) == 0 {
		checks = []DiagnosticCheck{{ID: "agents", Label: "Coding agents", Status: DiagnosticProblem,
			Detail: "No agent is turned on", FixHint: "Turn one on in Settings > Add-ons on your computer."}}
	}
	return checks
}

func (api *diagnosticsAPI) checkDucorinVersion() DiagnosticCheck {
	return DiagnosticCheck{
		ID:     "ducorin",
		Label:  "Ducorin & OS",
		Status: DiagnosticOK,
		Detail: fmt.Sprintf("v%s · %s/%s", ducorinVersion(), runtime.GOOS, runtime.GOARCH),
	}
}

func ducorinVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return Version
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" && len(setting.Value) >= 7 {
			return fmt.Sprintf("%s (%s)", Version, setting.Value[:7])
		}
	}
	return Version
}

func (api *diagnosticsAPI) checkClaude(ctx context.Context) DiagnosticCheck {
	if api.runner == nil {
		return DiagnosticCheck{
			ID:      "claude",
			Label:   "Claude Code CLI",
			Status:  DiagnosticWarning,
			Detail:  "Runner not configured",
			FixHint: "Restart Ducorin to initialize the Claude Code runner.",
		}
	}
	probeCtx, cancel := context.WithTimeout(ctx, claudeVersionTimeout)
	defer cancel()
	path, version, err := api.runner.Version(probeCtx)
	if err != nil {
		return DiagnosticCheck{
			ID:      "claude",
			Label:   "Claude Code CLI",
			Status:  DiagnosticProblem,
			Detail:  err.Error(),
			FixHint: "Install Claude Code (the claude command) and ensure it is in your shell PATH, then restart Ducorin.",
		}
	}
	detail := path
	if version != "" {
		detail = fmt.Sprintf("%s (%s)", version, path)
	}
	return DiagnosticCheck{
		ID:     "claude",
		Label:  "Claude Code CLI",
		Status: DiagnosticOK,
		Detail: detail,
	}
}

func (api *diagnosticsAPI) checkHooks() DiagnosticCheck {
	if api.claudeSettingsPath == "" {
		return DiagnosticCheck{
			ID:      "hooks",
			Label:   "Claude Code hooks",
			Status:  DiagnosticWarning,
			Detail:  "Claude settings path unavailable",
			FixHint: "Check that your home directory is accessible, then connect Claude Code in Settings.",
		}
	}
	connected, err := hooks.Installed(api.claudeSettingsPath, api.hookURL)
	if err != nil {
		return DiagnosticCheck{
			ID:      "hooks",
			Label:   "Claude Code hooks",
			Status:  DiagnosticProblem,
			Detail:  err.Error(),
			FixHint: fmt.Sprintf("Check that %s is valid JSON and readable, then connect Claude Code in Settings.", api.claudeSettingsPath),
		}
	}
	if !connected {
		return DiagnosticCheck{
			ID:      "hooks",
			Label:   "Claude Code hooks",
			Status:  DiagnosticWarning,
			Detail:  fmt.Sprintf("Not connected in %s", api.claudeSettingsPath),
			FixHint: "Open Settings → Claude Code and click Connect so Ducorin receives permission requests and status updates.",
		}
	}
	return DiagnosticCheck{
		ID:     "hooks",
		Label:  "Claude Code hooks",
		Status: DiagnosticOK,
		Detail: fmt.Sprintf("Connected in %s", api.claudeSettingsPath),
	}
}

func (api *diagnosticsAPI) checkTailscale() (DiagnosticCheck, string) {
	ipFn := api.tailscaleIP
	if ipFn == nil {
		ipFn = network.TailscaleIPv4
	}
	ip := ipFn()
	if ip == "" {
		fixHint := "Start Tailscale on this computer to reach Ducorin from your phone."
		if api.server != nil {
			if problem := api.server.PhoneProblem(); problem != "" {
				fixHint = problem
			}
		}
		return DiagnosticCheck{
			ID:      "tailscale",
			Label:   "Tailscale address",
			Status:  DiagnosticWarning,
			Detail:  "Not connected",
			FixHint: fixHint,
		}, ""
	}
	detail := ip
	if api.server != nil {
		if phoneURL := api.server.PhoneURL(); phoneURL != "" {
			detail = fmt.Sprintf("%s (%s)", ip, phoneURL)
		}
	}
	return DiagnosticCheck{
		ID:     "tailscale",
		Label:  "Tailscale address",
		Status: DiagnosticOK,
		Detail: detail,
	}, ip
}

func (api *diagnosticsAPI) checkCertificate(tailscaleIP string) DiagnosticCheck {
	if api.certificates == nil {
		return DiagnosticCheck{
			ID:      "certificate",
			Label:   "HTTPS certificate",
			Status:  DiagnosticWarning,
			Detail:  "Certificate manager unavailable",
			FixHint: "Restart Ducorin to initialize HTTPS certificate checks.",
		}
	}
	if domain := api.certificates.Domain(); domain != "" {
		return DiagnosticCheck{
			ID:     "certificate",
			Label:  "HTTPS certificate",
			Status: DiagnosticOK,
			Detail: fmt.Sprintf("Active for %s", domain),
		}
	}
	if tailscaleIP == "" {
		return DiagnosticCheck{
			ID:      "certificate",
			Label:   "HTTPS certificate",
			Status:  DiagnosticWarning,
			Detail:  "Waiting for Tailscale",
			FixHint: "Connect Tailscale first so Ducorin can request an HTTPS certificate.",
		}
	}
	detail := api.certificates.Problem()
	if detail == "" {
		detail = "No HTTPS certificate yet"
	}
	// Without a certificate the phone is refused, so this is a problem, not a warning.
	return DiagnosticCheck{
		ID:      "certificate",
		Label:   "HTTPS certificate",
		Status:  DiagnosticProblem,
		Detail:  detail,
		FixHint: "Turn on HTTPS Certificates in the Tailscale admin console (DNS page). Ducorin checks again every minute.",
	}
}

func (api *diagnosticsAPI) checkPushSubscriptions() DiagnosticCheck {
	if api.notifier == nil {
		return DiagnosticCheck{
			ID:      "push_subscriptions",
			Label:   "Push subscriptions",
			Status:  DiagnosticWarning,
			Detail:  "Notifications unavailable",
			FixHint: "Restart Ducorin to initialize notifications.",
		}
	}
	count, err := api.notifier.ActiveSubscriptionCount()
	if err != nil {
		return DiagnosticCheck{
			ID:      "push_subscriptions",
			Label:   "Push subscriptions",
			Status:  DiagnosticProblem,
			Detail:  err.Error(),
			FixHint: "Check Ducorin's database file and permissions.",
		}
	}
	if count == 0 {
		return DiagnosticCheck{
			ID:      "push_subscriptions",
			Label:   "Push subscriptions",
			Status:  DiagnosticWarning,
			Detail:  "0 active devices",
			FixHint: "Open Ducorin on your phone over HTTPS and turn on notifications in Settings.",
		}
	}
	unit := "devices"
	if count == 1 {
		unit = "device"
	}
	return DiagnosticCheck{
		ID:     "push_subscriptions",
		Label:  "Push subscriptions",
		Status: DiagnosticOK,
		Detail: fmt.Sprintf("%d active %s", count, unit),
	}
}

func (api *diagnosticsAPI) checkQuietHours() DiagnosticCheck {
	if api.notifier == nil {
		return DiagnosticCheck{
			ID:     "quiet_hours",
			Label:  "Quiet hours",
			Status: DiagnosticOK,
			Detail: "Off",
		}
	}
	prefs := api.notifier.Preferences()
	if !prefs.QuietHoursEnabled {
		return DiagnosticCheck{
			ID:     "quiet_hours",
			Label:  "Quiet hours",
			Status: DiagnosticOK,
			Detail: "Off",
		}
	}
	if api.notifier.QuietHoursActive() {
		hint := "Quiet hours are currently silencing notifications. Adjust or turn off Quiet Hours in Settings → Notifications."
		if prefs.QuietHoursAllowNeedsYou {
			hint = "Quiet hours are currently silencing finished notifications ('needs you' notifications still come through). Adjust or turn off Quiet Hours in Settings → Notifications."
		}
		return DiagnosticCheck{
			ID:      "quiet_hours",
			Label:   "Quiet hours",
			Status:  DiagnosticWarning,
			Detail:  fmt.Sprintf("Active now (%s–%s)", prefs.QuietHoursStart, prefs.QuietHoursEnd),
			FixHint: hint,
		}
	}
	return DiagnosticCheck{
		ID:     "quiet_hours",
		Label:  "Quiet hours",
		Status: DiagnosticOK,
		Detail: fmt.Sprintf("Scheduled (%s–%s), not active now", prefs.QuietHoursStart, prefs.QuietHoursEnd),
	}
}

func (api *diagnosticsAPI) checkRecentFailures() (DiagnosticCheck, []notify.SendFailure) {
	if api.notifier == nil {
		return DiagnosticCheck{
			ID:     "notification_failures",
			Label:  "Notification delivery",
			Status: DiagnosticOK,
			Detail: "No recent failures",
		}, []notify.SendFailure{}
	}
	failures := api.notifier.RecentFailures()
	if len(failures) == 0 {
		return DiagnosticCheck{
			ID:     "notification_failures",
			Label:  "Notification delivery",
			Status: DiagnosticOK,
			Detail: "No recent failures",
		}, failures
	}
	unit := "failures"
	if len(failures) == 1 {
		unit = "failure"
	}
	latest := failures[0].Error
	if latest == "" && failures[0].Status != 0 {
		latest = fmt.Sprintf("HTTP %d", failures[0].Status)
	}
	return DiagnosticCheck{
		ID:      "notification_failures",
		Label:   "Notification delivery",
		Status:  DiagnosticWarning,
		Detail:  fmt.Sprintf("%d recent %s (latest: %s)", len(failures), unit, latest),
		FixHint: "Check your internet connection. If a phone subscription expired, turn notifications off and back on in Settings.",
	}, failures
}

func readLogTail(path string, maxLines int) []string {
	if path == "" || maxLines <= 0 {
		return []string{}
	}
	file, err := os.Open(path)
	if err != nil {
		return []string{}
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return []string{}
	}
	size := info.Size()
	if size == 0 {
		return []string{}
	}
	seeked := false
	if size > diagnosticsLogMaxBytes {
		if _, err := file.Seek(size-diagnosticsLogMaxBytes, io.SeekStart); err == nil {
			seeked = true
		}
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return []string{}
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if seeked && len(lines) > 1 {
		// Drop the partial line we landed in the middle of.
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines
}

var (
	querySecretPattern  = regexp.MustCompile(`(?i)([?&](?:token|secret|password|auth|key|code|access_token|api_key)=)[^\s&"']+`)
	bearerPattern       = regexp.MustCompile(`(?i)(Bearer\s+|Authorization:\s*\S+\s+)[A-Za-z0-9._~+/=-]{8,}`)
	kvSecretPattern     = regexp.MustCompile(`(?i)(\b(?:token|secret|password|passwd|api[_-]?key|auth[_-]?token|session[_-]?id|cookie)\s*[:=]\s*["']?)[^\s"',;&]{6,}`)
	prefixedKeyPattern  = regexp.MustCompile(`\b(?:sk-ant-[A-Za-z0-9_-]{10,}|(?:sk|pk|rk)-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9_]{16,}|xox[baprs]-[A-Za-z0-9-]{10,}|AIza[0-9A-Za-z_-]{20,})`)
	jwtPattern          = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`)
	longHexPattern      = regexp.MustCompile(`\b[0-9a-fA-F]{32,}\b`)
	emailAddressPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
)

func redactLogLine(line string) string {
	line = querySecretPattern.ReplaceAllString(line, "$1[REDACTED]")
	line = bearerPattern.ReplaceAllString(line, "$1[REDACTED]")
	line = kvSecretPattern.ReplaceAllString(line, "$1[REDACTED]")
	line = prefixedKeyPattern.ReplaceAllString(line, "[REDACTED]")
	line = jwtPattern.ReplaceAllString(line, "[REDACTED]")
	line = longHexPattern.ReplaceAllString(line, "[REDACTED]")
	line = emailAddressPattern.ReplaceAllString(line, "[REDACTED_EMAIL]")
	return line
}
