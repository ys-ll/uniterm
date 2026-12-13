//go:build windows

package jdbcbridge

import "syscall"

// hideWindowProcAttr hides the console window a spawned child process would
// otherwise flash on Windows.
func hideWindowProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true}
}
