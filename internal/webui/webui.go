// Package webui embeds vivat's local web dashboard.
package webui

import _ "embed"

//go:embed index.html
var indexHTML []byte

// IndexHTML returns the dashboard page.
func IndexHTML() []byte { return indexHTML }
