package understand

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/modelcaps"
	"github.com/vivat-ai/vivat/internal/recording"
)

func mp4TestBox(typ string, payload []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, uint32(8+len(payload)))
	b.WriteString(typ)
	b.Write(payload)
	return b.Bytes()
}

// writeSyntheticMP4 writes a minimal 5s 1920x1080 video container that
// timeline.ProbeFile / recording.ProbeMedia understand without Chromium.
func writeSyntheticMP4(t *testing.T, path string) {
	t.Helper()
	mvhd := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhd[12:16], 1000)
	binary.BigEndian.PutUint32(mvhd[16:20], 5000)
	tkhd := make([]byte, 84)
	binary.BigEndian.PutUint32(tkhd[len(tkhd)-8:len(tkhd)-4], 1920<<16)
	binary.BigEndian.PutUint32(tkhd[len(tkhd)-4:], 1080<<16)
	mdhd := make([]byte, 20)
	binary.BigEndian.PutUint32(mdhd[12:16], 90000)
	binary.BigEndian.PutUint32(mdhd[16:20], 450000)
	hdlr := make([]byte, 24)
	copy(hdlr[8:12], "vide")
	stsdEntry := make([]byte, 96)
	copy(stsdEntry[4:8], "avc1")
	binary.BigEndian.PutUint16(stsdEntry[32:34], 1920)
	binary.BigEndian.PutUint16(stsdEntry[34:36], 1080)
	stsdPayload := make([]byte, 8)
	binary.BigEndian.PutUint32(stsdPayload[4:8], 1)
	stsdPayload = append(stsdPayload, stsdEntry...)
	sttsPayload := make([]byte, 16)
	binary.BigEndian.PutUint32(sttsPayload[4:8], 1)
	binary.BigEndian.PutUint32(sttsPayload[8:12], 150)
	binary.BigEndian.PutUint32(sttsPayload[12:16], 3000)
	var stbl bytes.Buffer
	stbl.Write(mp4TestBox("stsd", stsdPayload))
	stbl.Write(mp4TestBox("stts", sttsPayload))
	var minf bytes.Buffer
	minf.Write(mp4TestBox("stbl", stbl.Bytes()))
	var mdia bytes.Buffer
	mdia.Write(mp4TestBox("mdhd", mdhd))
	mdia.Write(mp4TestBox("hdlr", hdlr))
	mdia.Write(mp4TestBox("minf", minf.Bytes()))
	var trak bytes.Buffer
	trak.Write(mp4TestBox("tkhd", tkhd))
	trak.Write(mp4TestBox("mdia", mdia.Bytes()))
	var moov bytes.Buffer
	moov.Write(mp4TestBox("mvhd", mvhd))
	moov.Write(mp4TestBox("trak", trak.Bytes()))
	var file bytes.Buffer
	file.Write(mp4TestBox("ftyp", []byte("isom\x00\x00\x02\x00isomiso2")))
	file.Write(mp4TestBox("moov", moov.Bytes()))
	if err := os.WriteFile(path, file.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestUnderstandNativeVideoRoute(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	mp4 := filepath.Join(t.TempDir(), "clip.mp4")
	writeSyntheticMP4(t, mp4)

	var mu = make(chan struct{}, 1)
	mu <- struct{}{}
	var uploadCalls int
	var upBytes []byte
	var respBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-mu
		defer func() { mu <- struct{}{} }()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/files":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			f, _, err := r.FormFile("file")
			if err != nil {
				http.Error(w, "no file: "+err.Error(), 400)
				return
			}
			upBytes, _ = io.ReadAll(f)
			uploadCalls++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"file-video-1","purpose":"user_data","status":"processing","filename":"clip.mp4"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/responses":
			_ = json.NewDecoder(r.Body).Decode(&respBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"native video answer"}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{
		Models: config.Models{
			Defaults: map[string]string{"text": "ark/video-model"},
			Capabilities: map[string]config.ModelCapabilities{
				"ark/video-model": {Inputs: []string{"text", "image", "audio", "video"}},
			},
		},
		Providers: map[string]config.Provider{
			"ark": {Protocol: "volcengine-ark-responses", APIKey: "ark-key", BaseURL: srv.URL, Models: []string{"video-model"}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}

	probe, err := recording.ProbeMedia(mp4)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	menu := ProbeRoutes(cfg, probe)
	foundVideo, avail := false, false
	for _, r := range menu {
		if r.Mode == ModeVideo {
			foundVideo = true
			avail = r.Available
		}
	}
	if !foundVideo || !avail {
		t.Fatalf("video route not offered for a video-capable model: %+v", menu)
	}

	res, err := Run(context.Background(), cfg, Options{Ref: mp4, Mode: ModeVideo, FPS: 2, Prompt: "what happens in the video?"})
	if err != nil {
		t.Fatalf("native video understand: %v", err)
	}
	if res.Route != ModeVideo || res.Text != "native video answer" {
		t.Fatalf("result = %+v", res)
	}
	if len(res.Frames) != 0 || res.Transcript != "" || res.ExtractedAudio != nil {
		t.Fatalf("native route should not extract frames/audio/transcript: %+v", res)
	}
	if !strings.Contains(res.Facts, "via native-video") || !strings.Contains(res.Facts, "native") || !strings.Contains(res.Facts, "provider fps 2.0") {
		t.Fatalf("facts = %q", res.Facts)
	}

	<-mu
	calls, raw, body := uploadCalls, string(upBytes), respBody
	mu <- struct{}{}
	if calls != 1 || len(raw) == 0 || raw[:4] != "ftyp" {
		// the synthetic mp4 starts with the ftyp box size then "ftyp"
		if calls != 1 || len(raw) < 12 || !strings.Contains(raw[:16], "ftyp") {
			t.Fatalf("video upload calls=%d bytes=%d", calls, len(raw))
		}
	}
	bodyJSON, _ := json.Marshal(body)
	if !strings.Contains(string(bodyJSON), `"input_video"`) || !strings.Contains(string(bodyJSON), `"file-video-1"`) {
		t.Fatalf("responses body did not carry the uploaded video: %s", bodyJSON)
	}
	if !strings.Contains(string(bodyJSON), "what happens in the video?") {
		t.Fatalf("responses body missing prompt: %s", bodyJSON)
	}
	// The system instruction should describe the attached video, not frames.
	if !strings.Contains(string(bodyJSON), "The attached video file is the source media") {
		t.Fatalf("responses body missing native video instruction: %s", bodyJSON)
	}

	// Cached prepared evidence for the native route stays valid and reuses the video reference.
	res2, err := Run(context.Background(), cfg, Options{Ref: mp4, Mode: ModeVideo, FPS: 2, Prompt: "again"})
	if err != nil || !res2.Cached || res2.Route != ModeVideo {
		t.Fatalf("cached native call = %+v (%v)", res2, err)
	}
}

func TestNativeVideoRouteMissingReasons(t *testing.T) {
	caps := modelcaps.Resolve(&config.Config{
		Models: config.Models{Capabilities: map[string]config.ModelCapabilities{
			"p/m": {Inputs: []string{"text", "image", "audio", "video"}},
		}},
	}, "p", "m", "proto")
	base := mediaFacts{HasPicture: true, IsVideo: true, HasAudio: true, DurationMs: 5000, WindowMs: 5000}
	if missing := missingFor(ModeVideo, base, caps, false); len(missing) != 0 {
		t.Fatalf("full video missing = %v", missing)
	}
	// Auto never picks native video: third-party endpoints often use a fixed
	// low internal fps; local frame/audio preparation stays the default.
	route, err := chooseRoute(ModeAuto, base, caps, false)
	if err != nil || route == ModeVideo {
		t.Fatalf("auto route = %q (%v), must not pick native video by default", route, err)
	}
	// --from/--to and --no-audio are supported on the explicit video route via remux.
	windowed := base
	windowed.Windowed = true
	if missing := missingFor(ModeVideo, windowed, caps, false); len(missing) != 0 {
		t.Fatalf("windowed video should be supported: %v", missing)
	}
	noAudio := base
	noAudio.AudioIgnored = true
	if missing := missingFor(ModeVideo, noAudio, caps, false); len(missing) != 0 {
		t.Fatalf("no-audio video should be supported: %v", missing)
	}
	noCap := caps
	noCap.Video = false
	noCap.Inputs = []string{"text", "image"}
	if missing := missingFor(ModeVideo, base, noCap, false); len(missing) == 0 || !strings.Contains(strings.Join(missing, ";"), "video input") {
		t.Fatalf("no-capacity video missing = %v", missing)
	}
	sampling := base
	sampling.FrameSampling = true
	if missing := missingFor(ModeVideo, sampling, caps, false); len(missing) == 0 || !strings.Contains(strings.Join(missing, ";"), "frame sampling") {
		t.Fatalf("frame-sampling video missing = %v", missing)
	}
	route, err = chooseRoute(ModeAuto, sampling, caps, false)
	if err != nil || route == ModeVideo {
		t.Fatalf("sampling auto route = %q (%v), must use a frames route", route, err)
	}
	if _, err := chooseRoute(ModeVideo, sampling, caps, false); err == nil || !strings.Contains(err.Error(), "frame sampling") {
		t.Fatalf("explicit video with sampling err = %v", err)
	}
}

func TestNativeVideoRemuxOptions(t *testing.T) {
	if _, need := nativeVideoRemuxOptions(0, 5000, 5000, false, true); need {
		t.Fatal("full clip with audio must not need remux")
	}
	opts, need := nativeVideoRemuxOptions(1000, 3000, 5000, false, true)
	if !need || opts.TrimStart != 1 || opts.TrimEnd != 3 || opts.DiscardAudio {
		t.Fatalf("from/to options = %+v need=%v", opts, need)
	}
	opts, need = nativeVideoRemuxOptions(0, 3000, 5000, false, true)
	if !need || opts.TrimStart != 0 || opts.TrimEnd != 3 {
		t.Fatalf("to-only options = %+v need=%v", opts, need)
	}
	opts, need = nativeVideoRemuxOptions(1000, 5000, 5000, false, true)
	if !need || opts.TrimStart != 1 || opts.TrimEnd != 0 {
		t.Fatalf("from-only options = %+v need=%v", opts, need)
	}
	opts, need = nativeVideoRemuxOptions(0, 5000, 5000, true, true)
	if !need || !opts.DiscardAudio || opts.TrimStart != 0 || opts.TrimEnd != 0 {
		t.Fatalf("mute options = %+v need=%v", opts, need)
	}
	if _, need := nativeVideoRemuxOptions(0, 5000, 5000, true, false); need {
		t.Fatal("mute on a silent video must not need remux")
	}
}
