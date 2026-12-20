package assets

import "testing"

func TestGuessMime(t *testing.T) {
	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00}
	cases := []struct {
		declared string
		head     []byte
		name     string
		want     string
	}{
		{"image/png", nil, "x.bin", "image/png"},                // specific declared wins
		{"application/octet-stream", png, "x.bin", "image/png"}, // sniffed
		{"", nil, "clip.MP4", "video/mp4"},                      // from extension (case-insensitive)
		{"text/plain; charset=utf-8", png, "x", "text/plain"},   // declared with parameters
		{"", []byte("not media"), "notes.md", "text/markdown"},  // known text extension beats text/plain sniff
		{"", []byte("1\n00:00:00,000 --> 00:00:01,000\nhi\n"), "subs.srt", "application/x-subrip"},
		{"", []byte(`{"a":1}`), "data.json", "application/json"},
		{"", []byte("plain"), "notes.unknown", "text/plain"},        // unknown extension keeps sniffed text/plain
		{"", nil, "archive.unknownext", "application/octet-stream"}, // fallback
	}
	for _, c := range cases {
		if got := GuessMime(c.declared, c.head, c.name); got != c.want {
			t.Errorf("GuessMime(%q, %d bytes, %q) = %q, want %q", c.declared, len(c.head), c.name, got, c.want)
		}
	}
}
