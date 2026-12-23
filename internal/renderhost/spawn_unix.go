//go:build !windows

package renderhost

import (
	"os/exec"
	"syscall"
)

// spawnDetached starts the daemon in its own session so it outlives the CLI
// that launched it and is not signalled with the launching terminal.
func spawnDetached(exe string, args []string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}
