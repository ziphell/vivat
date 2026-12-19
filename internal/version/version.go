// Package version carries build-time version metadata injected via -ldflags.
package version

import "runtime"

var (
	// Version is the semantic version, e.g. "0.1.0" or "0.1.0-dev".
	Version = "0.1.0-dev"
	// Commit is the short git revision.
	Commit = ""
	// Date is the build timestamp (UTC, RFC3339).
	Date = ""
)

// Info is the machine-readable version payload.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit,omitempty"`
	Date      string `json:"date,omitempty"`
	GoVersion string `json:"goVersion"`
	Platform  string `json:"platform"`
}

// Current returns the build information.
func Current() Info {
	return Info{
		Version:   Version,
		Commit:    Commit,
		Date:      Date,
		GoVersion: runtime.Version(),
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
	}
}
