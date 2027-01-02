package gen

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	"github.com/vivat-ai/vivat/internal/materialize"
	"github.com/vivat-ai/vivat/internal/mediaprobe"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// annotateInputMediaMetadata probes local/inlined input references once and
// caches duration/resolution/aspect/fps/hasAudio in MediaReference.Metadata.
// Asset refs already carry this metadata from the asset library and are not
// re-probed.
func annotateInputMediaMetadata(req *Request) {
	if req == nil {
		return
	}
	for _, group := range []struct {
		kind string
		refs *[]protocol.MediaReference
	}{
		{"image", &req.Images},
		{"video", &req.Videos},
		{"audio", &req.Audios},
	} {
		for i := range *group.refs {
			ref := &(*group.refs)[i]
			if hasRefMediaMetadata(*ref, group.kind) {
				continue
			}
			probeAndFillRefMedia(ref, group.kind)
		}
	}
}

// annotateVivatFileMetadata fetches Files API metadata for existing
// vivat_file://<id> references (width/height/duration) so dry-run/estimates
// can match selector-based tiers without downloading or re-uploading the file.
// Best-effort: failures leave the reference without metadata.
func annotateVivatFileMetadata(ctx context.Context, req *Request, baseURL, apiKey, protocolID string) {
	if req == nil || !materialize.IsOfficialGatewayProvider(protocolID) || strings.TrimSpace(apiKey) == "" {
		return
	}
	for _, group := range []struct {
		kind string
		refs *[]protocol.MediaReference
	}{
		{"image", &req.Images}, {"video", &req.Videos}, {"audio", &req.Audios},
	} {
		for i := range *group.refs {
			ref := &(*group.refs)[i]
			u := strings.TrimSpace(ref.URL)
			if !strings.HasPrefix(u, "vivat_file://") {
				continue
			}
			fileID := strings.TrimPrefix(u, "vivat_file://")
			if fileID == "" {
				continue
			}
			info, err := materialize.FetchVivatFileInfo(ctx, baseURL, apiKey, fileID)
			if err != nil || info == nil {
				continue
			}
			if info.MimeType != "" && ref.MIMEType == "" {
				ref.MIMEType = info.MimeType
			}
			if info.Filename != "" && ref.Name == "" {
				ref.Name = info.Filename
			}
			if ref.Metadata == nil {
				ref.Metadata = map[string]any{}
			}
			// Server-probed Files API metadata is authoritative and overrides
			// any client-provided hints; only positive values are applied so a
			// missing server field leaves the frontend best-effort hint intact.
			setFloatMeta := func(key string, v float64) {
				if v > 0 {
					ref.Metadata[key] = v
				}
			}
			if info.DurationMs > 0 {
				setFloatMeta(protocol.MediaDurationSecondsKey, float64(info.DurationMs)/1000)
			}
			setFloatMeta(protocol.MediaWidthKey, float64(info.Width))
			setFloatMeta(protocol.MediaHeightKey, float64(info.Height))
			if info.FPS > 0 {
				setFloatMeta(protocol.MediaFPSKey, info.FPS)
			}
		}
	}
}

func hasRefMediaMetadata(ref protocol.MediaReference, kind string) bool {
	if ref.Metadata == nil {
		return false
	}
	switch kind {
	case "image":
		_, w := metaFloat(ref.Metadata, protocol.MediaWidthKey)
		_, h := metaFloat(ref.Metadata, protocol.MediaHeightKey)
		return w && h
	case "video":
		_, d := metaFloat(ref.Metadata, protocol.MediaDurationSecondsKey)
		_, w := metaFloat(ref.Metadata, protocol.MediaWidthKey)
		return d && w
	case "audio":
		_, d := metaFloat(ref.Metadata, protocol.MediaDurationSecondsKey)
		return d
	}
	return false
}

