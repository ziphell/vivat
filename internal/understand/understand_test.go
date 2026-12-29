package understand

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/llmthread"
	"github.com/vivat-ai/vivat/internal/modelcaps"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func writePNG(t *testing.T, path string, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	return data
}

// bodyMessages decodes the provider request body's messages array.
func bodyMessages(t *testing.T, body string) []any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("request body is not JSON: %v (%s)", err, body)
	}
	msgs, _ := payload["messages"].([]any)
	return msgs
}

func TestUnderstandImageRoutesThreadAndCache(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(data))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"a solid red image (analysis)"}}],"usage":{"total_tokens":12}}`))
	}))
	defer srv.Close()
	cfg := &config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat", "deepseek-chat-alt"}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "red.png")
	data := writePNG(t, pngPath, 32, 20, color.RGBA{R: 220, G: 20, B: 20, A: 255})
	store := assets.NewStore(config.Home())
	asset, err := store.PutBytes(data, "image/png", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}

	res, err := Run(context.Background(), cfg, Options{Ref: "asset:" + asset.ID, NoAudio: true})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Route != ModeFrames || res.MediaType != "image" || res.Text != "a solid red image (analysis)" {
		t.Fatalf("result = %+v", res)
	}
	if res.Thread == "" || res.ParentThread != "" || !strings.Contains(res.Facts, "via frames") || res.Job == nil || res.Job.Status != "succeeded" {
		t.Fatalf("thread/facts/job = %+v", res)
	}
	if len(res.Frames) != 1 || res.Frames[0].Asset.ID != asset.ID {
		t.Fatalf("frames = %+v", res.Frames)
	}
	mu.Lock()
	if len(bodies) != 1 {
		t.Fatalf("requests = %d", len(bodies))
	}
	firstBody := bodies[0]
	mu.Unlock()
	if !strings.Contains(firstBody, "recreate this video") || !strings.Contains(firstBody, "The attached image is the source media.") {
		t.Fatalf("first request body missing prepared context/default task: %s", firstBody)
	}

	res2, err := Run(context.Background(), cfg, Options{Ref: "asset:" + asset.ID, NoAudio: true})
	if err != nil || !res2.Cached {
		t.Fatalf("second fresh call cached = %v (%v)", res2, err)
	}

	// new media reads into the thread as its next turn, with the earlier turns in front
	appended, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Ref: "asset:" + asset.ID, Prompt: "hi"})
	if err != nil {
		t.Fatalf("thread with media: %v", err)
	}
	if appended.ParentThread != res.Thread || appended.Thread == "" || appended.Thread == res.Thread || appended.Route != ModeFrames {
		t.Fatalf("append = %+v", appended)
	}
	mu.Lock()
	appendBody := bodies[len(bodies)-1]
	mu.Unlock()
	firstMessages := bodyMessages(t, firstBody)
	appendMessages := bodyMessages(t, appendBody)
	if len(appendMessages) != len(firstMessages)+2 {
		t.Fatalf("append messages = %d (want %d): %s", len(appendMessages), len(firstMessages)+2, appendBody)
	}
	if !reflect.DeepEqual(appendMessages[:len(firstMessages)], firstMessages) {
		t.Fatalf("append replayed prefix differs from the first request:\nfirst=%#v\nappend=%#v", firstMessages, appendMessages[:len(firstMessages)])
	}
	if !strings.Contains(appendBody, "The attached image is the source media.") || !strings.Contains(appendBody, "hi") {
		t.Fatalf("append request body missing new media/question: %s", appendBody)
	}
	if strings.Contains(appendBody, "Earlier in this thread") {
		t.Fatalf("append should replay turns as messages, not flattened text: %s", appendBody)
	}
	follow, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Prompt: "What color is it?"})
	if err != nil {
		t.Fatalf("thread follow-up: %v", err)
	}
	if follow.ParentThread != res.Thread || follow.Thread == "" || follow.Thread == res.Thread || follow.Route != ModeFrames {
		t.Fatalf("follow = %+v", follow)
	}
	mu.Lock()
	lastBody := bodies[len(bodies)-1]
	mu.Unlock()
	followMessages := bodyMessages(t, lastBody)
	if len(followMessages) != len(firstMessages)+2 || !reflect.DeepEqual(followMessages[:len(firstMessages)], firstMessages) {
		t.Fatalf("follow prefix differs from the first request:\nfirst=%#v\nfollow=%#v", firstMessages, followMessages)
	}
	if !strings.Contains(lastBody, "What color is it?") || strings.Contains(lastBody, "Earlier in this thread") {
		t.Fatalf("thread request body missing question/replayed as text: %s", lastBody)
	}
	// A chained append on a thread that already has a follow-up turn keeps that turn's request as prefix.
	chained, err := Run(context.Background(), cfg, Options{Thread: follow.Thread, Ref: "asset:" + asset.ID, Prompt: "and now?"})
	if err != nil || chained.ParentThread != follow.Thread {
		t.Fatalf("chained append = %+v (%v)", chained, err)
	}
	mu.Lock()
	chainedBody := bodies[len(bodies)-1]
	mu.Unlock()
	chainedMessages := bodyMessages(t, chainedBody)
	if len(chainedMessages) != len(followMessages)+2 || !reflect.DeepEqual(chainedMessages[:len(followMessages)], followMessages) {
		t.Fatalf("chained append prefix differs from the follow request:\nfollow=%#v\nchained=%#v", followMessages, chainedMessages)
	}
	branch, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Prompt: "branch question"})
	if err != nil || branch.Thread == follow.Thread || branch.ParentThread != res.Thread {
		t.Fatalf("branch = %+v (%v)", branch, err)
	}
	if _, err := Run(context.Background(), cfg, Options{Thread: "uth-nope", Prompt: "x"}); err == nil || !strings.Contains(err.Error(), "no longer available") {
		t.Fatalf("missing thread err = %v", err)
	}
	if _, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Prompt: "x", Instructions: "different system"}); err == nil || !strings.Contains(err.Error(), "instructions are fixed for a thread") {
		t.Fatalf("instruction change err = %v", err)
	}
	// Media options without media re-read the thread's recorded source, keeping the prefix.
	sourceOnly, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Prompt: "x", Mode: ModeFrames})
	if err != nil || sourceOnly.ParentThread != res.Thread || sourceOnly.Route != ModeFrames {
		t.Fatalf("source re-read = %+v (%v)", sourceOnly, err)
	}
	mu.Lock()
	sourceBody := bodies[len(bodies)-1]
	mu.Unlock()
	sourceMessages := bodyMessages(t, sourceBody)
	if len(sourceMessages) != len(firstMessages)+2 || !reflect.DeepEqual(sourceMessages[:len(firstMessages)], firstMessages) {
		t.Fatalf("source re-read prefix differs from the first request:\nfirst=%#v\nsource=%#v", firstMessages, sourceMessages)
	}
	windowedSource, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Prompt: "x", Frames: 2, FramesSet: true})
	if err != nil || windowedSource.ParentThread != res.Thread || windowedSource.Route != ModeFrames {
		t.Fatalf("windowed source re-read = %+v (%v)", windowedSource, err)
	}
	// A window read into the thread is accepted with media alongside the options too.
	windowed, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Ref: "asset:" + asset.ID, Prompt: "x", Mode: ModeFrames, Frames: 2, FramesSet: true})
	if err != nil || windowed.ParentThread != res.Thread || windowed.Route != ModeFrames {
		t.Fatalf("windowed append = %+v (%v)", windowed, err)
	}
	// A thread that never recorded a source still needs media for media options.
	legacy := &llmthread.Manifest{
		ID: "uth-legacy01", Prefix: "uth", Engine: "vivat-gen",
		Provider: "ds", Model: "deepseek-chat",
		History: []llmthread.Turn{{Question: "q", Answer: "a"}},
	}
	if err := llmthread.Save(legacy); err != nil {
		t.Fatalf("save legacy: %v", err)
	}
	if _, err := Run(context.Background(), cfg, Options{Thread: legacy.ID, Prompt: "x", Mode: ModeFrames}); err == nil || !strings.Contains(err.Error(), "no recorded source") {
		t.Fatalf("no-source media options err = %v", err)
	}
	if _, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Prompt: "x", Provider: "ds", Model: "deepseek-chat-alt"}); err == nil || !strings.Contains(err.Error(), "model is fixed for a thread") {
		t.Fatalf("model change err = %v", err)
	}
	if _, err := Run(context.Background(), cfg, Options{Ref: "asset:" + asset.ID, Mode: ModeAudio}); err == nil || !strings.Contains(err.Error(), "images only support frames") {
		t.Fatalf("audio mode on image err = %v", err)
	}
	if _, err := Run(context.Background(), cfg, Options{Ref: "asset:" + asset.ID, Frames: 0, FramesSet: true, Mode: ModeFrames}); err == nil {
		t.Fatalf("frames off on image should fail")
	}
}

// A thread replays its earlier turns from the frozen turn files, so wiping the prepared evidence
// cache neither breaks the follow-up nor changes the prefix the provider sees.
func TestUnderstandThreadReplaysWithoutPreparedCache(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(data))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "pic.png")
	store := assets.NewStore(config.Home())
	asset, err := store.PutBytes(writePNG(t, pngPath, 16, 16, color.RGBA{G: 200, A: 255}), "image/png", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	first, err := Run(context.Background(), cfg, Options{Ref: "asset:" + asset.ID, Prompt: "q1"})
	if err != nil || first.Thread == "" {
		t.Fatalf("first run = %+v (%v)", first, err)
	}
	if err := os.RemoveAll(filepath.Join(config.Home(), "threads", "prepared")); err != nil {
		t.Fatalf("wipe prepared: %v", err)
	}
	second, err := Run(context.Background(), cfg, Options{Thread: first.Thread, Ref: "asset:" + asset.ID, Prompt: "q2"})
	if err != nil || second.ParentThread != first.Thread {
		t.Fatalf("append after wipe = %+v (%v)", second, err)
	}
	mu.Lock()
	firstBody := bodies[0]
	secondBody := bodies[len(bodies)-1]
	mu.Unlock()
	firstMessages := bodyMessages(t, firstBody)
	secondMessages := bodyMessages(t, secondBody)
	if len(secondMessages) != len(firstMessages)+2 || !reflect.DeepEqual(secondMessages[:len(firstMessages)], firstMessages) {
		t.Fatalf("replay prefix differs after cache wipe:\nfirst=%#v\nsecond=%#v", firstMessages, secondMessages)
	}
}

func TestCollapseDuplicateFrames(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) recording.Frame {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return recording.Frame{Path: path}
	}
	frames := []recording.Frame{
		write("0.jpg", []byte("a")),
		write("1.jpg", []byte("a")),
		write("2.jpg", []byte("a")),
		write("3.jpg", []byte("b")),
		write("4.jpg", []byte("b")),
		write("5.jpg", []byte("c")),
		write("6.jpg", []byte("a")),
	}
	kept, collapsed := collapseDuplicateFrames(frames, assets.NewStore(t.TempDir()))
	if collapsed != 3 {
		t.Fatalf("collapsed = %d, want 3", collapsed)
	}
	// First and last frames stay; interior duplicates fold into the first of each run.
	want := []string{"0.jpg", "3.jpg", "5.jpg", "6.jpg"}
	if len(kept) != len(want) {
		t.Fatalf("kept %d frames, want %d", len(kept), len(want))
	}
	for i, name := range want {
		if filepath.Base(kept[i].Path) != name {
			t.Fatalf("kept[%d] = %s, want %s", i, filepath.Base(kept[i].Path), name)
		}
	}
}

func containsHanRunes(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func TestPromptsEnglishOnlyAndEvidenceInUserContext(t *testing.T) {
	p := &prepared{
		MediaType: "video", DurationMs: 10_000, WindowFromMs: 1_000, WindowToMs: 4_000,
		Route: ModeFrames, HasPicture: true,
		Frames:       []preparedFrame{{AtMs: 1_000, File: "f1.jpg"}, {AtMs: 4_000, File: "f2.jpg"}},
		SamplingNote: "1 duplicate frame collapsed (identical picture to the previous frame; sampling denser than the source frame rate)",
	}
	instr := buildInstruction(p)
	for _, text := range []string{DefaultInstructions, DefaultReplicationTask, PreliminaryPrefix, instr} {
		if containsHanRunes(text) {
			t.Fatalf("prompt text should be English-only: %q", text)
		}
	}
	if !strings.Contains(instr, "#1 = 1.00s") || !strings.Contains(instr, "#2 = 4.00s") ||
		!strings.Contains(instr, "The window includes both endpoints.") ||
		!strings.Contains(instr, "Frame times are on the recording's clock.") ||
		!strings.Contains(instr, "Sampling note:") {
		t.Fatalf("instruction = %s", instr)
	}
}

func TestFrameCountForCeilings(t *testing.T) {
	if got := defaultFramesFor(30_000); got != 10 {
		t.Fatalf("30s default = %d, want 10", got)
	}
	if got := defaultFramesFor(3_000); got != DefaultFrames {
		t.Fatalf("short default = %d, want %d", got, DefaultFrames)
	}
	if got := defaultFramesFor(300_000); got != AutoMaxFrames {
		t.Fatalf("long default = %d, want %d", got, AutoMaxFrames)
	}
	cases := []struct {
		name      string
		windowMs  int64
		fps       float64
		frames    int
		framesSet bool
		want      int
	}{
		{name: "overview ceiling", windowMs: 300_000, want: AutoMaxFrames},
		{name: "explicit fps grows density", windowMs: 2_000, fps: 4, want: 9},
		{name: "explicit fps capped", windowMs: 10_000, fps: 5, want: MaxFrames},
		{name: "explicit frames change count", windowMs: 30_000, frames: 18, framesSet: true, want: 18},
		{name: "explicit frames win over fps", windowMs: 30_000, fps: 5, frames: 6, framesSet: true, want: 6},
		{name: "explicit frames capped", windowMs: 30_000, frames: 99, framesSet: true, want: MaxFrames},
	}
	for _, tc := range cases {
		if got := frameCountFor(tc.windowMs, tc.fps, tc.frames, tc.framesSet); got != tc.want {
			t.Errorf("%s: frameCountFor = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestProbeRoutesAndCapabilities(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dur := 30.0
	videoProbe := &recording.Probe{
		MediaType:  "video",
		SourceInfo: timeline.SourceInfo{Width: 1920, Height: 1080, FPS: 30, HasAudio: true, Duration: &dur},
	}
	base := &config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds": {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"deepseek-chat"}},
		},
	}
	menu := ProbeRoutes(base, videoProbe)
	avail := map[string]bool{}
	missing := map[string]string{}
	for _, r := range menu {
		avail[r.Mode] = r.Available
		missing[r.Mode] = strings.Join(r.Missing, "; ")
	}
	if !avail[ModeFrames] {
		t.Fatalf("frames should be available by default: %v", missing)
	}
	if avail[ModeFramesAudio] || avail[ModeAudio] {
		t.Fatalf("audio routes must require declared audio input capability: %+v", menu)
	}
	if !strings.Contains(missing[ModeAudio], "does not accept audio input") {
		t.Fatalf("audio missing = %q", missing[ModeAudio])
	}
	if avail[ModeTranscript] || avail[ModeTranscriptFrames] {
		t.Fatalf("transcript routes need an ASR model: %+v", menu)
	}
	if !strings.Contains(missing[ModeTranscript], "no transcription model configured") {
		t.Fatalf("transcript missing = %q", missing[ModeTranscript])
	}

	withASR := *base
	withASR.Models.Defaults = map[string]string{"text": "ds/deepseek-chat", "transcription": "asr/asr-model"}
	withASR.Providers = map[string]config.Provider{
		"ds":  base.Providers["ds"],
		"asr": {Protocol: "some-asr", APIKey: "k", Models: []string{"asr-model"}},
	}
	menu = ProbeRoutes(&withASR, videoProbe)
	avail = map[string]bool{}
	for _, r := range menu {
		avail[r.Mode] = r.Available
	}
	if !avail[ModeTranscript] || !avail[ModeTranscriptFrames] {
		t.Fatalf("transcript routes should be available with ASR: %+v", menu)
	}

	declared := withASR
	declared.Models.Capabilities = map[string]config.ModelCapabilities{
		"ds/deepseek-chat": {Inputs: []string{"text", "image", "audio"}, AudioMaxBytes: 20 << 20, AudioMaxMs: 60_000},
	}
	caps := modelcaps.Resolve(&declared, "ds", "deepseek-chat", "deepseek-chat")
	if !caps.Audio || !caps.Image || caps.Source != "config:ds/deepseek-chat" {
		t.Fatalf("caps = %+v", caps)
	}
	menu = ProbeRoutes(&declared, videoProbe)
	avail = map[string]bool{}
	for _, r := range menu {
		avail[r.Mode] = r.Available
	}
	if !avail[ModeFramesAudio] || !avail[ModeAudio] {
		t.Fatalf("audio routes should be available when declared: %+v", menu)
	}
	route, err := chooseRoute(ModeAuto, mediaFacts{HasPicture: true, HasAudio: true, DurationMs: 30_000, WindowMs: 30_000}, caps, true)
	if err != nil || route != ModeFramesAudio {
		t.Fatalf("auto route = %q (%v), want frames-audio first", route, err)
	}
	small := declared
	small.Models.Capabilities = map[string]config.ModelCapabilities{
		"ds/deepseek-chat": {Inputs: []string{"text", "image", "audio"}, AudioMaxBytes: 1000, AudioMaxMs: 60_000},
	}
	smallCaps := modelcaps.Resolve(&small, "ds", "deepseek-chat", "deepseek-chat")
	route, err = chooseRoute(ModeAuto, mediaFacts{HasPicture: true, HasAudio: true, DurationMs: 30_000, WindowMs: 30_000}, smallCaps, true)
	if err != nil || route != ModeTranscriptFrames {
		t.Fatalf("budget auto route = %q (%v), want transcript-frames", route, err)
	}
	if _, err := chooseRoute(ModeFramesAudio, mediaFacts{HasPicture: true, HasAudio: true, DurationMs: 30_000, WindowMs: 30_000}, smallCaps, true); err == nil || !strings.Contains(err.Error(), "payload budget") {
		t.Fatalf("explicit audio over budget err = %v", err)
	}
	if _, err := chooseRoute(ModeFrames, mediaFacts{HasPicture: false, HasAudio: true, DurationMs: 30_000, WindowMs: 30_000}, caps, true); err == nil || !strings.Contains(err.Error(), "file has no picture") {
		t.Fatalf("frames without picture err = %v", err)
	}
	raw, _ := json.Marshal(menu)
	if !strings.Contains(string(raw), `"mode":"frames-audio"`) || !strings.Contains(string(raw), `"available":true`) {
		t.Fatalf("route menu json = %s", raw)
	}
}

func TestUnderstandVideoFramesRoute(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	t.Setenv("VIVAT_HOME", t.TempDir())
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(data))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"video shot list"}}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "frame.png")
	writePNG(t, pngPath, 64, 64, color.RGBA{R: 10, G: 40, B: 220, A: 255})
	doc := &timeline.Document{
		Width: 64, Height: 64, FPS: 10, Revision: 1,
		Tracks: []timeline.Track{{ID: "v", Kind: "video", Clips: []timeline.Clip{{ID: "c1", Src: pngPath, At: 0, For: 1}}}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	exp, err := timeline.Export(ctx, host, timeline.ExportOptions{Doc: doc, DocumentPath: filepath.Join(dir, "index.tlml.html"), Container: "mp4", Quality: "low", Timeout: 90 * time.Second})
	if err != nil {
		t.Fatalf("prepare video: %v", err)
	}
	mp4 := filepath.Join(dir, "src.mp4")
	if err := os.WriteFile(mp4, exp.Data, 0o644); err != nil {
		t.Fatal(err)
	}
	// video without sound, no ASR: auto must pick frames, sampling timeline (<60s), include ends
	res, err := Run(ctx, cfg, Options{Ref: mp4, Mode: ModeAuto, Sampling: "timeline"})
	if err != nil {
		t.Fatalf("video understand: %v", err)
	}
	if res.MediaType != "video" || res.Route != ModeFrames || res.Text != "video shot list" {
		t.Fatalf("result = %+v", res)
	}
	if len(res.Frames) < 3 || !strings.Contains(res.Facts, "looked at") || !strings.Contains(res.Facts, "via frames") {
		t.Fatalf("frames/facts = %d %q", len(res.Frames), res.Facts)
	}
	if res.Thread == "" {
		t.Fatalf("missing thread handle")
	}
	// Evidence lives in the prepared cache, never in the asset library.
	if list, lerr := assets.NewStore(config.Home()).List(); lerr != nil || len(list) != 0 {
		t.Fatalf("understand must not write evidence into the asset library: %d assets %+v (%v)", len(list), list, lerr)
	}
	preparedRoot := filepath.Join(config.Home(), "threads", "prepared")
	for _, f := range res.Frames {
		if f.Asset.ID != "" {
			t.Fatalf("cache frame should not carry an asset id: %+v", f)
		}
		if !strings.HasPrefix(f.Path, preparedRoot) {
			t.Fatalf("frame path %q is not under the prepared cache %q", f.Path, preparedRoot)
		}
		if _, serr := os.Stat(f.Path); serr != nil {
			t.Fatalf("cache frame missing on disk: %v", serr)
		}
	}
	mu.Lock()
	body := bodies[0]
	mu.Unlock()
	if !strings.Contains(body, "Frames, attached in this order") || !strings.Contains(body, "The recording is") || !strings.Contains(body, `"Frame 1 at `) {
		t.Fatalf("video request body missing prepared frame context: %s", body)
	}
	if !strings.Contains(body, "Media context:") {
		t.Fatalf("video request body missing media context: %s", body)
	}
	if containsHanRunes(body) {
		t.Fatalf("video request body should be English-only: %s", body)
	}
	// second fresh call reuses the prepared frames/instruction cache
	res2, err := Run(ctx, cfg, Options{Ref: mp4, Mode: ModeAuto, Sampling: "timeline"})
	if err != nil || !res2.Cached || len(res2.Frames) != len(res.Frames) {
		t.Fatalf("cached video call = %+v (%v)", res2, err)
	}
}

