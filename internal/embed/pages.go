package embed

import _ "embed"

//go:embed pages/index.html
var indexHTML []byte

//go:embed pages/app.bundle.js
var appBundle []byte
