package gen

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestSelectorContextExposesInputVideoResolutionAndFPS(t *testing.T) {
	req := Request{
		Capability: protocol.CapabilityVideo,
		Videos: []protocol.MediaReference{{
			URL: "https://cdn.example/in.mp4",
			Metadata: map[string]any{
				protocol.MediaWidthKey:  1920.0,
				protocol.MediaHeightKey: 1080.0,
				protocol.MediaFPSKey:    30.0,
			},
		}},
	}
	ctx := selectorContext(req, "", nil, pricing.Usage{})
	if ctx["input_resolution"] != "1080p" || ctx["fps"] != "30" {
		t.Fatalf("selector ctx = %#v", ctx)
	}
	// Explicit provider fps overrides the probed input fps.
	req.ProviderOptions = map[string]map[string]any{"p": {"fps": 60.0}}
	ctx = selectorContext(req, "", nil, pricing.Usage{})
	if ctx["fps"] != "60" {
		t.Fatalf("fps override = %#v", ctx)
	}
}

func TestExistingFileIDMetadataUsedForEstimateAndDryRun(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/files/file_abc" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"id":"file_abc","kind":"video","mime_type":"video/mp4","filename":"in.mp4","width":1920,"height":1080,"duration_ms":8000,"status":"ready"}`))
	}))
	defer srv.Close()
	req := Request{
		Capability: protocol.CapabilityVideo,
		Videos: []protocol.MediaReference{{
			Kind: "video", URL: "vivat_file://file_abc",
			Metadata: map[string]any{
				protocol.MediaWidthKey:           640.0,
				protocol.MediaHeightKey:          360.0,
				protocol.MediaDurationSecondsKey: 2.0,
			},
		}},
	}
	annotateVivatFileMetadata(context.Background(), &req, srv.URL, "sk-test", "vivat-api-toolkit-video-matte")
	meta := req.Videos[0].Metadata
	if meta == nil || meta[protocol.MediaWidthKey] != float64(1920) || meta[protocol.MediaHeightKey] != float64(1080) ||
		meta[protocol.MediaDurationSecondsKey] != float64(8) {
		t.Fatalf("server metadata should override frontend hints: %#v", meta)
	}
	ctx := selectorContext(req, "", nil, pricing.Usage{})
	if ctx["input_resolution"] != "1080p" {
		t.Fatalf("input_resolution = %q", ctx["input_resolution"])
	}
	ref, err := ResolveMediaRef("vivat_file://file_abc", "video")
	if err != nil || ref.URL != "vivat_file://file_abc" {
		t.Fatalf("ResolveMediaRef = %#v err=%v", ref, err)
	}
}
