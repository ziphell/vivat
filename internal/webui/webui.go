// Package webui embeds vivat's local web dashboard: the built React app under
// dist/ (sources in web/, rebuilt with `make web-build`).
package webui

import (
	"embed"
	"io/fs"
)

//go:embed dist
var distFS embed.FS

// Dist returns the built dashboard filesystem (index.html at the root).
func Dist() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
