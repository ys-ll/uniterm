//go:build !windows

package jdbcbridge

import "syscall"

// hideWindowProcAttr returns nil on non-Windows platforms: no SysProcAttr
// customization is needed (and the struct has no HideWindow field there).
func hideWindowProcAttr() *syscall.SysProcAttr { return nil }
