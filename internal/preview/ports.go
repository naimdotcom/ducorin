// Package preview lets the phone open a dev server running on this computer: it lists listening ports
// and forwards a logged-in phone's requests to the one it picked.
package preview

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrUnsupported means this system cannot list ports; the phone can still type one.
var ErrUnsupported = errors.New("listing ports is not supported on this system")

// Port is a TCP port a program of this user listens on.
type Port struct {
	Port    int    `json:"port"`
	Process string `json:"process"`
	PID     int    `json:"pid"`
	// Folder is the program's working folder, usually the project it serves; "" when unknown.
	Folder string `json:"folder"`
}

// Below this, ports belong to the system, not to dev servers.
const firstUserPort = 1024

const listTimeout = 5 * time.Second

// ListPorts lists ports this user's programs listen on, leaving out the ports in hidden (Ducorin's own).
func ListPorts(ctx context.Context, hidden ...int) ([]Port, error) {
	if runtime.GOOS == "windows" {
		return nil, ErrUnsupported
	}
	if _, err := exec.LookPath("lsof"); err != nil {
		return nil, ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	// lsof exits 1 when nothing matches, which is not an error here.
	output, err := exec.CommandContext(ctx, "lsof", "-nP", "-a", "-u", strconv.Itoa(os.Getuid()), "-iTCP", "-sTCP:LISTEN", "-Fpcn").Output()
	if err != nil && len(output) == 0 {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) && exitError.ExitCode() == 1 {
			return []Port{}, nil
		}
		return nil, fmt.Errorf("list listening ports: %w", err)
	}
	ports := parseListening(output, hidden)
	addFolders(ctx, ports)
	return ports, nil
}

// parseListening reads lsof's -F output: p<pid>, c<command>, then one n<address> per listening socket.
func parseListening(output []byte, hidden []int) []Port {
	seen := map[int]bool{}
	ports := []Port{}
	var pid int
	var process string
	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		value := line[1:]
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(value)
			process = ""
		case 'c':
			process = value
		case 'n':
			separator := strings.LastIndex(value, ":")
			if separator < 0 {
				continue
			}
			port, err := strconv.Atoi(value[separator+1:])
			if err != nil || port < firstUserPort || seen[port] || slices.Contains(hidden, port) {
				continue
			}
			seen[port] = true
			ports = append(ports, Port{Port: port, Process: process, PID: pid})
		}
	}
	slices.SortFunc(ports, func(a, b Port) int { return a.Port - b.Port })
	return ports
}

// addFolders asks lsof once for every program's working folder.
func addFolders(ctx context.Context, ports []Port) {
	if len(ports) == 0 {
		return
	}
	pids := make([]string, 0, len(ports))
	for _, port := range ports {
		pids = append(pids, strconv.Itoa(port.PID))
	}
	output, _ := exec.CommandContext(ctx, "lsof", "-a", "-d", "cwd", "-p", strings.Join(pids, ","), "-Fpn").Output()
	folders := map[int]string{}
	var pid int
	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(line[1:])
		case 'n':
			if filepath.IsAbs(line[1:]) {
				folders[pid] = line[1:]
			}
		}
	}
	for index := range ports {
		ports[index].Folder = folders[ports[index].PID]
	}
}
