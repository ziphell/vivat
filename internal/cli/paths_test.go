package cli

import (
	"runtime"
	"strings"
	"testing"
)

func TestNormalizeCLIArgs(t *testing.T) {
	// Tilde expands on every platform.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	got := normalizeCLIArgs([]string{"timeline", "state", "~/tl/index.tlml.html"})
	if len(got) != 3 {
		t.Fatalf("args = %v", got)
	}

	if runtime.GOOS != "windows" {
		// On Unix, POSIX paths must stay untouched.
		in := []string{"timeline", "state", "/c/Users/x/index.tlml.html", "--out=/mnt/c/x.png"}
		out := normalizeCLIArgs(in)
		for i := range in {
			if out[i] != in[i] {
				t.Errorf("arg %d = %q, want %q", i, out[i], in[i])
			}
		}
		return
	}

	cases := []struct {
		in   []string
		want []string
	}{
		{
			[]string{"timeline", "state", "/c/Users/Ryan/tl/index.tlml.html", "--json"},
			[]string{"timeline", "state", `C:\Users\Ryan\tl\index.tlml.html`, "--json"},
		},
		{
			[]string{"timeline", "snapshot", "/c/Users/Ryan/tl", "--out=/mnt/c/Users/Ryan/frame.png"},
			[]string{"timeline", "snapshot", `C:\Users\Ryan\tl`, `--out=C:\Users\Ryan\frame.png`},
		},
		{
			[]string{"timeline", "apply", "/c/Users/Ryan/tl", "--ops", "@/c/Users/Ryan/ops.json"},
			[]string{"timeline", "apply", `C:\Users\Ryan\tl`, "--ops", `@C:\Users\Ryan\ops.json`},
		},
		{
			// A leading -- leaves the rest verbatim; plain flags and inline JSON stay as they are.
			[]string{"gen", "--", "/c/Users/Ryan/not-a-path"},
			[]string{"gen", "--", "/c/Users/Ryan/not-a-path"},
		},
		{
			[]string{"timeline", "apply", "tl", "--ops", `[{"op":"add_clip","src":"/c/x/a.mp4"}]`},
			[]string{"timeline", "apply", "tl", "--ops", `[{"op":"add_clip","src":"/c/x/a.mp4"}]`},
		},
	}
	for _, tc := range cases {
		got := normalizeCLIArgs(tc.in)
		if strings.Join(got, "\x00") != strings.Join(tc.want, "\x00") {
			t.Errorf("normalizeCLIArgs(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
