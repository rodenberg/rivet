//go:build linux

package power

import (
	"errors"
	"os/exec"
	"syscall"
)

// Supported tells whether this system can keep the computer awake.
const Supported = true

// KeepAwake asks logind to block idle sleep for as long as an inhibitor
// runs; it ends with this process.
func KeepAwake() (Release, error) {
	command := exec.Command("systemd-inhibit",
		"--what=idle:sleep", "--who=Overdrive", "--why=Agents are working", "--mode=block",
		"sleep", "infinity")
	command.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	return holdWhileRunning(command)
}

// TurnScreenOff turns the displays off through DPMS, on X11.
func TurnScreenOff() error {
	if _, err := exec.LookPath("xset"); err != nil {
		return errors.Join(ErrUnsupported, err)
	}
	return run("xset", "dpms", "force", "off")
}

// LockScreen asks logind to lock the session.
func LockScreen() error {
	return run("loginctl", "lock-session")
}

// Sleep suspends the computer.
func Sleep() error {
	return run("systemctl", "suspend")
}
