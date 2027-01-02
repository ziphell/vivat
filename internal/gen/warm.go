package gen

import (
	"context"

	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// DaemonExport, when set (by the CLI wiring in internal/cli), runs a timeline
// export on the warm render daemon. handled=false means the daemon could not
// be used and the caller should export through an in-process render host.
// Like asr.DaemonRunner / ocr.DaemonRunner this is a hook: renderhost sits
// above gen in the import graph (renderhost → matting → gen).
var DaemonExport func(ctx context.Context, opts timeline.ExportOptions) (*timeline.ExportResult, bool, error)

// DaemonMute, when set, mutes a video on the warm render daemon (recording
// mute). handled=false means the daemon could not be used and the caller
// should mute through an in-process render host.
var DaemonMute func(ctx context.Context, ref string, opts recording.MuteOptions) (*recording.MuteResult, bool, error)
