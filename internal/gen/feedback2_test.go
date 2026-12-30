package gen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// AbsRefPath turns relative local reference paths into absolute ones while
// keeping the role prefix and leaving URLs / asset ids alone.
func TestAbsRefPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "00a.png"), []byte("\x89PNG\r\n\x1a\nx"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"first_frame=00a.png", "first_frame:./00a.png", "00a.png"} {
		got := AbsRefPath(raw)
		value := got
		for _, prefix := range []string{"first_frame=", "first_frame:"} {
			if len(value) > len(prefix) && value[:len(prefix)] == prefix {
				value = value[len(prefix):]
			}
		}
		if !filepath.IsAbs(value) {
			t.Fatalf("AbsRefPath(%q) = %q, want absolute path", raw, got)
		}
		if filepath.Base(value) != "00a.png" {
			t.Fatalf("AbsRefPath(%q) base = %q", raw, filepath.Base(value))
		}
	}
	for _, keep := range []string{"asset:asset_0123abcd", "https://example.test/a.png", "data:image/png;base64,AAAA"} {
		if got := AbsRefPath(keep); got != keep {
			t.Fatalf("AbsRefPath(%q) = %q, want unchanged", keep, got)
		}
	}
}

// Multi-asset results carry roles: first image is main, extra images are variants.
func TestBuildOutputsRoles(t *testing.T) {
	duration := 4.46
	media := &assets.MediaInfo{DurationSeconds: &duration, Width: 832, Height: 480, FPS: 24, Codec: "avc"}
	list := []assets.Asset{
		{ID: "asset_a", MediaType: "image", Mime: "image/png", Size: 120},
		{ID: "asset_b", MediaType: "image", Mime: "image/png"},
		{ID: "asset_c", MediaType: "video", Mime: "video/mp4", Size: 2048, Media: media},
		{ID: "asset_d", MediaType: "text", Mime: "text/plain"},
		{ID: "asset_e", MediaType: "text", Mime: "application/x-subrip"},
	}
	outs := BuildOutputs(list)
	if len(outs) != len(list) {
		t.Fatalf("outputs = %d, want %d", len(outs), len(list))
	}
	want := map[string]string{"asset_a": "main", "asset_b": "variant", "asset_c": "main", "asset_d": "text", "asset_e": "subtitles"}
	for _, o := range outs {
		if want[o.AssetID] != o.Role {
			t.Errorf("%s role = %q, want %q", o.AssetID, o.Role, want[o.AssetID])
		}
	}
	var video Output
	for _, o := range outs {
		if o.AssetID == "asset_c" {
			video = o
		}
	}
	if video.Size != 2048 || video.Media == nil || video.Media.Width != 832 || video.Media.Height != 480 || video.Media.FPS != 24 {
		t.Fatalf("video output probe metadata = %+v", video)
	}
	if video.Media.DurationSeconds == nil || *video.Media.DurationSeconds != duration {
		t.Fatalf("video output duration = %+v", video.Media)
	}
}

// Music protocols without a duration parameter are detected as such so
// --duration is applied by the local trim instead of being silently dropped.
func TestProtocolSupportsDuration(t *testing.T) {
	noDuration := protocol.Metadata{Parameters: []protocol.Parameter{{Name: "prompt"}, {Name: "providerOptions"}}}
	if protocolSupportsDuration(noDuration) {
		t.Fatal("protocol without duration reported duration support")
	}
	withDuration := protocol.Metadata{Parameters: []protocol.Parameter{{Name: "duration", Mapping: "duration"}}}
	if !protocolSupportsDuration(withDuration) {
		t.Fatal("protocol with duration not detected")
	}
}
