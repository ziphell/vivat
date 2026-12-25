package gen

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/asr"
	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// installFakeLocalASR writes sparse files with the expected sizes under home,
// enough for asr.ModelInstalled / RuntimeInstalled (size checks) to pass.
func installFakeLocalASR(t *testing.T, home string) {
	t.Helper()
	writeSparse := func(p string, size int64) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(size); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
	}
	spec, ok := asr.LookupModel(asr.DefaultModel)
	if !ok {
		t.Fatal("sensevoice model not registered")
	}
	for _, f := range spec.Files {
		writeSparse(filepath.Join(asr.ModelDir(home, spec.ID), f.Name), f.Bytes)
	}
	for _, rf := range asr.RuntimeFiles {
		writeSparse(filepath.Join(asr.RuntimeDir(home), rf.Name), rf.Bytes)
	}
}

func TestResolveTargetLocalASR(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := &config.Config{}

	// Not installed: default resolution fails with the install hint.
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityTranscription, "", ""); err == nil || !strings.Contains(err.Error(), "vivat asr install") {
		t.Fatalf("not installed default err = %v, want asr install hint", err)
	}
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityTranscription, "local", ""); err == nil || !strings.Contains(err.Error(), "vivat asr install") {
		t.Fatalf("not installed explicit err = %v, want asr install hint", err)
	}

	installFakeLocalASR(t, home)
	if !LocalASRAvailable() {
		t.Fatal("LocalASRAvailable() = false after installing fake files")
	}

	// Default (no configured transcription provider): the local model wins.
	prov, model, err := ResolveTarget(cfg, protocol.CapabilityTranscription, "", "")
	if err != nil || prov != "local" || model != "sensevoice-small" {
		t.Fatalf("default = %q/%q err=%v, want local/sensevoice-small", prov, model, err)
	}
	// Explicit forms.
	for _, tc := range []struct{ provider, model string }{
		{"local", ""}, {"local", "sensevoice-small"}, {"", "local://sensevoice-small"}, {"", "local/sensevoice-small"}, {"", "sensevoice-small"},
	} {
		prov, model, err := ResolveTarget(cfg, protocol.CapabilityTranscription, tc.provider, tc.model)
		if err != nil || prov != "local" || model != "sensevoice-small" {
			t.Fatalf("ResolveTarget(%q,%q) = %q/%q err=%v", tc.provider, tc.model, prov, model, err)
		}
	}
	// Unknown local model.
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityTranscription, "local", "whisper"); err == nil || !strings.Contains(err.Error(), "unknown local ASR model") {
		t.Fatalf("unknown local model err = %v", err)
	}
	// Local provider is only valid for transcription.
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityImage, "local", ""); err == nil {
		t.Fatal("local provider must not resolve for image capability")
	}

	// A configured cloud default wins over the local default.
	cloud := &config.Config{
		Providers: map[string]config.Provider{
			"asr": {Protocol: "openai-transcription", Models: []string{"whisper-1"}},
		},
		Models: config.Models{Defaults: map[string]string{"transcription": "asr/whisper-1"}},
	}
	if prov, model, err := ResolveTarget(cloud, protocol.CapabilityTranscription, "", ""); err != nil || prov != "asr" || model != "whisper-1" {
		t.Fatalf("cloud default = %q/%q err=%v, want asr/whisper-1", prov, model, err)
	}
	// models.defaults.transcription can also point back at the local provider.
	localDefault := &config.Config{Models: config.Models{Defaults: map[string]string{"transcription": "local://sensevoice-small"}}}
	if prov, model, err := ResolveTarget(localDefault, protocol.CapabilityTranscription, "", ""); err != nil || prov != "local" || model != "sensevoice-small" {
		t.Fatalf("local default = %q/%q err=%v", prov, model, err)
	}
}

func TestAudioRefLocalPathDataURL(t *testing.T) {
	payload := []byte("RIFF-fake-wav")
	ref := protocol.MediaReference{
		Kind:     "audio",
		MIMEType: "audio/wav",
		DataURL:  "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(payload),
	}
	path, cleanup, err := audioRefLocalPath(ref)
	if err != nil {
		t.Fatalf("audioRefLocalPath: %v", err)
	}
	if !strings.HasSuffix(path, ".wav") {
		t.Fatalf("temp path %q should keep the wav extension", path)
	}
	got, rerr := os.ReadFile(path)
	if rerr != nil || string(got) != string(payload) {
		t.Fatalf("temp file = %q err=%v", got, rerr)
	}
	cleanup()
	if _, serr := os.Stat(path); !os.IsNotExist(serr) {
		t.Fatalf("cleanup did not remove %q", path)
	}
	// Remote URLs are refused; local paths pass through.
	if _, _, err := audioRefLocalPath(protocol.MediaReference{URL: "https://example.com/a.mp3"}); err == nil {
		t.Fatal("remote URL must be refused")
	}
	if p, cl, err := audioRefLocalPath(protocol.MediaReference{URL: "/tmp/a.wav"}); err != nil || p != "/tmp/a.wav" {
		t.Fatalf("local path = %q err=%v", p, err)
	} else {
		cl()
	}
}

