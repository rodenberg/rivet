// Package power keeps the computer awake, turns its screen off, locks the
// session and puts the computer to sleep, with the tools of each system.
package power

import (
	"errors"
	"fmt"
	"os/exec"

	"rivet/src/shared/process"
)

// ErrUnsupported tells that the system offers no way to do what was asked.
var ErrUnsupported = errors.New("not supported on this system")

// Release ends what KeepAwake started.
type Release func()

// run starts a command of the system and waits for it.
func run(name string, arguments ...string) error {
	command := exec.Command(name, arguments...)
	process.HideConsoleWindow(command)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("running %s: %w: %s", name, err, output)
	}
	return nil
}

// holdWhileRunning starts a command that keeps the computer awake for as
// long as it runs, and returns what stops it.
func holdWhileRunning(command *exec.Cmd) (Release, error) {
	process.HideConsoleWindow(command)
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("starting %s: %w", command.Path, err)
	}
	done := make(chan struct{})
	go func() {
		_ = command.Wait()
		close(done)
	}()
	return func() {
		select {
		case <-done:
		default:
			_ = command.Process.Kill()
			<-done
		}
	}, nil
}
