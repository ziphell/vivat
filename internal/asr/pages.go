package asr

import _ "embed"

//go:embed pages/index.html
var indexHTML []byte

//go:embed pages/app.js
var appJS []byte

//go:embed meta.json
var metaJSON []byte
