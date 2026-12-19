//go:build darwin

package secrets

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// itemNotFoundExitCode is the exit code of the security tool when the
// Keychain has no such item.
const itemNotFoundExitCode = 44

const keychainTimeout = 10 * time.Second

// keychain stores secrets as generic passwords of the login Keychain.
type keychain struct{}

// NewStore returns the Keychain store; the directory is unused on macOS.
func NewStore(_ string) Store {
	return keychain{}
}

func (keychain) Get(name string) (string, bool, error) {
	output, err := runSecurity("", "find-generic-password", "-s", serviceName, "-a", name, "-w")
	if isItemNotFound(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("reading %s from the Keychain: %w", name, err)
	}
	return strings.TrimRight(output, "\n"), true, nil
}

// Set sends the command on the standard input of the security tool, so the
// secret never shows in the process list.
func (keychain) Set(name string, value string) error {
	command := fmt.Sprintf("add-generic-password -U -s %s -a %s -w %s\n", quote(serviceName), quote(name), quote(value))
	if _, err := runSecurity(command, "-i"); err != nil {
		return fmt.Errorf("saving %s in the Keychain: %w", name, err)
	}
	return nil
}

func (keychain) Delete(name string) error {
	_, err := runSecurity("", "delete-generic-password", "-s", serviceName, "-a", name)
	if err != nil && !isItemNotFound(err) {
		return fmt.Errorf("removing %s from the Keychain: %w", name, err)
	}
	return nil
}

func runSecurity(input string, arguments ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), keychainTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, "/usr/bin/security", arguments...)
	command.Stdin = strings.NewReader(input)
	output, err := command.Output()
	return string(output), err
}

func isItemNotFound(err error) bool {
	var exitError *exec.ExitError
	return errors.As(err, &exitError) && exitError.ExitCode() == itemNotFoundExitCode
}

// quote writes a value as one argument of the interactive security tool.
func quote(value string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value)
	return `"` + escaped + `"`
}
