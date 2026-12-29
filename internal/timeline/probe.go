package timeline

import "github.com/vivat-ai/vivat/internal/mediaprobe"

// SourceInfo is what ProbeFile reads from a media file's container headers.
type SourceInfo = mediaprobe.SourceInfo

func durPtr(v float64) *float64 { return &v }

// ProbeFile reads the container metadata of a media file (mp4/mov, webm/mkv,
// wav, mp3) without decoding it. Failures are reported in SourceInfo.Message
// instead of an error so one bad file does not abort a batch.
func ProbeFile(path string) SourceInfo { return mediaprobe.ProbeFile(path) }

// ProbeAndResolve probes a path resolved against a timeline directory.
func ProbeResolved(baseDir, src string) SourceInfo {
	path := ResolveSrc(baseDir, src)
	info := mediaprobe.ProbeFile(path)
	if info.Path != "" {
		info.Path = path
	}
	return info
}

// SourceDuration returns the probed duration in seconds (0 when unknown).
func SourceDuration(info SourceInfo) float64 { return mediaprobe.SourceDuration(info) }