func TestRunLocalTranscriptionDryRun(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	res, err := Run(context.Background(), &config.Config{}, Request{
		Capability: protocol.CapabilityTranscription,
		ProviderID: "local",
		Model:      "sensevoice-small",
		DryRun:     true,
	})
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if !res.DryRun || res.Plan == nil || res.Plan.Provider != "local" || res.Plan.Protocol != localASRProtocol || res.Plan.Model != "sensevoice-small" {
		t.Fatalf("plan = %+v", res.Plan)
	}
	if res.Plan.Method != "LOCAL" {
		t.Fatalf("plan method = %q, want LOCAL", res.Plan.Method)
	}
}

func TestRunLocalTranscriptionUsesDaemonHook(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	installFakeLocalASR(t, home)
	called := 0
	prev := asr.DaemonRunner
	asr.DaemonRunner = func(ctx context.Context, ref string, opts asr.Options) (*asr.Result, bool, error) {
		called++
		if fi, err := os.Stat(ref); err != nil || fi.Size() == 0 {
			t.Errorf("daemon runner got missing/empty audio file %q (%v)", ref, err)
		}
		if opts.Language != "zh" || !opts.NoITN {
			t.Errorf("daemon runner opts = %+v, want Language=zh NoITN=true", opts)
		}
		return &asr.Result{
			Engine: "local", Model: "sensevoice-small", Text: "你好世界。", Language: "zh", Duration: 1.5,
			Segments: []asr.Segment{{Start: 0.1, End: 1.4, Text: "你好世界。"}},
		}, true, nil
	}
	defer func() { asr.DaemonRunner = prev }()

	ref := protocol.MediaReference{Kind: "audio", MIMEType: "audio/wav", DataURL: EncodeDataURL("audio/wav", []byte("fake-wav-bytes"))}
	res, err := Run(context.Background(), &config.Config{}, Request{
		Capability: protocol.CapabilityTranscription,
		ProviderID: "local",
		Model:      "sensevoice-small",
		Prompt:     "测试提示词 prompt-for-job",
		Audios:     []protocol.MediaReference{ref},
		Extra:      map[string]any{"language": "zh", "noItn": true},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Job == nil || res.Job.Prompt != "测试提示词 prompt-for-job" {
		t.Fatalf("job prompt not stored: %+v", res.Job)
	}
	if called != 1 {
		t.Fatalf("DaemonRunner called %d times, want 1", called)
	}
	if res.Text != "你好世界。" || res.Transcription == nil || len(res.Transcription.Segments) != 1 {
		t.Fatalf("result = %+v", res)
	}
	seg := res.Transcription.Segments[0]
	if seg.StartMs != 100 || seg.EndMs != 1400 || seg.Text != "你好世界。" {
		t.Fatalf("segment = %+v", seg)
	}
	if len(res.Assets) != 2 {
		t.Fatalf("assets = %d, want text + srt", len(res.Assets))
	}
	if res.Assets[0].Mime != "text/plain; charset=utf-8" || res.Assets[1].Mime != assets.MimeSRT {
		t.Fatalf("asset mimes = %s, %s", res.Assets[0].Mime, res.Assets[1].Mime)
	}
	if res.Assets[0].Source.Prompt != "测试提示词 prompt-for-job" {
		t.Fatalf("asset source prompt = %q", res.Assets[0].Source.Prompt)
	}
	if res.Job == nil || res.Job.Status != jobs.StatusSucceeded || res.Job.Protocol != localASRProtocol {
		t.Fatalf("job = %+v", res.Job)
	}
}

func TestTruncatePrompt(t *testing.T) {
	if got := truncatePrompt(""); got != "" {
		t.Fatalf("empty prompt = %q", got)
	}
	short := "一只红色的方块"
	if got := truncatePrompt(short); got != short {
		t.Fatalf("short prompt changed: %q", got)
	}
	long := strings.Repeat("字", maxStoredPromptRunes+50)
	got := truncatePrompt(long)
	r := []rune(got)
	if len(r) != maxStoredPromptRunes+1 || r[len(r)-1] != '…' {
		t.Fatalf("long prompt truncated to %d runes (last %q)", len(r), string(r[len(r)-1]))
	}
}
