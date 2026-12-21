//go:build linux

package power

import (
	"io"
	"os/exec"
	"sync"
	"syscall"
)

var (
	mutex   sync.Mutex
	inhibit *exec.Cmd
	stdin   io.WriteCloser
)

func Supported() bool {
	_, err := exec.LookPath("systemd-inhibit")
	return err == nil
}

// KeepAwake holds a systemd-inhibit lock with a blocked child process; closing stdin or parent death ends it.
func KeepAwake(on bool) error {
	mutex.Lock()
	defer mutex.Unlock()
	if on && inhibit == nil {
		command := exec.Command(
			"systemd-inhibit",
			"--what=idle:sleep",
			"--who=Ducorin",
			"--why=Keep computer awake for Ducorin",
			"--mode=block",
			"cat",
		)
		command.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
		pipe, err := command.StdinPipe()
		if err != nil {
			return err
		}
		if err := command.Start(); err != nil {
			pipe.Close()
			return err
		}
		go command.Wait()
		inhibit = command
		stdin = pipe
	}
	if !on && inhibit != nil {
		stdin.Close()
		inhibit.Process.Kill()
		inhibit = nil
		stdin = nil
	}
	return nil
}
