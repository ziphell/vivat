package protocol

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// How reference media reaches an upstream provider.
//
//   - MediaTransportInline: the data URL (base64) travels in the request body.
//   - MediaTransportURL:    the provider fetches an http(s) URL — vivat uploads
//     the inline media to the configured object storage on demand.
//   - MediaTransportUpload: the provider has a native upload endpoint (Files
//     API / asset library, declared by ManifestUpload); vivat posts the media
//     there first and the create template references media.uploadId.
const (
	MediaTransportInline = "inline"
	MediaTransportURL    = "url"
	MediaTransportUpload = "upload"
)

// MediaContentSHA256Key is the MediaReference.Metadata key carrying the
// sha256 (hex) of the referenced bytes when known — the key the remote upload
// cache uses to reuse a provider-side media id for the same content.
const MediaContentSHA256Key = "contentSha256"

// MediaAssetIDKey is the MediaReference.Metadata key carrying the local asset
// id when the reference came from the asset library (assigned by gen's
// ResolveMediaRef so job records and the semantic index can attribute results
// back to the source media asset).
const MediaAssetIDKey = "assetId"

// MediaDurationSecondsKey is the MediaReference.Metadata key caching a probed
// input media duration (seconds) so pricing can use it after transport
// materialization replaces the inline data URL with a public URL.
const MediaDurationSecondsKey = "durationSeconds"

// Other probed media metadata keys cached on MediaReference.Metadata from
// asset records / container probes for preflight validation and request
// planning.
const (
	MediaWidthKey         = "width"
	MediaHeightKey        = "height"
	MediaAspectRatioKey   = "aspectRatio"
	MediaFPSKey           = "fps"
	MediaHasAudioKey      = "hasAudio"
	MediaOrientationKey   = "orientation"
	MediaSizeBytesKey     = "sizeBytes"
	MediaHasAlphaKey      = "hasAlpha"
	MediaHasVideoKey      = "hasVideo"
	MediaContainerKey     = "container"
	MediaRotationKey      = "rotation"
	MediaSampleRateKey    = "sampleRate"
	MediaChannelsKey      = "channels"
	MediaAudioCodecKey    = "audioCodec"
	MediaBitrateKbpsKey   = "bitrateKbps"
	MediaBitDepthKey      = "bitDepth"
	MediaColorTransferKey = "colorTransfer"
)

// MediaTransportKey is the MediaReference.Metadata key carrying the resolved
// transport for the current request ("inline" | "url" | "upload"). Hosts use
// it to decide whether the native upload step applies to a reference.
const MediaTransportKey = "mediaTransport"

// MediaKinds lists the reference media kinds a transport decision is made for.
// "subtitle" covers text-style references such as SRT files, which remote
// APIs (video dubbing / translation) only accept as public URLs.
var MediaKinds = []string{"image", "video", "audio", "subtitle"}

