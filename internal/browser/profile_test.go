package browser

import (
	"os"
	"path/filepath"
	"testing"
)

// The shared fixed profile directory is handed to the first caller and its
// lock is held until released; a second concurrent caller falls back to a
// one-off temp dir (lock nil → Close removes it).
func TestAcquireProfileDirReusesFixedDir(t *testing.T) {
	d := t.TempDir()
	t.Setenv("TMP", d)
	t.Setenv("TEMP", d)

	want := filepath.Join(d, "vivat-browser")
	if got := FixedProfileDir(); got != want {
		t.Fatalf("FixedProfileDir() = %q, want %q", got, want)
	}

	dir1, lock1, err := acquireProfileDir()
	if err != nil {
		t.Fatal(err)
	}
	if dir1 != want || lock1 == nil {
		t.Fatalf("first acquire = %q lock=%v, want fixed dir with lock", dir1, lock1 != nil)
	}
	if fi, serr := os.Stat(dir1); serr != nil || !fi.IsDir() {
		t.Fatalf("fixed profile dir not created: %v", serr)
	}

	// While the fixed dir is held, the next session gets its own temp dir.
	dir2, lock2, err := acquireProfileDir()
	if err != nil {
		t.Fatal(err)
	}
	if lock2 != nil {
		t.Fatal("fallback dir must not carry the lock")
	}
	if dir2 == dir1 {
		t.Fatal("fallback dir must differ from the held fixed dir")
	}
	if err := os.RemoveAll(dir2); err != nil {
		t.Fatal(err)
	}

	// Releasing the lock makes the fixed dir available again.
	if err := lock1.Unlock(); err != nil {
		t.Fatal(err)
	}
	_ = lock1.Close()

	dir3, lock3, err := acquireProfileDir()
	if err != nil {
		t.Fatal(err)
	}
	if dir3 != want || lock3 == nil {
		t.Fatalf("after release = %q lock=%v, want fixed dir with lock", dir3, lock3 != nil)
	}
	_ = lock3.Unlock()
	_ = lock3.Close()
}