// probeAndFillRefMedia probes an inline data-URL reference and merges the
// missing metadata keys. Remote URLs are not fetched.
func probeAndFillRefMedia(ref *protocol.MediaReference, kind string) {
	if ref == nil || !strings.HasPrefix(ref.DataURL, "data:") {
		return
	}
	_, payload, ok := strings.Cut(ref.DataURL, ",")
	if !ok {
		return
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(data) == 0 {
		return
	}
	f, err := os.CreateTemp("", "vivat-media-*")
	if err != nil {
		return
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return
	}
	if err := f.Close(); err != nil {
		return
	}
	if ref.Metadata == nil {
		ref.Metadata = map[string]any{}
	}
	if _, exists := ref.Metadata[protocol.MediaSizeBytesKey]; !exists && len(data) > 0 {
		ref.Metadata[protocol.MediaSizeBytesKey] = float64(len(data))
	}
	mimeType := strings.TrimSpace(ref.MIMEType)
	if mimeType == "" {
		mimeType = dataURLMimeType(ref.DataURL)
	}
	info := mediaprobe.ProbeMediaFile(name, mimeType, kind)
	if info == nil {
		return
	}
	fillRefMediaMetadata(ref, info)
}

func dataURLMimeType(dataURL string) string {
	header, _, ok := strings.Cut(dataURL, ",")
	if !ok {
		return ""
	}
	header = strings.TrimPrefix(header, "data:")
	if i := strings.Index(header, ";"); i >= 0 {
		header = header[:i]
	}
	return strings.TrimSpace(header)
}

func fillRefMediaMetadata(ref *protocol.MediaReference, info *mediaprobe.MediaInfo) {
	if ref == nil || info == nil {
		return
	}
	if ref.Metadata == nil {
		ref.Metadata = map[string]any{}
	}
	setFloatMeta := func(key string, v float64) {
		if v > 0 {
			if _, exists := ref.Metadata[key]; !exists {
				ref.Metadata[key] = v
			}
		}
	}
	if info.DurationSeconds != nil {
		setFloatMeta(protocol.MediaDurationSecondsKey, *info.DurationSeconds)
	}
	setFloatMeta(protocol.MediaWidthKey, float64(info.Width))
	setFloatMeta(protocol.MediaHeightKey, float64(info.Height))
	setFloatMeta(protocol.MediaAspectRatioKey, info.AspectRatio)
	setFloatMeta(protocol.MediaFPSKey, info.FPS)
	if info.HasAudio != nil {
		if _, exists := ref.Metadata[protocol.MediaHasAudioKey]; !exists {
			ref.Metadata[protocol.MediaHasAudioKey] = *info.HasAudio
		}
	}
	if info.Orientation != nil {
		if _, exists := ref.Metadata[protocol.MediaOrientationKey]; !exists {
			ref.Metadata[protocol.MediaOrientationKey] = float64(*info.Orientation)
		}
	}
	if info.HasAlpha != nil {
		if _, exists := ref.Metadata[protocol.MediaHasAlphaKey]; !exists {
			ref.Metadata[protocol.MediaHasAlphaKey] = *info.HasAlpha
		}
	}
	if info.HasVideo != nil {
		if _, exists := ref.Metadata[protocol.MediaHasVideoKey]; !exists {
			ref.Metadata[protocol.MediaHasVideoKey] = *info.HasVideo
		}
	}
	if info.Container != "" {
		if _, exists := ref.Metadata[protocol.MediaContainerKey]; !exists {
			ref.Metadata[protocol.MediaContainerKey] = info.Container
		}
	}
	setFloatMeta(protocol.MediaRotationKey, float64(info.Rotation))
	setFloatMeta(protocol.MediaSampleRateKey, float64(info.SampleRate))
	setFloatMeta(protocol.MediaChannelsKey, float64(info.Channels))
	setFloatMeta(protocol.MediaBitrateKbpsKey, float64(info.BitrateKbps))
	setFloatMeta(protocol.MediaBitDepthKey, float64(info.BitDepth))
	if info.AudioCodec != "" {
		if _, exists := ref.Metadata[protocol.MediaAudioCodecKey]; !exists {
			ref.Metadata[protocol.MediaAudioCodecKey] = info.AudioCodec
		}
	}
	if info.ColorTransfer != "" {
		if _, exists := ref.Metadata[protocol.MediaColorTransferKey]; !exists {
			ref.Metadata[protocol.MediaColorTransferKey] = info.ColorTransfer
		}
	}
}

func metaFloat(meta map[string]any, key string) (float64, bool) {
	if meta == nil {
		return 0, false
	}
	v, ok := meta[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

// validateReferenceLimits enforces the manifest's declared input geometry and
// duration limits locally (using known metadata) before any paid upstream
// request is sent. Unknown metadata (remote URLs) is skipped — the provider
// remains the fallback authority for unprobed inputs.
func validateReferenceLimits(req Request, md protocol.Metadata) error {
	lim := md.ReferenceLimits
	if lim == nil {
		return nil
	}
	if err := validateMediaGroupLimits(md.ID, "image", req.Images, lim); err != nil {
		return err
	}
	if err := validateMediaGroupLimits(md.ID, "video", req.Videos, lim); err != nil {
		return err
	}
	return validateMediaGroupLimits(md.ID, "audio", req.Audios, lim)
}

func validateMediaGroupLimits(protocolID, kind string, refs []protocol.MediaReference, lim *protocol.ManifestReferenceLimits) error {
	if len(refs) == 0 {
		return nil
	}
	total := 0.0
	allDurationsKnown := true
	for i, ref := range refs {
		label := refLabel(kind, i, ref)
		width, hasWidth := metaFloat(ref.Metadata, protocol.MediaWidthKey)
		height, hasHeight := metaFloat(ref.Metadata, protocol.MediaHeightKey)
		ratio, hasRatio := metaFloat(ref.Metadata, protocol.MediaAspectRatioKey)
		if (!hasRatio || ratio <= 0) && hasWidth && hasHeight && height > 0 {
			ratio, hasRatio = width/height, true
		}
		if size, ok := metaFloat(ref.Metadata, protocol.MediaSizeBytesKey); ok && size > 0 {
			maxBytes := lim.MaxImageBytes
			if kind == "video" {
				maxBytes = lim.MaxVideoBytes
			} else if kind == "audio" {
				maxBytes = lim.MaxAudioBytes
			}
			if maxBytes > 0 && size > float64(maxBytes) {
				return fmt.Errorf("%s size %.0f bytes exceeds protocol %s max%sBytes %d — refusing before the upstream request", label, size, protocolID, titleKind(kind), maxBytes)
			}
		}
		// Container allow-list (when known).
		if container, ok := ref.Metadata[protocol.MediaContainerKey].(string); ok && container != "" {
			allowed := lim.AllowedVideoContainers
			if kind == "audio" {
				allowed = lim.AllowedAudioContainers
			}
			if len(allowed) > 0 {
				matched := false
				for _, a := range allowed {
					if strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(container)) {
						matched = true
						break
					}
				}
				if !matched {
					return fmt.Errorf("%s container %s is not allowed by protocol %s (allowed: %s) — refusing before the upstream request", label, container, protocolID, strings.Join(allowed, ", "))
				}
			}
		}
		if kind == "image" {
			if alpha, ok := ref.Metadata[protocol.MediaHasAlphaKey].(bool); ok {
				if lim.RequireAlpha && !alpha {
					return fmt.Errorf("%s has no alpha channel but protocol %s requires transparency — refusing before the upstream request", label, protocolID)
				}
				if lim.ForbidAlpha && alpha {
					return fmt.Errorf("%s has an alpha channel but protocol %s does not accept transparency — refusing before the upstream request", label, protocolID)
				}
			}
		}
		if kind == "audio" {
			if sr, ok := metaFloat(ref.Metadata, protocol.MediaSampleRateKey); ok && sr > 0 {
				if lim.MinAudioSampleRate > 0 && sr < float64(lim.MinAudioSampleRate) {
					return fmt.Errorf("%s sample rate %.0fHz is below protocol %s minAudioSampleRate %d — refusing before the upstream request", label, sr, protocolID, lim.MinAudioSampleRate)
				}
				if lim.MaxAudioSampleRate > 0 && sr > float64(lim.MaxAudioSampleRate) {
					return fmt.Errorf("%s sample rate %.0fHz exceeds protocol %s maxAudioSampleRate %d — refusing before the upstream request", label, sr, protocolID, lim.MaxAudioSampleRate)
				}
			}
			if ch, ok := metaFloat(ref.Metadata, protocol.MediaChannelsKey); ok && ch > 0 {
				if lim.MinAudioChannels > 0 && ch < float64(lim.MinAudioChannels) {
					return fmt.Errorf("%s has %.0f channel(s), below protocol %s minAudioChannels %d — refusing before the upstream request", label, ch, protocolID, lim.MinAudioChannels)
				}
				if lim.MaxAudioChannels > 0 && ch > float64(lim.MaxAudioChannels) {
					return fmt.Errorf("%s has %.0f channel(s), above protocol %s maxAudioChannels %d — refusing before the upstream request", label, ch, protocolID, lim.MaxAudioChannels)
				}
			}
			if br, ok := metaFloat(ref.Metadata, protocol.MediaBitrateKbpsKey); ok && br > 0 && lim.MaxAudioBitrateKbps > 0 && br > float64(lim.MaxAudioBitrateKbps) {
				return fmt.Errorf("%s bitrate %.0fkbps exceeds protocol %s maxAudioBitrateKbps %d — refusing before the upstream request", label, br, protocolID, lim.MaxAudioBitrateKbps)
			}
			if codec, ok := ref.Metadata[protocol.MediaAudioCodecKey].(string); ok && codec != "" && len(lim.AllowedAudioCodecs) > 0 {
				matched := false
				for _, a := range lim.AllowedAudioCodecs {
					if strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(codec)) {
						matched = true
						break
					}
				}
				if !matched {
					return fmt.Errorf("%s audio codec %s is not allowed by protocol %s (allowed: %s) — refusing before the upstream request", label, codec, protocolID, strings.Join(lim.AllowedAudioCodecs, ", "))
				}
			}
		}
		if kind == "video" {
			if br, ok := metaFloat(ref.Metadata, protocol.MediaBitrateKbpsKey); ok && br > 0 {
				if lim.MinVideoBitrateKbps > 0 && br < float64(lim.MinVideoBitrateKbps) {
					return fmt.Errorf("%s bitrate %.0fkbps is below protocol %s minVideoBitrateKbps %d — refusing before the upstream request", label, br, protocolID, lim.MinVideoBitrateKbps)
				}
				if lim.MaxVideoBitrateKbps > 0 && br > float64(lim.MaxVideoBitrateKbps) {
					return fmt.Errorf("%s bitrate %.0fkbps exceeds protocol %s maxVideoBitrateKbps %d — refusing before the upstream request", label, br, protocolID, lim.MaxVideoBitrateKbps)
				}
			}
			if bd, ok := metaFloat(ref.Metadata, protocol.MediaBitDepthKey); ok && bd > 0 {
				if lim.MinVideoBitDepth > 0 && bd < float64(lim.MinVideoBitDepth) {
					return fmt.Errorf("%s bit depth %.0f is below protocol %s minVideoBitDepth %d — refusing before the upstream request", label, bd, protocolID, lim.MinVideoBitDepth)
				}
				if lim.MaxVideoBitDepth > 0 && bd > float64(lim.MaxVideoBitDepth) {
					return fmt.Errorf("%s bit depth %.0f exceeds protocol %s maxVideoBitDepth %d — refusing before the upstream request", label, bd, protocolID, lim.MaxVideoBitDepth)
				}
			}
			if lim.RequireSDR {
				if transfer, ok := ref.Metadata[protocol.MediaColorTransferKey].(string); ok && strings.EqualFold(transfer, "hdr") {
					return fmt.Errorf("%s is HDR but protocol %s accepts SDR input only — refusing before the upstream request", label, protocolID)
				}
			}
		}
		switch kind {
		case "image":
			if hasWidth {
				if lim.MinImageWidth > 0 && width < float64(lim.MinImageWidth) {
					return fmt.Errorf("%s width %.0fpx is below protocol %s minImageWidth %dpx — refusing before the upstream request", label, width, protocolID, lim.MinImageWidth)
				}
				if lim.MaxImageWidth > 0 && width > float64(lim.MaxImageWidth) {
					return fmt.Errorf("%s width %.0fpx exceeds protocol %s maxImageWidth %dpx — refusing before the upstream request", label, width, protocolID, lim.MaxImageWidth)
				}
			}
			if hasHeight {
				if lim.MinImageHeight > 0 && height < float64(lim.MinImageHeight) {
					return fmt.Errorf("%s height %.0fpx is below protocol %s minImageHeight %dpx — refusing before the upstream request", label, height, protocolID, lim.MinImageHeight)
				}
				if lim.MaxImageHeight > 0 && height > float64(lim.MaxImageHeight) {
					return fmt.Errorf("%s height %.0fpx exceeds protocol %s maxImageHeight %dpx — refusing before the upstream request", label, height, protocolID, lim.MaxImageHeight)
				}
			}
			if hasRatio && ratio > 0 {
				if lim.MinImageAspectRatio > 0 && ratio < lim.MinImageAspectRatio {
					return fmt.Errorf("%s aspect ratio %.3f is below protocol %s minImageAspectRatio %.3f — refusing before the upstream request", label, ratio, protocolID, lim.MinImageAspectRatio)
				}
				if lim.MaxImageAspectRatio > 0 && ratio > lim.MaxImageAspectRatio {
					return fmt.Errorf("%s aspect ratio %.3f exceeds protocol %s maxImageAspectRatio %.3f — refusing before the upstream request", label, ratio, protocolID, lim.MaxImageAspectRatio)
				}
			}
		case "video":
			if hasWidth {
				if lim.MinVideoWidth > 0 && width < float64(lim.MinVideoWidth) {
					return fmt.Errorf("%s width %.0fpx is below protocol %s minVideoWidth %dpx — refusing before the upstream request", label, width, protocolID, lim.MinVideoWidth)
				}
				if lim.MaxVideoWidth > 0 && width > float64(lim.MaxVideoWidth) {
					return fmt.Errorf("%s width %.0fpx exceeds protocol %s maxVideoWidth %dpx — refusing before the upstream request", label, width, protocolID, lim.MaxVideoWidth)
				}
			}
			if hasHeight {
				if lim.MinVideoHeight > 0 && height < float64(lim.MinVideoHeight) {
					return fmt.Errorf("%s height %.0fpx is below protocol %s minVideoHeight %dpx — refusing before the upstream request", label, height, protocolID, lim.MinVideoHeight)
				}
				if lim.MaxVideoHeight > 0 && height > float64(lim.MaxVideoHeight) {
					return fmt.Errorf("%s height %.0fpx exceeds protocol %s maxVideoHeight %dpx — refusing before the upstream request", label, height, protocolID, lim.MaxVideoHeight)
				}
			}
			if hasWidth && hasHeight {
				short := width
				if height < short {
					short = height
				}
				if lim.MinVideoShortEdge > 0 && short < float64(lim.MinVideoShortEdge) {
					return fmt.Errorf("%s short edge %.0fpx is below protocol %s minVideoShortEdge %dpx — refusing before the upstream request", label, short, protocolID, lim.MinVideoShortEdge)
				}
				if lim.MaxVideoShortEdge > 0 && short > float64(lim.MaxVideoShortEdge) {
					return fmt.Errorf("%s short edge %.0fpx exceeds protocol %s maxVideoShortEdge %dpx — refusing before the upstream request", label, short, protocolID, lim.MaxVideoShortEdge)
				}
			}
			if hasRatio && ratio > 0 {
				if lim.MinVideoAspectRatio > 0 && ratio < lim.MinVideoAspectRatio {
					return fmt.Errorf("%s aspect ratio %.3f is below protocol %s minVideoAspectRatio %.3f — refusing before the upstream request", label, ratio, protocolID, lim.MinVideoAspectRatio)
				}
				if lim.MaxVideoAspectRatio > 0 && ratio > lim.MaxVideoAspectRatio {
					return fmt.Errorf("%s aspect ratio %.3f exceeds protocol %s maxVideoAspectRatio %.3f — refusing before the upstream request", label, ratio, protocolID, lim.MaxVideoAspectRatio)
				}
			}
			if fps, ok := metaFloat(ref.Metadata, protocol.MediaFPSKey); ok && fps > 0 {
				if lim.MinVideoFPS > 0 && fps < lim.MinVideoFPS {
					return fmt.Errorf("%s frame rate %.3gfps is below protocol %s minVideoFPS %g — refusing before the upstream request", label, fps, protocolID, lim.MinVideoFPS)
				}
				if lim.MaxVideoFPS > 0 && fps > lim.MaxVideoFPS {
					return fmt.Errorf("%s frame rate %.3gfps exceeds protocol %s maxVideoFPS %g — refusing before the upstream request", label, fps, protocolID, lim.MaxVideoFPS)
				}
			}
		}
		if seconds, ok := metaFloat(ref.Metadata, protocol.MediaDurationSecondsKey); ok && seconds > 0 && (kind == "video" || kind == "audio") {
			total += seconds
			minDur, maxDur := lim.MinVideoDurationSeconds, lim.MaxVideoDurationSeconds
			if kind == "audio" {
				minDur, maxDur = lim.MinAudioDurationSeconds, lim.MaxAudioDurationSeconds
			}
			if minDur > 0 && seconds < minDur {
				return fmt.Errorf("%s duration %.2fs is below protocol %s min%sDurationSeconds %g — refusing before the upstream request", label, seconds, protocolID, titleKind(kind), minDur)
			}
			if maxDur > 0 && seconds > maxDur {
				return fmt.Errorf("%s duration %.2fs exceeds protocol %s max%sDurationSeconds %g — refusing before the upstream request", label, seconds, protocolID, titleKind(kind), maxDur)
			}
		} else if kind == "video" || kind == "audio" {
			allDurationsKnown = false
		}
	}
	if allDurationsKnown && total > 0 {
		maxTotal := lim.MaxTotalVideoDurationSeconds
		unit := "video"
		if kind == "audio" {
			maxTotal = lim.MaxTotalAudioDurationSeconds
			unit = "audio"
		}
		if maxTotal > 0 && total > maxTotal {
			return fmt.Errorf("%s references total %.2fs exceeds protocol %s maxTotal%sDurationSeconds %g — refusing before the upstream request", unit, total, protocolID, titleKind(kind), maxTotal)
		}
	}
	return nil
}

func refLabel(kind string, index int, ref protocol.MediaReference) string {
	name := strings.TrimSpace(ref.Name)
	if name == "" {
		name = strings.TrimSpace(ref.ID)
	}
	if name == "" {
		name = "inline"
	}
	return fmt.Sprintf("reference %s %d (%s)", kind, index+1, name)
}

func titleKind(kind string) string {
	if kind == "" {
		return ""
	}
	return strings.ToUpper(kind[:1]) + kind[1:]
}
