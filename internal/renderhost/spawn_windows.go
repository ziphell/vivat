//go:build windows

package renderhost

import (
	"os/exec"
	"syscall"
)

// spawnDetached starts the daemon process with no console window and lets it
// outlive the CLI that launched it.
func spawnDetached(exe string, args []string) error {
	const createNoWindow = 0x08000000
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd.Start()
}
