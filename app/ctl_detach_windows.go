//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

const createNewConsole = 0x00000010

// configureDetached makes the spawned yehnote run in its own console window
// so the user can see its banner and Ctrl+C it independently from ctl.
func configureDetached(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: createNewConsole,
	}
}

// windowsProcessAlive uses OpenProcess + GetExitCodeProcess to check whether
// a PID is still running. Avoids spawning tasklist as a subprocess, which is
// unreliable when the parent is a windowsgui binary.
func windowsProcessAlive(pid int) bool {
	const (
		processQueryLimited = 0x1000
		stillActive         = 259
	)
	h, err := syscall.OpenProcess(processQueryLimited, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActive
}