// SupportsUpload reports whether the protocol declares a native upload for
// the given media kind (ManifestUpload.Kinds).
func (m Metadata) SupportsUpload(kind string) bool {
	if m.Upload == nil {
		return false
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	for _, k := range m.Upload.Kinds {
		if strings.ToLower(strings.TrimSpace(k)) == kind {
			return true
		}
	}
	return false
}

// UploadKinds lists the media kinds the protocol uploads natively (nil when
// the protocol declares no upload).
func (m Metadata) UploadKinds() []string {
	if m.Upload == nil || len(m.Upload.Kinds) == 0 {
		return nil
	}
	out := make([]string, 0, len(m.Upload.Kinds))
	for _, k := range m.Upload.Kinds {
		if k = strings.ToLower(strings.TrimSpace(k)); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// DefaultMediaTransport is the protocol-level transport for a media kind:
//
//  1. native upload when the protocol declares an upload for that kind (the
//     provider hands back an id — often a URL or asset:// — the create template
//     references; no object storage involved);
//  2. object-storage URL when the protocol requires public media URLs;
//  3. inline otherwise.
//
// SeedAudioVideoRequiresPublicURL reports whether a protocol belongs to the
// Seed Audio 1.5 family whose video reference must be a public http(s) URL
// (inline base64 video is rejected upstream).
func SeedAudioVideoRequiresPublicURL(protocolID string) bool {
	id := strings.ToLower(strings.TrimSpace(protocolID))
	return strings.Contains(id, "seed-audio") || strings.HasSuffix(id, "-video-dubbing") || id == "volcengine-ark-audio" || id == "volcengine-ark-audio-separate"
}

func (m Metadata) DefaultMediaTransport(kind string) string {
	if m.SupportsUpload(kind) {
		return MediaTransportUpload
	}
	// Seed Audio 1.5 only accepts public video URLs; enforce it even when a
	// platform-style manifest omitted the mediaTransports declaration.
	if strings.EqualFold(strings.TrimSpace(kind), "video") && SeedAudioVideoRequiresPublicURL(m.ID) {
		return MediaTransportURL
	}
	// A manifest may pin the transport for one kind (e.g. video=url when the
	// provider only accepts public video URLs but takes audio/images inline).
	if raw := strings.TrimSpace(m.MediaTransports[strings.ToLower(strings.TrimSpace(kind))]); raw != "" {
		if value, err := NormalizeMediaTransport(raw); err == nil && value != "" {
			if value != MediaTransportUpload || m.SupportsUpload(kind) {
				return value
			}
		}
	}
	if m.RequiresPublicMediaURLs {
		return MediaTransportURL
	}
	return MediaTransportInline
}

// DefaultMediaTransports returns the protocol default for every media kind.
func (m Metadata) DefaultMediaTransports() map[string]string {
	out := make(map[string]string, len(MediaKinds))
	for _, kind := range MediaKinds {
		out[kind] = m.DefaultMediaTransport(kind)
	}
	return out
}

// NormalizeMediaTransport validates a configured transport value. "", "inherit"
// and "protocol" return "" (meaning: use the protocol default).
func NormalizeMediaTransport(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "inherit", "protocol", "auto", "default":
		return "", nil
	case "inline", "base64", "data":
		return MediaTransportInline, nil
	case "url", "public-url", "public", "oss":
		return MediaTransportURL, nil
	case "upload", "native", "files", "file", "asset", "assets":
		return MediaTransportUpload, nil
	default:
		return "", fmt.Errorf("unknown media transport %q (use protocol | inline | url | upload)", raw)
	}
}

// ResolveMediaTransport picks the transport for one media kind. A per-provider
// override wins (transport.<kind>, then transport.media) — this is how a
// third-party gateway that lacks the upstream's Files API is handled: the
// protocol still declares native upload, but the provider instance is pinned to
// "url" (object storage) or "inline". Without an override the protocol default
// applies. Forcing "upload" needs a declared upload for that kind.
func ResolveMediaTransport(override map[string]string, md Metadata, kind string) (string, error) {
	raw := ""
	if override != nil {
		raw = strings.TrimSpace(override[kind])
		if raw == "" {
			raw = strings.TrimSpace(override["media"])
		}
	}
	value, err := NormalizeMediaTransport(raw)
	if err != nil {
		return "", fmt.Errorf("%w (transport.%s)", err, kind)
	}
	if value == "" {
		return md.DefaultMediaTransport(kind), nil
	}
	if value == MediaTransportUpload && !md.SupportsUpload(kind) {
		kinds := md.UploadKinds()
		has := "none"
		if len(kinds) > 0 {
			has = strings.Join(kinds, ",")
		}
		return "", fmt.Errorf("transport.%s=upload but protocol %s declares no native upload for %s (upload kinds: %s)", kind, md.ID, kind, has)
	}
	return value, nil
}

// UploadTTL returns the declared lifetime of an uploaded media id, or 0 when
// the protocol does not declare one (ids are then treated as reusable).
func (m Metadata) UploadTTL() time.Duration {
	if m.Upload == nil {
		return 0
	}
	d, err := ParseUploadTTL(m.Upload.TTL)
	if err != nil {
		return 0
	}
	return d
}

// ParseUploadTTL parses an upload TTL: "" / "0" / "never" → 0 (not declared),
// otherwise a Go duration ("24h") or a day/week shorthand ("7d", "2w").
func ParseUploadTTL(raw string) (time.Duration, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "0", "never", "none", "off":
		return 0, nil
	}
	if strings.HasSuffix(s, "d") || strings.HasSuffix(s, "w") {
		unit := 24 * time.Hour
		if strings.HasSuffix(s, "w") {
			unit = 7 * 24 * time.Hour
		}
		n, err := strconv.ParseFloat(s[:len(s)-1], 64)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("invalid upload ttl %q (use e.g. 12h, 7d, 0)", raw)
		}
		return time.Duration(n * float64(unit)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid upload ttl %q (use e.g. 12h, 7d, 0)", raw)
	}
	return d, nil
}

// UploadFlow names a host-implemented upload flow (e.g. "gemini-files"), or
// "" for the plain single-request upload declared by the manifest.
func (m Metadata) UploadFlow() string {
	if m.Upload == nil {
		return ""
	}
	return strings.TrimSpace(m.Upload.Flow)
}
