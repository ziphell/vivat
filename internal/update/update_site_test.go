package update

import "testing"

func TestDefaultChannelNamePreset(t *testing.T) {
	old := DefaultChannelName
	defer func() { DefaultChannelName = old }()
	DefaultChannelName = "cn"
	if got := DefaultChannel("0.2.5"); got != "cn" {
		t.Fatalf("preset channel (release) = %q", got)
	}
	if got := DefaultChannel("0.2.6-dev.1"); got != "cn" {
		t.Fatalf("preset channel (prerelease) = %q", got)
	}
	DefaultChannelName = ""
	if got := DefaultChannel("0.2.5"); got != ChannelStable {
		t.Fatalf("default channel (release) = %q", got)
	}
	if got := DefaultChannel("0.2.6-dev.1"); got != ChannelNext {
		t.Fatalf("default channel (prerelease) = %q", got)
	}
}
