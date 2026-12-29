package gen

import "testing"

func TestSplitRefKindRoutesByKindAndRole(t *testing.T) {
	cases := []struct {
		raw      string
		wantKind string
		wantVal  string
		wantOK   bool
	}{
		{"image=face.png", "image", "face.png", true},
		{"video=clip.mp4", "video", "clip.mp4", true},
		{"audio:bgm.mp3", "audio", "bgm.mp3", true},
		{"srt=a.srt", "subtitle", "a.srt", true},
		{"subtitle=b.srt", "subtitle", "b.srt", true},
		{"reference_video=clip.mp4", "video", "reference_video=clip.mp4", true},
		{"reference_audio=bgm.mp3", "audio", "reference_audio=bgm.mp3", true},
		{"first_frame=start.png", "", "first_frame=start.png", false},
		{"plain/path.png", "", "plain/path.png", false},
	}
	for _, tc := range cases {
		kind, value, ok := SplitRefKind(tc.raw)
		if kind != tc.wantKind || value != tc.wantVal || ok != tc.wantOK {
			t.Errorf("SplitRefKind(%q) = (%q, %q, %v), want (%q, %q, %v)", tc.raw, kind, value, ok, tc.wantKind, tc.wantVal, tc.wantOK)
		}
	}
}
