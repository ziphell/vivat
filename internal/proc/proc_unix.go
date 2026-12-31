//go:build !windows

package proc

import (
	"errors"
	"os"
	"strings"
	"syscall"
)

// DetachedSysProcAttr starts a helper in its own session so it survives the
// parent exiting.
func DetachedSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}

// Alive reports whether the pid is a live process.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// InContainer reports whether this process runs inside a container
// (Docker/Podman/Kubernetes). VIVAT_CONTAINER=1/0 overrides the detection.
func InContainer() bool {
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("VIVAT_CONTAINER"))); v != "" {
		return v == "1" || v == "true" || v == "yes"
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}
	if _, err := os.Stat("/run/.containerenv"); err == nil {
		return true
	}
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("container"))); v != "" && v != "none" {
		return true
	}
	if data, err := os.ReadFile("/proc/1/cgroup"); err == nil {
		s := strings.ToLower(string(data))
		for _, marker := range []string{"docker", "containerd", "kubepods", "lxc", "podman"} {
			if strings.Contains(s, marker) {
				return true
			}
		}
	}
	return false
}

// Terminate asks a process to exit gracefully (SIGTERM).
func Terminate(pid int) error {
	if pid <= 0 {
		return errors.New("invalid pid")
	}
	return syscall.Kill(pid, syscall.SIGTERM)
}
