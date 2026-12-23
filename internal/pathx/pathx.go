// Package pathx normalizes local filesystem paths written in the styles of the
// shells vivat runs under: cmd, PowerShell, Git Bash / MSYS2 and WSL.
//
// Native Windows paths (C:\a\b), forward-slash Windows paths (C:/a/b) and
// relative paths already work through the standard library; this package adds
// the POSIX-looking spellings a Windows shell or an agent's JSON may hand over:
//
//	~/x  ~\x  ~                     home directory
//	/c/x  /c                        Git Bash / MSYS2 drive path (→ C:\x)
//	/cygdrive/c/x                   MSYS2 alternate drive path
//	/mnt/c/x                        WSL drive path (→ C:\x)
//
// On non-Windows systems only the home-directory forms are expanded.
package pathx

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Normalize rewrites shell-specific local path spellings into the native form.
// Anything it does not recognize (URLs, asset ids, flags, plain relative
// paths) is returned unchanged.
func Normalize(p string) string {
	return normalizeFor(runtime.GOOS, p)
}

// Abs is filepath.Abs applied to Normalize(p).
func Abs(p string) (string, error) {
	return filepath.Abs(Normalize(p))
}

func normalizeFor(goos, p string) string {
	if p == "" {
		return p
	}
	if p == "~" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return home
		}
		return p
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, p[2:])
		}
		return p
	}
	if goos != "windows" {
		return p
	}
	return normalizeWindows(p)
}

func normalizeWindows(p string) string {
	if !strings.HasPrefix(p, "/") {
		return p
	}
	if rest, ok := driveAfterPrefix(p, "/mnt/"); ok {
		return drivePath(rest)
	}
	if rest, ok := driveAfterPrefix(p, "/cygdrive/"); ok {
		return drivePath(rest)
	}
	// /c or /c/...
	if len(p) >= 2 && isDriveLetter(p[1]) && (len(p) == 2 || p[2] == '/') {
		return drivePath(p[1:])
	}
	return p
}

// driveAfterPrefix matches "/mnt/c..." (a single drive letter followed by the
// end of the string or a slash) and returns the "c..." remainder.
func driveAfterPrefix(p, prefix string) (string, bool) {
	if !strings.HasPrefix(p, prefix) {
		return "", false
	}
	rest := p[len(prefix):]
	if len(rest) == 0 || !isDriveLetter(rest[0]) {
		return "", false
	}
	if len(rest) > 1 && rest[1] != '/' {
		return "", false
	}
	return rest, true
}

// drivePath turns "c", "c/" or "c/Users/x" into "C:\", "C:\" or "C:\Users\x"
// (with the host separator, so tests are platform independent).
func drivePath(rest string) string {
	drive := strings.ToUpper(rest[:1])
	tail := strings.TrimPrefix(rest[1:], "/")
	if tail == "" {
		return drive + ":" + string(filepath.Separator)
	}
	return drive + ":" + string(filepath.Separator) + filepath.FromSlash(tail)
}

func isDriveLetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
