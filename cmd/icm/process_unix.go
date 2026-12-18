//go:build !windows

package main

import "syscall"

// isProcessAlive reports whether a process with this PID exists. Signal 0
// performs the permission and existence check without sending a signal.
func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}
