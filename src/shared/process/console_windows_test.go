//go:build windows

package process

import (
	"os/exec"
	"testing"
)

func TestHideConsoleOnlyLeavesTheWindowOfTheProgramVisible(t *testing.T) {
	command := exec.Command("explorer")
	HideConsoleOnly(command)
	if command.SysProcAttr.HideWindow {
		t.Fatal("the window of the program is hidden")
	}
	if command.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatal("the program may open a console window")
	}
}
