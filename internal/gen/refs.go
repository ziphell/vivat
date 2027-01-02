package gen

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// Media reference roles accepted as an optional "<role>=" (or "<role>:")
// prefix on a reference string, e.g. "first_frame=asset:asset_ab12" or
// "last_frame:./end.png".
const (
	MediaRoleFirstFrame     = "first_frame"
	MediaRoleLastFrame      = "last_frame"
	MediaRoleReferenceImage = "reference_image"
	MediaRoleReferenceVideo = "reference_video"
	MediaRoleReferenceAudio = "reference_audio"
)

var knownMediaRoles = map[string]bool{
	MediaRoleFirstFrame:     true,
	MediaRoleLastFrame:      true,
	MediaRoleReferenceImage: true,
	MediaRoleReferenceVideo: true,
	MediaRoleReferenceAudio: true,
}

func isRoleToken(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

// splitMediaRefRole splits an optional "<role>=" (or legacy "<role>:") prefix
// off a reference. Only whitelisted roles are recognized; an unknown
// "<lowercase_token>=" prefix returns an error so role typos fail fast instead
// of being treated as a file path (ResolveMediaRef still accepts a real file
// whose name contains "=").
func splitMediaRefRole(raw string) (role, value string, err error) {
	trimmed := strings.TrimSpace(raw)
	for name := range knownMediaRoles {
		for _, sep := range []string{"=", ":"} {
			prefix := name + sep
			if strings.HasPrefix(trimmed, prefix) {
				return name, strings.TrimSpace(strings.TrimPrefix(trimmed, prefix)), nil
			}
		}
	}
	if i := strings.IndexByte(trimmed, '='); i > 0 && isRoleToken(trimmed[:i]) {
		return "", "", fmt.Errorf("unknown media role %q (want first_frame | last_frame | reference_image | reference_video | reference_audio)", trimmed[:i])
	}
	return "", trimmed, nil
}

// MediaRefTarget returns a reference without its optional "<role>=" /
// "<role>:" prefix ("first_frame=C:\\a.png" -> "C:\\a.png"); unknown role
// prefixes are returned unchanged.
func MediaRefTarget(raw string) string {
	if _, value, err := splitMediaRefRole(raw); err == nil {
		return value
	}
	return strings.TrimSpace(raw)
}

// ResolveMediaRefs resolves a list of references (path | URL | asset:<id>,
// each with an optional "<role>=" / "<role>:" prefix such as
// "first_frame=asset:<id>") into protocol media references for the given kind.
func ResolveMediaRefs(values []string, kind string) ([]protocol.MediaReference, error) {
	out := make([]protocol.MediaReference, 0, len(values))
	for i, raw := range values {
		ref, err := ResolveMediaRef(raw, kind)
		if err != nil {
			return nil, err
		}
		ref.Order = i
		out = append(out, ref)
	}
	return out, nil
}

// ResolveMediaRef resolves one reference:
//   - an optional "<role>=" / "<role>:" prefix (first_frame, last_frame,
//     reference_image, reference_video, reference_audio) sets
//     MediaReference.Role; protocols that map media.role (first/last-frame
//     image-to-video, keyframe modes) rely on it
//   - "asset:<id>" — or the bare id shown in the dashboard / asset list
//     ("asset_ab12cd34ef56") — loads the asset from the local store and
//     inlines it as a data URL
//   - http(s)://... passes through as a URL
//   - anything else is a local file path, inlined as a data URL
func ResolveMediaRef(raw, kind string) (protocol.MediaReference, error) {
	role, value, rerr := splitMediaRefRole(raw)
	if rerr != nil {
		// A real local file whose name happens to contain "=" still wins.
		trimmed := pathx.Normalize(strings.TrimSpace(raw))
		if _, statErr := os.Stat(trimmed); statErr != nil {
			return protocol.MediaReference{}, rerr
		}
		role, value = "", trimmed
	}
	if value == "" {
		return protocol.MediaReference{}, fmt.Errorf("empty %s reference", kind)
	}
	ref, err := resolveMediaRefValue(value, kind)
	if err != nil {
		return protocol.MediaReference{}, err
	}
	if role != "" {
		ref.Role = role
	}
	return ref, nil
}

// AbsRefPath rewrites a reference's local relative path to an absolute one,
// keeping its optional role prefix ("first_frame=work/a.png" becomes
// "first_frame=C:\\...\\work\\a.png"). URLs, asset:<id> references and bare
// asset ids are returned unchanged. Resolving references once at the boundary
// (the CLI) means a later stage — the detached helper, a worker whose working
// directory differs — can never re-resolve a relative path against anything
// else and prefix it twice.
func AbsRefPath(raw string) string {
	role, value, err := splitMediaRefRole(raw)
	if err != nil {
		return raw
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.HasPrefix(trimmed, "asset:") || isBareAssetID(trimmed) ||
		strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") ||
		strings.HasPrefix(trimmed, "vivat_file://") || strings.HasPrefix(trimmed, "data:") {
		return raw
	}
	abs, aerr := pathx.Abs(trimmed)
	if aerr != nil {
		return raw
	}
	if role != "" {
		return role + "=" + abs
	}
	return abs
}

// AbsRefPaths maps AbsRefPath over a list of references.
func AbsRefPaths(values []string) []string {
	if len(values) == 0 {
		return values
	}
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = AbsRefPath(v)
	}
	return out
}

func resolveMediaRefValue(value, kind string) (protocol.MediaReference, error) {
	if strings.HasPrefix(value, "asset:") || isBareAssetID(value) {
		id := strings.TrimPrefix(value, "asset:")
		return resolveAssetRef(id, kind)
	}
	if strings.HasPrefix(value, "vivat_file://") {
		return protocol.MediaReference{Kind: kind, URL: value}, nil
	}
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		ref := protocol.MediaReference{Kind: kind, URL: value}
		// Best-effort type/name from the URL path so multipart uploads and
		// manifests can label URL references correctly (e.g. clip.mp3).
		if parsed, perr := url.Parse(value); perr == nil && parsed.Path != "" {
			if base := filepath.Base(parsed.Path); base != "" && base != "." && base != "/" {
				if mimeType := assets.GuessMime("", nil, base); mimeType != "application/octet-stream" {
					ref.MIMEType = mimeType
					ref.Name = base
				}
			}
		}
		return ref, nil
	}
	value = pathx.Normalize(value)
	if abs, aerr := pathx.Abs(value); aerr == nil {
		value = abs
	}
	data, err := os.ReadFile(value)
	if err != nil {
		return protocol.MediaReference{}, err
	}
	head := data[:min(len(data), 512)]
	mimeType := assets.GuessMime("", head, value)
	sum := sha256.Sum256(data)
	return protocol.MediaReference{
		Kind:     kind,
		MIMEType: mimeType,
		Name:     filepath.Base(value),
		DataURL:  EncodeDataURL(mimeType, data),
		Metadata: map[string]any{protocol.MediaContentSHA256Key: hex.EncodeToString(sum[:])},
	}, nil
}

