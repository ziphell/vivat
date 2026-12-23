//go:build windows

package renderhost

import "testing"

func TestPrepareDaemonProcessAssignsJob(t *testing.T) {
	prepareDaemonProcess()
	if daemonJobHandle == 0 {
		t.Fatal("daemon job object was not created/assigned")
	}
}
