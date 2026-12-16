//go:build !windows

package app

import (
	"os/exec"
	"syscall"
)

// detach lets the child outlive this process and its terminal.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// ownConsole is only meaningful on Windows.
func ownConsole() bool { return false }
