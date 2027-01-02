// Package browser resolves and drives the Chromium instance used for media
// rendering (snapshots, timeline export, video probing).
//
// Resolution order: an explicitly configured browser (VIVAT_BROWSER_BIN or
// config browser.path), then a Chrome for Testing copy installed by
// `vivat browser install`, then a system browser (Chrome/Edge/Chromium). The
// installed copy wins over system browsers because its version is pinned and
// known to have working codecs/WebGPU, while a system Edge/Chrome may be old,
// policy-frozen or missing WebGPU entirely.
package browser

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
)

// Source describes where the resolved browser came from.
type Source string

const (
	SourceEnv       Source = "env"
	SourceConfig    Source = "config"
	SourceSystem    Source = "system"
	SourceInstalled Source = "installed"
	SourceNone      Source = "none"
)

// Info is the result of browser resolution.
type Info struct {
	Path    string `json:"path,omitempty"`
	Source  Source `json:"source"`
	Version string `json:"version,omitempty"`
	Found   bool   `json:"found"`
}

// EnvBrowserBin overrides the browser executable path.
const EnvBrowserBin = "VIVAT_BROWSER_BIN"

// Resolve finds a Chromium executable: explicit env, config, a Chrome for
// Testing copy installed by `vivat browser install`, then a system browser.
func Resolve() Info {
	if p := strings.TrimSpace(os.Getenv(EnvBrowserBin)); p != "" {
		return withVersion(p, SourceEnv)
	}
	if cfg, err := config.Load(); err == nil && cfg != nil {
		if p := strings.TrimSpace(cfg.Browser.Path); p != "" {
			return withVersion(p, SourceConfig)
		}
	}
	if p := findInstalled(config.Home()); p != "" {
		return withVersion(p, SourceInstalled)
	}
	if p := findSystem(); p != "" {
		return withVersion(p, SourceSystem)
	}
	return Info{Source: SourceNone, Found: false}
}

func withVersion(path string, source Source) Info {
	abs, err := pathx.Abs(path)
	if err == nil {
		path = abs
	}
	if _, err := os.Stat(path); err != nil {
		return Info{Path: path, Source: SourceNone, Found: false}
	}
	return Info{Path: path, Source: source, Version: probeVersion(path), Found: true}
}

func probeVersion(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	return line
}

func findSystem() string {
	for _, candidate := range systemCandidates() {
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func systemCandidates() []string {
	switch runtime.GOOS {
	case "windows":
		var roots []string
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			if v := os.Getenv(env); v != "" {
				roots = append(roots, v)
			}
		}
		var out []string
		for _, root := range roots {
			out = append(out,
				filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"),
			)
		}
		for _, root := range roots {
			out = append(out,
				filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"),
			)
		}
		return out
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		}
	default:
		var out []string
		// Prefer Chrome / Chromium on Linux: some Edge installs (e.g. CI images)
		// are present on PATH but fail to expose a DevTools endpoint.
		for _, name := range []string{"google-chrome-stable", "google-chrome", "chromium", "chromium-browser", "chrome", "microsoft-edge-stable", "microsoft-edge", "brave-browser"} {
			if p, err := exec.LookPath(name); err == nil {
				out = append(out, p)
			}
		}
		return out
	}
}

// InstalledRoot returns the directory where downloaded browsers live.
func InstalledRoot(home string) string { return filepath.Join(home, "browsers") }

// InstalledBinary returns the executable inside a chrome-<version> directory,
// or "" when none is found.
func InstalledBinary(dir string) string {
	var rels []string
	switch runtime.GOOS {
	case "windows":
		rels = []string{
			filepath.Join("chrome-win64", "chrome.exe"),
			filepath.Join("chrome-win32", "chrome.exe"),
			"chrome.exe",
		}
	case "darwin":
		rels = []string{
			filepath.Join("chrome-mac-arm64", "Google Chrome for Testing.app", "Contents", "MacOS", "Google Chrome for Testing"),
			filepath.Join("chrome-mac-x64", "Google Chrome for Testing.app", "Contents", "MacOS", "Google Chrome for Testing"),
			filepath.Join("Google Chrome for Testing.app", "Contents", "MacOS", "Google Chrome for Testing"),
		}
	default:
		rels = []string{
			filepath.Join("chrome-linux64", "chrome"),
			"chrome",
		}
	}
	for _, rel := range rels {
		p := filepath.Join(dir, rel)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func findInstalled(home string) string {
	root := InstalledRoot(home)
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "chrome-") {
			dirs = append(dirs, entry.Name())
		}
	}
	// newest version first (lexicographic on version string is good enough)
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for _, name := range dirs {
		if bin := InstalledBinary(filepath.Join(root, name)); bin != "" {
			return bin
		}
	}
	return ""
}
