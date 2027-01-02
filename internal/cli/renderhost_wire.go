package cli

import (
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// The warm render daemon hooks for packages that cannot import renderhost
// themselves (renderhost sits above them in the import graph):
//
//	renderhost → gen             ⇒ gen.DaemonExport / gen.DaemonMute
//	renderhost → timeline        ⇒ timeline.WarmAudioLevels
//
// asr.DaemonRunner and ocr.DaemonRunner are wired the same way in asr.go and
// ocr.go. See docs/decisions/0043-render-warm-host-coverage.md.
func init() {
	gen.DaemonExport = renderhost.TryExportDoc
	gen.DaemonMute = renderhost.TryRecordingMute
	timeline.WarmAudioLevels = renderhost.TryAudioLevels
}
