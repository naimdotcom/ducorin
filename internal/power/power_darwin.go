// Package power keeps the computer from sleeping so Ducorin (and Claude) keep working while you are away.
package power

import (
	"os"
	"os/exec"
	"strconv"
	"sync"
)

var (
	mutex      sync.Mutex
	caffeinate *exec.Cmd
)

func Supported() bool { return true }

// KeepAwake runs macOS's own caffeinate: -i stops idle sleep, -s stops system sleep while on power,
// and -w ties it to Ducorin's process so it ends when Ducorin quits, even after a crash.
func KeepAwake(on bool) error {
	mutex.Lock()
	defer mutex.Unlock()
	if on && caffeinate == nil {
		command := exec.Command("/usr/bin/caffeinate", "-i", "-s", "-w", strconv.Itoa(os.Getpid()))
		if err := command.Start(); err != nil {
			return err
		}
		go command.Wait()
		caffeinate = command
	}
	if !on && caffeinate != nil {
		caffeinate.Process.Kill()
		caffeinate = nil
	}
	return nil
}
