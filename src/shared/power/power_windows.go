//go:build windows

package power

import (
	"fmt"
	"runtime"
	"time"

	"golang.org/x/sys/windows"
)

// Supported tells whether this system can keep the computer awake.
const Supported = true

// Values of the Windows API.
const (
	executionStateContinuous     = 0x80000000
	executionStateSystemRequired = 0x00000001
	broadcastWindow              = 0xffff
	systemCommandMessage         = 0x0112
	monitorPowerCommand          = 0xF170
	monitorOff                   = 2
)

// lockSettleDelay lets the lock screen show before the displays turn off,
// which would otherwise wake them again.
const lockSettleDelay = 500 * time.Millisecond

var (
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	user32                  = windows.NewLazySystemDLL("user32.dll")
	powrprof                = windows.NewLazySystemDLL("powrprof.dll")
	setThreadExecutionState = kernel32.NewProc("SetThreadExecutionState")
	postMessage             = user32.NewProc("PostMessageW")
	lockWorkStation         = user32.NewProc("LockWorkStation")
	setSuspendState         = powrprof.NewProc("SetSuspendState")
)

// KeepAwake keeps the system from sleeping, the display free to turn off.
// The state belongs to a thread: one is kept for it until the release.
func KeepAwake() (Release, error) {
	started := make(chan error)
	released := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(finished)
		result, _, err := setThreadExecutionState.Call(executionStateContinuous | executionStateSystemRequired)
		if result == 0 {
			started <- fmt.Errorf("keeping the system awake: %w", err)
			return
		}
		started <- nil
		<-released
		_, _, _ = setThreadExecutionState.Call(executionStateContinuous)
	}()
	if err := <-started; err != nil {
		return nil, err
	}
	return func() {
		close(released)
		<-finished
	}, nil
}

// TurnScreenOff turns the displays off.
func TurnScreenOff() error {
	time.Sleep(lockSettleDelay)
	result, _, err := postMessage.Call(broadcastWindow, systemCommandMessage, monitorPowerCommand, monitorOff)
	if result == 0 {
		return fmt.Errorf("turning the screen off: %w", err)
	}
	return nil
}

// LockScreen locks the session.
func LockScreen() error {
	if result, _, err := lockWorkStation.Call(); result == 0 {
		return fmt.Errorf("locking the screen: %w", err)
	}
	return nil
}

// Sleep puts the computer to sleep, not into hibernation.
func Sleep() error {
	if result, _, err := setSuspendState.Call(0, 0, 0); result == 0 {
		return fmt.Errorf("putting the computer to sleep: %w", err)
	}
	return nil
}
