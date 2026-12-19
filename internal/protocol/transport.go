package protocol

import (
	"fmt"
	"strings"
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

// MediaTransportKey is the MediaReference.Metadata key carrying the resolved
// transport for the current request ("inline" | "url" | "upload"). Hosts use
// it to decide whether the native upload step applies to a reference.
const MediaTransportKey = "mediaTransport"

// MediaKinds lists the reference media kinds a transport decision is made for.
var MediaKinds = []string{"image", "video", "audio"}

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
func (m Metadata) DefaultMediaTransport(kind string) string {
	if m.SupportsUpload(kind) {
		return MediaTransportUpload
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
