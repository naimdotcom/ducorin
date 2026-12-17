package network

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// Without a certificate, look again often enough that turning HTTPS on in Tailscale shows up within a minute.
	missingRetryInterval = time.Minute
	// Tailscale certificates last 90 days; renew well before the end.
	renewBefore      = 14 * 24 * time.Hour
	renewalInterval  = 12 * time.Hour
	tailscaleTimeout = 2 * time.Minute
)

// Certificates holds the HTTPS certificate Tailscale issues for this machine's *.ts.net name.
// Phones need HTTPS for notifications; Tailscale only issues one when HTTPS is enabled for the tailnet.
type Certificates struct {
	certFile, keyFile string
	refreshing        atomic.Bool

	mutex       sync.Mutex
	certificate *tls.Certificate
	domain      string
	expires     time.Time
	lastAttempt time.Time
	lastError   string
}

func NewCertificates(dir string) *Certificates {
	certificates := &Certificates{
		certFile: filepath.Join(dir, "tailscale.crt"),
		keyFile:  filepath.Join(dir, "tailscale.key"),
	}
	if domain, err := certificates.load(); err == nil {
		log.Printf("loaded HTTPS certificate for %s", domain)
	}
	return certificates
}

// Domain is the *.ts.net name the certificate is for, or "" when there is none.
func (certificates *Certificates) Domain() string {
	certificates.mutex.Lock()
	defer certificates.mutex.Unlock()
	return certificates.domain
}

// Problem explains why there is no certificate, for the settings page.
func (certificates *Certificates) Problem() string {
	certificates.mutex.Lock()
	defer certificates.mutex.Unlock()
	return certificates.lastError
}

func (certificates *Certificates) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	certificates.mutex.Lock()
	defer certificates.mutex.Unlock()
	if certificates.certificate == nil {
		return nil, errors.New("no certificate")
	}
	return certificates.certificate, nil
}

// Refresh gets or renews the certificate when due. It returns at once when nothing is due or another
// refresh is running, so it is safe to call from a frequent poll.
func (certificates *Certificates) Refresh() {
	if !certificates.due() || !certificates.refreshing.CompareAndSwap(false, true) {
		return
	}
	defer certificates.refreshing.Store(false)
	err := certificates.fetch()
	certificates.mutex.Lock()
	certificates.lastAttempt = time.Now()
	certificates.lastError = ""
	if err != nil {
		certificates.lastError = err.Error()
	}
	certificates.mutex.Unlock()
	if err != nil {
		log.Printf("HTTPS certificate: %v", err)
	}
}

func (certificates *Certificates) due() bool {
	certificates.mutex.Lock()
	defer certificates.mutex.Unlock()
	since := time.Since(certificates.lastAttempt)
	if certificates.certificate == nil {
		return since >= missingRetryInterval
	}
	return since >= renewalInterval && time.Until(certificates.expires) < renewBefore
}

var errHTTPSDisabled = errors.New("HTTPS certificates are not enabled for this tailnet")

func (certificates *Certificates) fetch() error {
	cli := tailscaleCLI()
	if cli == "" {
		return errors.New("tailscale command not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), tailscaleTimeout)
	defer cancel()

	statusCmd := exec.CommandContext(ctx, cli, "status", "--json")
	hideConsoleWindow(statusCmd)
	output, err := statusCmd.Output()
	if err != nil {
		return err
	}
	var status struct {
		CertDomains []string
		Self        struct{ DNSName string }
	}
	if err := json.Unmarshal(output, &status); err != nil {
		return err
	}
	domain := strings.TrimSuffix(status.Self.DNSName, ".")
	if domain == "" || !slices.Contains(status.CertDomains, domain) {
		certificates.clear()
		return errHTTPSDisabled
	}

	// Tailscale writes the files itself; tighten them because the key must stay private.
	command := exec.CommandContext(ctx, cli, "cert", "--cert-file", certificates.certFile, "--key-file", certificates.keyFile, domain)
	hideConsoleWindow(command)
	if combined, err := command.CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(string(combined)))
	}
	os.Chmod(certificates.keyFile, 0o600)
	os.Chmod(certificates.certFile, 0o600)
	loaded, err := certificates.load()
	if err != nil {
		return err
	}
	if loaded != domain {
		return errors.New("certificate is for " + loaded + ", expected " + domain)
	}
	return nil
}

func (certificates *Certificates) load() (string, error) {
	pair, err := tls.LoadX509KeyPair(certificates.certFile, certificates.keyFile)
	if err != nil {
		return "", err
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return "", err
	}
	if len(leaf.DNSNames) == 0 || time.Now().After(leaf.NotAfter) {
		return "", errors.New("certificate expired or without a name")
	}
	certificates.mutex.Lock()
	defer certificates.mutex.Unlock()
	certificates.certificate = &pair
	certificates.domain = leaf.DNSNames[0]
	certificates.expires = leaf.NotAfter
	return certificates.domain, nil
}

func (certificates *Certificates) clear() {
	certificates.mutex.Lock()
	defer certificates.mutex.Unlock()
	certificates.certificate = nil
	certificates.domain = ""
}

// An app started from Finder gets a short PATH without /usr/local/bin, so look in the usual places too.
func tailscaleCLI() string {
	if path, err := exec.LookPath("tailscale"); err == nil {
		return path
	}
	candidates := []string{
		"/usr/local/bin/tailscale",
		"/opt/homebrew/bin/tailscale",
		"/Applications/Tailscale.app/Contents/MacOS/Tailscale",
		`C:\Program Files\Tailscale\tailscale.exe`,
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if dir := os.Getenv(env); dir != "" {
			candidates = append(candidates, filepath.Join(dir, "Tailscale", "tailscale.exe"))
		}
	}
	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}
