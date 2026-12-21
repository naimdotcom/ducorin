package network

import (
	"context"
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// TailscaleState is how far this computer is from letting a phone in, one setup step at a time.
type TailscaleState string

const (
	TailscaleNotInstalled TailscaleState = "notInstalled"
	TailscaleStopped      TailscaleState = "stopped"
	TailscaleNeedsLogin   TailscaleState = "needsLogin"
	TailscaleNoHTTPS      TailscaleState = "noHttps"
	TailscaleReady        TailscaleState = "ready"
)

const tailscaleStatusTimeout = 5 * time.Second

// CheckTailscale asks the Tailscale command for this computer's state. It does not look at Ducorin's
// own HTTPS certificate: TailscaleReady means Tailscale will issue one.
func CheckTailscale(ctx context.Context) TailscaleState {
	cli := tailscaleCLI()
	if cli == "" {
		return TailscaleNotInstalled
	}
	ctx, cancel := context.WithTimeout(ctx, tailscaleStatusTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, cli, "status", "--json")
	hideConsoleWindow(command)
	output, err := command.Output()
	if err != nil && len(output) == 0 {
		// The command exists but the Tailscale app or service isn't running.
		return TailscaleStopped
	}
	var status struct {
		BackendState string
		CertDomains  []string
		Self         struct{ DNSName string }
	}
	if json.Unmarshal(output, &status) != nil {
		return TailscaleStopped
	}
	return stateFromStatus(status.BackendState, status.CertDomains, status.Self.DNSName)
}

func stateFromStatus(backendState string, certDomains []string, dnsName string) TailscaleState {
	switch backendState {
	case "Running":
	case "NeedsLogin", "NeedsMachineAuth":
		return TailscaleNeedsLogin
	default:
		return TailscaleStopped
	}
	domain := strings.TrimSuffix(dnsName, ".")
	if domain == "" || !slices.Contains(certDomains, domain) {
		return TailscaleNoHTTPS
	}
	return TailscaleReady
}
