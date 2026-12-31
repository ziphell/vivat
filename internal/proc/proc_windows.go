//go:build windows

package proc

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// DetachedSysProcAttr starts a helper without a console and outside the
// parent's process group so it survives the parent exiting.
func DetachedSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x08000000, HideWindow: true}
}

// Alive reports whether the pid is a live process.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	const (
		processQueryLimitedInformation = 0x1000
		stillActive                    = 259
	)
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	openProcess := kernel32.NewProc("OpenProcess")
	getExitCodeProcess := kernel32.NewProc("GetExitCodeProcess")
	handle, _, _ := openProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if handle == 0 {
		return false
	}
	defer syscall.CloseHandle(syscall.Handle(handle))
	var code uint32
	ok, _, _ := getExitCodeProcess.Call(handle, uintptr(unsafe.Pointer(&code)))
	if ok == 0 {
		return false
	}
	return code == stillActive
}

// InContainer reports whether this process runs inside a container
// (Windows containers are rare; an explicit VIVAT_CONTAINER=1 opt-in is honoured).
func InContainer() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("VIVAT_CONTAINER")))
	return v == "1" || v == "true" || v == "yes"
}

// Terminate ends a process (Windows has no SIGTERM delivery for detached processes).
func Terminate(pid int) error {
	if pid <= 0 {
		return errors.New("invalid pid")
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}
