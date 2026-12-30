package mediaprobe

import (
	"strings"
	"testing"
)

func TestMediaInfoSummary(t *testing.T) {
	if got := (*MediaInfo)(nil).Summary(); got != "" {
		t.Fatalf("nil summary = %q", got)
	}
	d := 4.456
	h := true
	a := true
	video := &MediaInfo{DurationSeconds: &d, Width: 832, Height: 480, FPS: 24, Codec: "avc", AudioCodec: "aac", SampleRate: 32000, Channels: 2, HasAudio: &h, HasVideo: &h}
	got := video.Summary()
	for _, want := range []string{"832x480", "4.46s", "24fps", "32kHz", "stereo", "avc+aac"} {
		if !strings.Contains(got, want) {
			t.Errorf("video summary %q missing %q", got, want)
		}
	}
	image := &MediaInfo{Width: 1024, Height: 1024, Codec: "png", HasAlpha: &a}
	if got := image.Summary(); got != "1024x1024 png alpha" {
		t.Errorf("image summary = %q", got)
	}
}
