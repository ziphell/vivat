package gen

import (
	"context"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func loadSeedAudioLimits(t *testing.T) protocol.Metadata {
	t.Helper()
	adapter, err := LoadAdapter("volcengine-ark-audio", protocol.CapabilityAudio)
	if err != nil {
		t.Fatal(err)
	}
	return adapter.Metadata()
}

func videoRefWithMeta(width, height, fps, seconds float64) protocol.MediaReference {
	return protocol.MediaReference{
		Kind: "video", Name: "clip.mp4",
		Metadata: map[string]any{
			protocol.MediaWidthKey:           width,
			protocol.MediaHeightKey:          height,
			protocol.MediaFPSKey:             fps,
			protocol.MediaDurationSecondsKey: seconds,
		},
	}
}

func TestValidateReferenceLimitsSeedAudio(t *testing.T) {
	md := loadSeedAudioLimits(t)
	base := Request{Capability: protocol.CapabilityAudio, Model: "doubao-seed-audio-1-5-261128", Prompt: "x"}

	ok := base
	ok.Videos = []protocol.MediaReference{videoRefWithMeta(1920, 1080, 30, 10)}
	if err := validateReferenceLimits(ok, md); err != nil {
		t.Fatalf("valid 1080p video rejected: %v", err)
	}

	lowRes := base
	lowRes.Videos = []protocol.MediaReference{videoRefWithMeta(640, 320, 30, 10)}
	if err := validateReferenceLimits(lowRes, md); err == nil || !strings.Contains(err.Error(), "minVideoShortEdge") {
		t.Fatalf("low resolution video should fail minVideoShortEdge, got %v", err)
	}

	badAspect := base
	badAspect.Videos = []protocol.MediaReference{videoRefWithMeta(1500, 500, 30, 10)} // 3.0 > 2.5, short edge 500
	if err := validateReferenceLimits(badAspect, md); err == nil || !strings.Contains(err.Error(), "maxVideoAspectRatio") {
		t.Fatalf("wide aspect video should fail maxVideoAspectRatio, got %v", err)
	}

	short := base
	short.Videos = []protocol.MediaReference{videoRefWithMeta(1280, 720, 30, 2)}
	if err := validateReferenceLimits(short, md); err == nil || !strings.Contains(err.Error(), "minVideoDurationSeconds") {
		t.Fatalf("2s video should fail minVideoDurationSeconds, got %v", err)
	}

	lowFPS := base
	lowFPS.Videos = []protocol.MediaReference{videoRefWithMeta(1280, 720, 8, 10)}
	if err := validateReferenceLimits(lowFPS, md); err == nil || !strings.Contains(err.Error(), "minVideoFPS") {
		t.Fatalf("8fps video should fail minVideoFPS, got %v", err)
	}

	tooManyAudios := base
	for i := 0; i < 2; i++ {
		tooManyAudios.Audios = append(tooManyAudios.Audios, protocol.MediaReference{
			Kind: "audio", Name: "a.wav",
			Metadata: map[string]any{protocol.MediaDurationSecondsKey: 100.0},
		})
	}
	if err := validateReferenceLimits(tooManyAudios, md); err == nil || !strings.Contains(err.Error(), "maxAudioDurationSeconds") {
		t.Fatalf("100s audio should fail maxAudioDurationSeconds, got %v", err)
	}
}

func TestValidateReferenceLimitsHappyWanTotalDuration(t *testing.T) {
	adapter, err := LoadAdapter("dashscope-happywan-video", protocol.CapabilityVideo)
	if err != nil {
		t.Fatal(err)
	}
	md := adapter.Metadata()
	req := Request{Capability: protocol.CapabilityVideo, Model: "happywan", Prompt: "x"}
	req.Videos = []protocol.MediaReference{
		videoRefWithMeta(1280, 720, 30, 30),
		videoRefWithMeta(1280, 720, 30, 20),
	}
	if err := validateReferenceLimits(req, md); err == nil || !strings.Contains(err.Error(), "maxTotalVideoDurationSeconds") {
		t.Fatalf("50s total video should fail HappyWan total limit, got %v", err)
	}
}

func TestAnnotateInputMediaMetadataFromInlineVideo(t *testing.T) {
	ref := protocol.MediaReference{
		Kind: "video", MIMEType: "video/mp4",
		DataURL: encodeQuoteDataURL("video/mp4", writeQuoteMP4Bytes(t, 3)),
	}
	req := Request{Capability: protocol.CapabilityVideo, Videos: []protocol.MediaReference{ref}}
	annotateInputMediaMetadata(&req)
	meta := req.Videos[0].Metadata
	if meta == nil {
		t.Fatal("metadata not filled")
	}
	if sec, _ := meta[protocol.MediaDurationSecondsKey].(float64); sec < 2.9 || sec > 3.1 {
		t.Fatalf("duration = %v", meta[protocol.MediaDurationSecondsKey])
	}
	if w, _ := meta[protocol.MediaWidthKey].(float64); w != 1920 {
		t.Fatalf("width = %v", meta[protocol.MediaWidthKey])
	}
	if h, _ := meta[protocol.MediaHeightKey].(float64); h != 1080 {
		t.Fatalf("height = %v", meta[protocol.MediaHeightKey])
	}
	if fps, _ := meta[protocol.MediaFPSKey].(float64); fps != 30 {
		t.Fatalf("fps = %v, want 30", meta[protocol.MediaFPSKey])
	}
	if ar, _ := meta[protocol.MediaAspectRatioKey].(float64); ar < 1.77 || ar > 1.78 {
		t.Fatalf("aspectRatio = %v, want 1.7778", meta[protocol.MediaAspectRatioKey])
	}
}

func TestRunPreflightRejectsBadReferenceBeforeUpstream(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := &config.Config{Providers: map[string]config.Provider{
		"aud": {Protocol: "volcengine-ark-audio", APIKey: "k", BaseURL: "https://example.invalid", Models: []string{"doubao-seed-audio-1-5-261128"}},
	}}
	req := Request{
		Capability: protocol.CapabilityAudio,
		ProviderID: "aud",
		Model:      "doubao-seed-audio-1-5-261128",
		Prompt:     "你好",
		Videos:     []protocol.MediaReference{videoRefWithMeta(640, 320, 30, 10)},
		DryRun:     true,
	}
	_, err := Run(context.Background(), cfg, req)
	if err == nil || !strings.Contains(err.Error(), "minVideoShortEdge") {
		t.Fatalf("Run error = %v, want local minVideoShortEdge preflight failure", err)
	}
}

func TestValidateReferenceLimitsByteSize(t *testing.T) {
	md := protocol.Metadata{
		ID: "synthetic-image",
		ReferenceLimits: &protocol.ManifestReferenceLimits{
			MaxImageBytes: 10 * 1024 * 1024,
			MaxImageWidth: 4096,
		},
	}
	ref := protocol.MediaReference{
		Kind: "image", Name: "big.png",
		Metadata: map[string]any{
			protocol.MediaSizeBytesKey: float64(11 * 1024 * 1024),
			protocol.MediaWidthKey:     float64(1024),
			protocol.MediaHeightKey:    float64(1024),
		},
	}
	req := Request{Capability: protocol.CapabilityImage, Images: []protocol.MediaReference{ref}}
	if err := validateReferenceLimits(req, md); err == nil || !strings.Contains(err.Error(), "maxImageBytes") {
		t.Fatalf("oversized image should fail maxImageBytes, got %v", err)
	}
}

func TestValidateReferenceLimitsExtendedAttributes(t *testing.T) {
	md := protocol.Metadata{
		ID: "synthetic-ext",
		ReferenceLimits: &protocol.ManifestReferenceLimits{
			RequireAlpha:           true,
			MinAudioSampleRate:     16000,
			MaxAudioChannels:       1,
			RequireSDR:             true,
			AllowedAudioCodecs:     []string{"pcm"},
			AllowedVideoContainers: []string{"mp4", "mov"},
		},
	}
	imgRef := protocol.MediaReference{Kind: "image", Name: "flat.jpg", Metadata: map[string]any{
		protocol.MediaWidthKey: float64(100), protocol.MediaHeightKey: float64(100),
		protocol.MediaHasAlphaKey: false,
	}}
	if err := validateReferenceLimits(Request{Capability: protocol.CapabilityImage, Images: []protocol.MediaReference{imgRef}}, md); err == nil || !strings.Contains(err.Error(), "requires transparency") {
		t.Fatalf("opaque image should fail RequireAlpha, got %v", err)
	}
	audioRef := protocol.MediaReference{Kind: "audio", Name: "a.wav", Metadata: map[string]any{
		protocol.MediaDurationSecondsKey: float64(2), protocol.MediaSampleRateKey: float64(8000),
		protocol.MediaChannelsKey: float64(2), protocol.MediaAudioCodecKey: "mp3",
	}}
	if err := validateReferenceLimits(Request{Capability: protocol.CapabilityAudio, Audios: []protocol.MediaReference{audioRef}}, protocol.Metadata{ID: "synthetic-audio", ReferenceLimits: &protocol.ManifestReferenceLimits{MinAudioSampleRate: 16000}}); err == nil || !strings.Contains(err.Error(), "minAudioSampleRate") {
		t.Fatalf("8kHz audio should fail minAudioSampleRate, got %v", err)
	}
	if err := validateReferenceLimits(Request{Capability: protocol.CapabilityAudio, Audios: []protocol.MediaReference{audioRef}}, protocol.Metadata{ID: "synthetic-audio", ReferenceLimits: &protocol.ManifestReferenceLimits{MaxAudioChannels: 1}}); err == nil || !strings.Contains(err.Error(), "maxAudioChannels") {
		t.Fatalf("stereo audio should fail maxAudioChannels, got %v", err)
	}
	if err := validateReferenceLimits(Request{Capability: protocol.CapabilityAudio, Audios: []protocol.MediaReference{audioRef}}, protocol.Metadata{ID: "synthetic-audio", ReferenceLimits: &protocol.ManifestReferenceLimits{AllowedAudioCodecs: []string{"pcm"}}}); err == nil || !strings.Contains(err.Error(), "audio codec") {
		t.Fatalf("mp3 audio should fail allowedAudioCodecs, got %v", err)
	}
	hdrRef := protocol.MediaReference{Kind: "video", Name: "hdr.mp4", Metadata: map[string]any{
		protocol.MediaDurationSecondsKey: float64(5), protocol.MediaWidthKey: float64(1920), protocol.MediaHeightKey: float64(1080),
		protocol.MediaColorTransferKey: "hdr", protocol.MediaContainerKey: "mp4",
	}}
	if err := validateReferenceLimits(Request{Capability: protocol.CapabilityVideo, Videos: []protocol.MediaReference{hdrRef}}, md); err == nil || !strings.Contains(err.Error(), "SDR") {
		t.Fatalf("HDR video should fail RequireSDR, got %v", err)
	}
	mkvRef := protocol.MediaReference{Kind: "video", Name: "clip.mkv", Metadata: map[string]any{
		protocol.MediaDurationSecondsKey: float64(5), protocol.MediaWidthKey: float64(1920), protocol.MediaHeightKey: float64(1080),
		protocol.MediaColorTransferKey: "sdr", protocol.MediaContainerKey: "mkv",
	}}
	if err := validateReferenceLimits(Request{Capability: protocol.CapabilityVideo, Videos: []protocol.MediaReference{mkvRef}}, md); err == nil || !strings.Contains(err.Error(), "container") {
		t.Fatalf("mkv video should fail allowedVideoContainers, got %v", err)
	}
}
