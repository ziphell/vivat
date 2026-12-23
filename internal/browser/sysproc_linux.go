//go:build linux

package browser

import "syscall"

// browserSysProcAttr asks the kernel to kill the headless browser when the
// process that launched it dies (including a killed render daemon), so no
// orphaned Chromium lingers.
func browserSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
