package assets

import "github.com/vivat-ai/vivat/internal/mediaprobe"

// MediaInfo is the probed media metadata persisted on an asset record:
// duration/aspect ratio/dimensions/fps/codec and whether media carries audio.
// It is filled at ingest (or lazily backfilled for older assets) so pricing
// and UI do not re-probe the blob on every request.
type MediaInfo = mediaprobe.MediaInfo

// probeAssetMedia reads container/image headers for image, video and audio
// assets. It returns nil when the media type does not carry metadata or the
// probe fails (callers keep the asset without Media and retry on next read).
func probeAssetMedia(path, mimeType, mediaType string) *MediaInfo {
	return mediaprobe.ProbeMediaFile(path, mimeType, mediaType)
}
