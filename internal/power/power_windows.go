//go:build windows

package power

import (
	"runtime"
	"sync"
	"syscall"
)

const (
	esSystemRequired = 0x00000001
	esContinuous     = 0x80000000
)

var (
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	setThreadExecutionState = kernel32.NewProc("SetThreadExecutionState")

	mutex  sync.Mutex
	stopCh chan struct{}
	doneCh chan struct{}
)

func Supported() bool { return true }

// KeepAwake pins a dedicated OS thread with SetThreadExecutionState because Windows tracks
// execution state per thread.
func KeepAwake(on bool) error {
	mutex.Lock()
	defer mutex.Unlock()
	if on && stopCh == nil {
		stop := make(chan struct{})
		done := make(chan struct{})
		ready := make(chan error, 1)
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			defer close(done)
			r1, _, err := setThreadExecutionState.Call(uintptr(esContinuous | esSystemRequired))
			if r1 == 0 {
				ready <- err
				return
			}
			ready <- nil
			<-stop
			setThreadExecutionState.Call(uintptr(esContinuous))
		}()
		if err := <-ready; err != nil {
			<-done
			return err
		}
		stopCh = stop
		doneCh = done
	}
	if !on && stopCh != nil {
		close(stopCh)
		<-doneCh
		stopCh = nil
		doneCh = nil
	}
	return nil
}
