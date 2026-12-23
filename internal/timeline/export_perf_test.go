package timeline

import "testing"

// Short/small exports prefer the software encoder on a cold browser to skip
// the hardware encoder init cost; long or large exports keep hardware encode.
func TestPreferSoftwareVideoEncode(t *testing.T) {
	cases := []struct {
		name     string
		width    int
		height   int
		fps      float64
		duration float64
		want     bool
	}{
		{"1080p30 5s", 1080, 1920, 30, 5, true},
		{"1080p30 30s", 1080, 1920, 30, 30, true},
		{"1080p30 60s", 1080, 1920, 30, 60, false},
		{"4K30 5s", 3840, 2160, 30, 5, true},
		{"4K30 20s", 3840, 2160, 30, 20, false},
		{"zero duration", 1080, 1920, 30, 0, false},
	}
	for _, tc := range cases {
		got := preferSoftwareVideoEncode(ResolvedExportSettings{Width: tc.width, Height: tc.height, FPS: tc.fps}, tc.duration)
		if got != tc.want {
			t.Errorf("%s: preferSoftwareVideoEncode = %v, want %v", tc.name, got, tc.want)
		}
	}
}
