package timeline

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// installedFontProbe lists the font families installed on this machine.
// Tests replace it so font policy does not depend on the host's fonts.
var installedFontProbe = detectInstalledFontFamilies

// InstalledFontFamilies returns the font families installed on this machine
// (sorted, unique). A host whose OS lookup fails reports none rather than
// pretending every font is present.
func InstalledFontFamilies() []string {
	return installedFontProbe()
}

func detectInstalledFontFamilies() []string {
	switch runtime.GOOS {
	case "windows":
		return detectWindowsFontFamilies()
	case "darwin":
		return detectMacFontFamilies()
	default:
		return detectFcListFontFamilies()
	}
}

var (
	windowsFontTypeSuffix = regexp.MustCompile(`(?i)\s*\((?:truetype|opentype|all res|truetype collection|)\)\s*$`)
	windowsRegSzSplit     = regexp.MustCompile(`(?i)\s{2,}REG_SZ`)
)

// parseWindowsFontRegistry reads the family names out of `reg query ...\Fonts`
// output: the left column is the family (possibly several joined by "&"),
// with the file type in parentheses stripped.
func parseWindowsFontRegistry(output string) []string {
	names := make([]string, 0)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimRight(line, "\r")
		loc := windowsRegSzSplit.FindStringIndex(line)
		if loc == nil {
			continue
		}
		left := strings.TrimSpace(line[:loc[0]])
		left = windowsFontTypeSuffix.ReplaceAllString(left, "")
		for _, part := range strings.Split(left, "&") {
			if name := strings.TrimSpace(part); name != "" {
				names = append(names, name)
			}
		}
	}
	return names
}

func detectWindowsFontFamilies() []string {
	names := make([]string, 0)
	for _, root := range []string{
		`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Fonts`,
		`HKCU\Software\Microsoft\Windows NT\CurrentVersion\Fonts`,
	} {
		out, err := exec.Command("reg", "query", root).Output()
		if err != nil {
			continue // the per-user hive may not exist
		}
		names = append(names, parseWindowsFontRegistry(string(out))...)
	}
	return uniqueSorted(names)
}

func detectMacFontFamilies() []string {
	const script = `ObjC.import("AppKit"); ObjC.unwrap($.NSFontManager.sharedFontManager.availableFontFamilies).map(function (name) { return ObjC.unwrap(name); }).join("\n")`
	out, err := exec.Command("osascript", "-l", "JavaScript", "-e", script).Output()
	if err != nil {
		return nil
	}
	names := make([]string, 0)
	for _, line := range strings.Split(string(out), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}
	return uniqueSorted(names)
}

func detectFcListFontFamilies() []string {
	out, err := exec.Command("fc-list", ":", "family").Output()
	if err != nil {
		return nil
	}
	names := make([]string, 0)
	for _, line := range strings.Split(string(out), "\n") {
		for _, part := range strings.Split(line, ",") {
			if name := strings.TrimSpace(part); name != "" {
				names = append(names, name)
			}
		}
	}
	return uniqueSorted(names)
}

func uniqueSorted(names []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// installedFamilyOf returns the OS-reported family name for a catalog font
// when that font (or an alias) is installed; exact matches win over prefix
// matches so "Noto Sans SC" does not grab "Noto Sans SChocolate".
func installedFamilyOf(font SafeFont, installed []string) string {
	keys := make([]string, 0, len(font.Aliases)+2)
	addKey := func(value string) {
		if key := normalizeFont(value); key != "" {
			keys = append(keys, key)
		}
	}
	addKey(font.Family)
	addKey(font.Label)
	for _, alias := range font.Aliases {
		addKey(alias)
	}
	partial := ""
	for _, name := range installed {
		candidate := normalizeFont(name)
		if candidate == "" {
			continue
		}
		for _, key := range keys {
			if candidate == key {
				return name
			}
			if partial == "" && strings.HasPrefix(candidate, key) {
				partial = name
			}
		}
	}
	return partial
}

// SystemFontFamily returns the installed family name for a catalog font id or
// alias, or "" when this machine does not have it.
func SystemFontFamily(fontIDOrAlias string) string {
	font := SafeFontOf(fontIDOrAlias)
	if font == nil {
		return ""
	}
	return installedFamilyOf(*font, installedFontProbe())
}

// cssFontFamilyStack returns the CSS family list for a catalog font id/alias:
// its catalog family followed by the known aliases, so a project @font-face or
// an installed system copy resolves whichever name the machine knows.
func cssFontFamilyStack(value string) string {
	font := SafeFontOf(value)
	if font == nil {
		return value
	}
	names := make([]string, 0, len(font.Aliases)+1)
	names = append(names, font.Family)
	names = append(names, font.Aliases...)
	quoted := make([]string, 0, len(names))
	for _, name := range names {
		if strings.TrimSpace(name) != "" {
			quoted = append(quoted, cssQuote(name))
		}
	}
	return strings.Join(quoted, ", ")
}

// FontStatus is one commercial-safe catalog font and where a timeline can get
// it: a project font file in a fonts/ directory, or an installed system copy.
type FontStatus struct {
	SafeFont
	// Installed reports a project font file in a fonts/ directory beside the timeline.
	Installed bool   `json:"installed"`
	FontPath  string `json:"fontPath,omitempty"`
	// SystemInstalled reports the same commercial-safe font installed on this machine.
	SystemInstalled bool   `json:"systemInstalled"`
	InstalledFamily string `json:"installedFamily,omitempty"`
	// Available is true when either source can draw the font.
	Available bool `json:"available"`
}

// FontCatalogStatus reports every commercial-safe catalog font and whether a
// timeline directory (or this machine) can draw it from a project font file or
// an installed copy.
func FontCatalogStatus(baseDir string) []FontStatus {
	fonts := SafeFonts()
	installed := installedFontProbe()
	fontDir, localFontDir, _ := projectFontDirs(baseDir)
	out := make([]FontStatus, 0, len(fonts))
	for _, f := range fonts {
		status := FontStatus{SafeFont: f}
		for _, d := range []string{fontDir, localFontDir} {
			if d == "" {
				continue
			}
			for _, ext := range []string{".ttf", ".otf"} {
				candidate := filepath.Join(d, f.ID+ext)
				if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
					status.Installed = true
					status.FontPath = candidate
				}
			}
		}
		if family := installedFamilyOf(f, installed); family != "" {
			status.SystemInstalled = true
			status.InstalledFamily = family
		}
		status.Available = status.Installed || status.SystemInstalled
		out = append(out, status)
	}
	return out
}