// EncodeDataURL returns a base64 data URL for the given bytes.
func EncodeDataURL(mimeType string, data []byte) string {
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// isBareAssetID reports whether value is an asset id as printed in the
// dashboard and `vivat asset list` ("asset_" followed by hex characters).
func isBareAssetID(value string) bool {
	if !strings.HasPrefix(value, "asset_") {
		return false
	}
	rest := value[len("asset_"):]
	if rest == "" {
		return false
	}
	for _, r := range rest {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

func resolveAssetRef(id, kind string) (protocol.MediaReference, error) {
	store := assets.NewStore(config.Home())
	asset, err := store.Get(id)
	if err != nil {
		return protocol.MediaReference{}, err
	}
	// Consuming an attachment as a generation input marks it used: it becomes
	// the basis of an output and is no longer staging garbage (explicit delete
	// or promote only).
	store.MarkUsed(id)
	data, err := store.Read(id)
	if err != nil {
		return protocol.MediaReference{}, err
	}
	mimeType := asset.Mime
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	name := id
	if ext := assets.ExtForMime(mimeType); ext != "" {
		name += ext
	}
	meta := map[string]any{protocol.MediaAssetIDKey: asset.ID}
	if asset.Media != nil {
		if asset.Media.DurationSeconds != nil && *asset.Media.DurationSeconds > 0 {
			meta[protocol.MediaDurationSecondsKey] = *asset.Media.DurationSeconds
		}
		if asset.Media.Width > 0 {
			meta[protocol.MediaWidthKey] = float64(asset.Media.Width)
		}
		if asset.Media.Height > 0 {
			meta[protocol.MediaHeightKey] = float64(asset.Media.Height)
		}
		if asset.Media.AspectRatio > 0 {
			meta[protocol.MediaAspectRatioKey] = asset.Media.AspectRatio
		}
		if asset.Media.FPS > 0 {
			meta[protocol.MediaFPSKey] = asset.Media.FPS
		}
		if asset.Media.HasAudio != nil {
			meta[protocol.MediaHasAudioKey] = *asset.Media.HasAudio
		}
		if asset.Media.Orientation != nil {
			meta[protocol.MediaOrientationKey] = float64(*asset.Media.Orientation)
		}
		if asset.Media.HasAlpha != nil {
			meta[protocol.MediaHasAlphaKey] = *asset.Media.HasAlpha
		}
		if asset.Media.HasVideo != nil {
			meta[protocol.MediaHasVideoKey] = *asset.Media.HasVideo
		}
		if asset.Media.Container != "" {
			meta[protocol.MediaContainerKey] = asset.Media.Container
		}
		if asset.Media.Rotation > 0 {
			meta[protocol.MediaRotationKey] = float64(asset.Media.Rotation)
		}
		if asset.Media.SampleRate > 0 {
			meta[protocol.MediaSampleRateKey] = float64(asset.Media.SampleRate)
		}
		if asset.Media.Channels > 0 {
			meta[protocol.MediaChannelsKey] = float64(asset.Media.Channels)
		}
		if asset.Media.AudioCodec != "" {
			meta[protocol.MediaAudioCodecKey] = asset.Media.AudioCodec
		}
		if asset.Media.BitrateKbps > 0 {
			meta[protocol.MediaBitrateKbpsKey] = float64(asset.Media.BitrateKbps)
		}
		if asset.Media.BitDepth > 0 {
			meta[protocol.MediaBitDepthKey] = float64(asset.Media.BitDepth)
		}
		if asset.Media.ColorTransfer != "" {
			meta[protocol.MediaColorTransferKey] = asset.Media.ColorTransfer
		}
	}
	if asset.Size > 0 {
		meta[protocol.MediaSizeBytesKey] = float64(asset.Size)
	}
	if asset.Sha256 != "" {
		meta[protocol.MediaContentSHA256Key] = asset.Sha256
	} else {
		sum := sha256.Sum256(data)
		meta[protocol.MediaContentSHA256Key] = hex.EncodeToString(sum[:])
	}
	return protocol.MediaReference{
		Kind:     kind,
		MIMEType: mimeType,
		Name:     name,
		DataURL:  EncodeDataURL(mimeType, data),
		Metadata: meta,
	}, nil
}

// SplitRefKind recognizes a kind prefix on a --ref value ("image=", "video=",
// "audio=", "srt=" / "subtitle=", also with ':' separators) or a role prefix
// that implies a kind (reference_video=, reference_audio=). It returns the
// canonical kind (image | video | audio | subtitle) and the reference value
// to resolve. ok is false when no kind prefix is present (callers default to
// image, preserving --ref <path>).
func SplitRefKind(raw string) (kind, value string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	lower := strings.ToLower(trimmed)
	for _, entry := range []struct {
		prefixes []string
		kind     string
	}{
		{[]string{"image=", "image:"}, "image"},
		{[]string{"video=", "video:"}, "video"},
		{[]string{"audio=", "audio:"}, "audio"},
		{[]string{"srt=", "srt:", "subtitle=", "subtitle:"}, "subtitle"},
	} {
		for _, prefix := range entry.prefixes {
			if strings.HasPrefix(lower, prefix) {
				return entry.kind, strings.TrimSpace(trimmed[len(prefix):]), true
			}
		}
	}
	if role, _, err := splitMediaRefRole(trimmed); err == nil {
		switch role {
		case MediaRoleReferenceVideo:
			// Keep the role prefix so protocols that map media.role still see it.
			return "video", trimmed, true
		case MediaRoleReferenceAudio:
			return "audio", trimmed, true
		}
	}
	return "", trimmed, false
}
