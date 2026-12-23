//go:build !linux

package browser

import "syscall"

func browserSysProcAttr() *syscall.SysProcAttr { return nil }