func TestUnderstandMultipleImages(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var mu sync.Mutex
	var lastBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		mu.Lock()
		lastBody = string(data)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"two images compared"}}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	store := assets.NewStore(config.Home())
	imgA := filepath.Join(dir, "first.png")
	imgB := filepath.Join(dir, "second.png")
	a, err := store.PutBytes(writePNG(t, imgA, 16, 16, color.RGBA{R: 200, A: 255}), "image/png", assets.Source{Kind: "test", Name: "first.png"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.PutBytes(writePNG(t, imgB, 16, 16, color.RGBA{B: 200, A: 255}), "image/png", assets.Source{Kind: "test", Name: "second.png"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), cfg, Options{Refs: []string{"asset:" + a.ID, "asset:" + b.ID}, NoAudio: true})
	if err != nil {
		t.Fatalf("multi image run: %v", err)
	}
	if res.Route != ModeFrames || len(res.Frames) != 2 || len(res.Refs) != 2 || !strings.Contains(res.Facts, "looked at 2 images") {
		t.Fatalf("multi result = %+v", res)
	}
	mu.Lock()
	body := lastBody
	mu.Unlock()
	if !strings.Contains(body, "The 2 attached images are the source media, in this order") {
		t.Fatalf("multi image instruction missing: %s", body)
	}
	// new images read into the thread as its next turn
	appended, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Prompt: "q", Refs: []string{"asset:" + a.ID}})
	if err != nil || appended.ParentThread != res.Thread || appended.Thread == "" || appended.Route != ModeFrames {
		t.Fatalf("thread with refs = %+v (%v)", appended, err)
	}
	// maxImages cap enforced
	cfg.Models.Capabilities = map[string]config.ModelCapabilities{"ds/deepseek-chat": {Inputs: []string{"text", "image"}, MaxImages: 1}}
	if _, err := Run(context.Background(), cfg, Options{Refs: []string{"asset:" + a.ID, "asset:" + b.ID}, NoAudio: true}); err == nil || !strings.Contains(err.Error(), "too many images") {
		t.Fatalf("maxImages err = %v", err)
	}
	// mixed media rejected
	cfg.Models.Capabilities = nil
	if _, err := Run(context.Background(), cfg, Options{Refs: []string{"asset:" + a.ID, imgA}, NoAudio: true}); err != nil {
		t.Fatalf("two images by refs/path failed: %v", err)
	}
	txt := filepath.Join(dir, "note.txt")
	_ = os.WriteFile(txt, []byte("hello"), 0o644)
	if _, err := Run(context.Background(), cfg, Options{Refs: []string{imgA, txt}, NoAudio: true}); err == nil || !strings.Contains(err.Error(), "multiple inputs only support images") {
		t.Fatalf("mixed inputs err = %v", err)
	}
}
