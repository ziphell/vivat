//go:build !windows

package renderhost

// prepareDaemonProcess is a no-op outside Windows; on Linux the browser child
// asks the kernel to be killed when its parent dies (see internal/browser).
func prepareDaemonProcess() {}
