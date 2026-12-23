package pathx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeWindowsShellPaths(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"/c/Users/Ryan/a.mp4", "C:/Users/Ryan/a.mp4"},
		{"/c", "C:/"},
		{"/c/", "C:/"},
		{"/D/Media/clip.mp3", "D:/Media/clip.mp3"},
		{"/cygdrive/c/Users/x", "C:/Users/x"},
		{"/mnt/c/Users/x", "C:/Users/x"},
		{"/mnt/d", "D:/"},
		// Native and forward-slash Windows paths, relative paths, UNC and URLs
		// are left alone.
		{`C:\Users\Ryan\a.mp4`, `C:\Users\Ryan\a.mp4`},
		{"C:/Users/Ryan/a.mp4", "C:/Users/Ryan/a.mp4"},
		{"./media/a.mp4", "./media/a.mp4"},
		{"../media/a.mp4", "../media/a.mp4"},
		{"media/a.mp4", "media/a.mp4"},
		{`\\server\share\a.mp4`, `\\server\share\a.mp4`},
		{"https://example.com/a.mp4", "https://example.com/a.mp4"},
		{"asset:asset_0123abcd", "asset:asset_0123abcd"},
		// Not drive roots: more than one letter, or a second path segment.
		{"/mnt/wsl/foo", "/mnt/wsl/foo"},
		{"/cygdrive/cc/foo", "/cygdrive/cc/foo"},
		{"/usr/local/bin", "/usr/local/bin"},
		{"", ""},
	}
	for _, tc := range cases {
		got := normalizeFor("windows", tc.in)
		want := tc.want
		// Expected drive spellings are written with forward slashes and mapped
		// to the host separator so this test also runs on Linux/macOS.
		if len(tc.in) > 0 && tc.in[0] == '/' && len(want) >= 2 && want[1] == ':' && want[0] >= 'A' && want[0] <= 'Z' {
			want = filepath.FromSlash(want)
		}
		if got != want {
			t.Errorf("normalizeFor(windows, %q) = %q, want %q", tc.in, got, want)
		}
	}
}

func TestNormalizeLeavesUnixPathsOnUnix(t *testing.T) {
	for _, in := range []string{"/c/Users/x", "/mnt/c/x", "/usr/local/bin", "a/b"} {
		if got := normalizeFor("linux", in); got != in {
			t.Errorf("normalizeFor(linux, %q) = %q, want unchanged", in, got)
		}
	}
}

func TestNormalizeExpandsHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if h, err := os.UserHomeDir(); err != nil || h != home {
		t.Skipf("cannot pin the home directory on this platform (got %q, %v)", h, err)
	}
	for _, goos := range []string{"windows", "linux"} {
		if got := normalizeFor(goos, "~"); got != home {
			t.Errorf("normalizeFor(%s, ~) = %q, want %q", goos, got, home)
		}
		if got, want := normalizeFor(goos, "~/sub/a.mp4"), filepath.Join(home, "sub", "a.mp4"); got != want {
			t.Errorf("normalizeFor(%s, ~/sub/a.mp4) = %q, want %q", goos, got, want)
		}
		if got, want := normalizeFor(goos, `~\sub\a.mp4`), filepath.Join(home, "sub", "a.mp4"); got != want {
			t.Errorf("normalizeFor(%s, ~\\sub\\a.mp4) = %q, want %q", goos, got, want)
		}
		// ~user is not expanded.
		if got := normalizeFor(goos, "~other/x"); got != "~other/x" {
			t.Errorf("normalizeFor(%s, ~other/x) = %q, want unchanged", goos, got)
		}
	}
}

func TestAbsNormalizesAndMakesAbsolute(t *testing.T) {
	dir := t.TempDir()
	got, err := Abs(filepath.Join(dir, "sub", "a.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := filepath.Abs(filepath.Join(dir, "sub", "a.mp4")); got != want {
		t.Errorf("Abs(%q) = %q, want %q", dir, got, want)
	}
}
