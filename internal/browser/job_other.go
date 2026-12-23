//go:build !windows

package browser

func browserJobForProcess(int) uintptr { return 0 }

func closeBrowserJob(uintptr) {}
