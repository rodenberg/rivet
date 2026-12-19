//go:build darwin

package power

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"

	"github.com/ebitengine/purego"
)

// Supported tells whether this system can keep the computer awake.
const Supported = true

// loginFramework holds SACLockScreenImmediate, what the Lock Screen item of
// the Apple menu calls.
const loginFramework = "/System/Library/PrivateFrameworks/login.framework/Versions/Current/login"

// KeepAwake keeps the system from sleeping while it is idle, the display
// free to turn off. caffeinate also ends with this process, should it crash.
func KeepAwake() (Release, error) {
	// -i: no idle sleep; -m: no disk sleep; -s: no sleep at all on mains power.
	return holdWhileRunning(exec.Command("/usr/bin/caffeinate", "-i", "-m", "-s", "-w", strconv.Itoa(os.Getpid())))
}

// TurnScreenOff puts the displays to sleep now.
func TurnScreenOff() error {
	return run("/usr/bin/pmset", "displaysleepnow")
}

// LockScreen shows the lock screen, as the Lock Screen item of the Apple menu.
func LockScreen() error {
	library, err := purego.Dlopen(loginFramework, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("loading the login framework: %w", err)
	}
	symbol, err := purego.Dlsym(library, "SACLockScreenImmediate")
	if err != nil {
		return fmt.Errorf("finding the lock of the screen: %w", err)
	}
	var lockScreen func() int32
	purego.RegisterFunc(&lockScreen, symbol)
	if result := lockScreen(); result != 0 {
		return fmt.Errorf("locking the screen: code %d", result)
	}
	return nil
}

// Sleep puts the computer to sleep now.
func Sleep() error {
	return run("/usr/bin/pmset", "sleepnow")
}
