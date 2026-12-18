//go:build windows

package main

import "syscall"

// isProcessAlive reports whether a process with this PID exists. Opening the
// process with query access fails for dead PIDs and for PIDs we cannot inspect.
func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	const processQueryLimitedInformation = 0x1000
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return false
	}
	_ = syscall.CloseHandle(h)
	return true
}
