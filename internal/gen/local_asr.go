package gen

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/vivat-ai/vivat/internal/asr"
	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/indexbg"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/subtitles"
)

// The built-in local ASR provider: not a configured provider, resolved to the
// installed SenseVoice-Small model that runs in the render host.
const (
	localASRProvider = "local"
	localASRProtocol = "local-sensevoice"
	localASRModelID  = asr.DefaultModel
)

// IsLocalASRProvider reports whether providerID names the built-in local ASR.
func IsLocalASRProvider(providerID string) bool {
	return strings.EqualFold(strings.TrimSpace(providerID), localASRProvider)
}

// LocalASRAvailable reports whether the built-in local ASR model and runtime
// are installed under config.Home().
func LocalASRAvailable() bool {
	home := config.Home()
	return asr.ModelInstalled(home, asr.DefaultModel) && asr.RuntimeInstalled(home)
}

func localASRNotInstalledErr() error {
	return fmt.Errorf("local ASR model %q is not installed — run `vivat asr install` (or configure a cloud transcription provider and set models.defaults.transcription)", localASRModelID)
}

// audioRefLocalPath turns a resolved audio reference (inlined data URL, or
// local path) into a file path the local ASR can read. Data URLs are written
// to a temporary file; cleanup must be called.
func audioRefLocalPath(ref protocol.MediaReference) (path string, cleanup func(), err error) {
	noop := func() {}
	if raw := strings.TrimSpace(ref.DataURL); raw != "" {
		mime := strings.TrimSpace(ref.MIMEType)
		payload := raw
		if strings.HasPrefix(raw, "data:") {
			if i := strings.Index(raw, ","); i > 0 {
				meta := raw[5:i]
				if mime == "" {
					if j := strings.Index(meta, ";"); j >= 0 {
						mime = meta[:j]
					} else {
						mime = meta
					}
				}
				payload = raw[i+1:]
			}
		}
		data, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(payload))
		if derr != nil {
			return "", noop, fmt.Errorf("decode audio reference: %w", derr)
		}
		ext := assets.ExtForMime(mime)
		if ext == "" {
			ext = ".bin"
		}
		f, ferr := os.CreateTemp("", "vivat-asr-*"+ext)
		if ferr != nil {
			return "", noop, ferr
		}
		name := f.Name()
		if _, werr := f.Write(data); werr != nil {
			_ = f.Close()
			_ = os.Remove(name)
			return "", noop, werr
		}
		if cerr := f.Close(); cerr != nil {
			_ = os.Remove(name)
			return "", noop, cerr
		}
		return name, func() { _ = os.Remove(name) }, nil
	}
	if u := strings.TrimSpace(ref.URL); u != "" {
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
			return "", noop, fmt.Errorf("local ASR only supports local audio/video files or asset references (got a remote URL %q)", u)
		}
		return u, noop, nil
	}
	return "", noop, fmt.Errorf("transcription audio reference is empty")
}

// runLocalTranscription executes a transcription request on the built-in
// local SenseVoice model: through the warm render daemon when reachable,
// otherwise in-process through its own render host.
func runLocalTranscription(ctx context.Context, req Request, transcriptFormat string, jobStore *jobs.Store, assetStore *assets.Store, job *jobs.Job) (*Result, error) {
	fail := func(err error) (*Result, error) {
		if req.DryRun {
			return nil, err
		}
		finishJob(jobStore, job, jobs.StatusFailed, err.Error(), nil, nil)
		return &Result{Job: job, Status: protocol.StatusFailed}, err
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = localASRModelID
	}
	if !strings.EqualFold(model, localASRModelID) {
		return fail(fmt.Errorf("unknown local ASR model %q (available: %s)", model, localASRModelID))
	}
	if req.DryRun {
		return &Result{DryRun: true, Plan: &Plan{
			Provider: req.ProviderID, Protocol: localASRProtocol, Model: model, Capability: string(req.Capability),
			Method: "LOCAL", URL: "local://" + req.ProviderID,
			Notes: []string{"built-in SenseVoice-Small runs in the local render host (onnxruntime-web WASM + Silero VAD); audio never leaves the machine"},
		}}, nil
	}
	if !LocalASRAvailable() {
		return fail(localASRNotInstalledErr())
	}
	if len(req.Audios) == 0 {
		return fail(fmt.Errorf("transcription needs an audio reference (--audio-ref)"))
	}
	audioPath, cleanup, err := audioRefLocalPath(req.Audios[0])
	if err != nil {
		return fail(err)
	}
	defer cleanup()

	lang, _ := req.Extra["language"].(string)
	noITN := false
	if v, ok := req.Extra["noItn"].(bool); ok {
		noITN = v
	}
	opts := asr.Options{Language: lang, NoITN: noITN, Timeout: req.Timeout}

	job.Protocol = localASRProtocol
	_ = jobStore.Save(*job)

	// Prefer the warm render daemon through the registered hook (cli sets it
	// to renderhost.TryASRTranscribe). gen cannot import renderhost itself
	// (renderhost -> matting -> gen), so without a daemon we run in-process
	// through a throwaway render host.
	var res *asr.Result
	if asr.DaemonRunner != nil {
		if daemonRes, handled, derr := asr.DaemonRunner(ctx, audioPath, opts); handled {
			if derr != nil {
				return fail(derr)
			}
			res = daemonRes
		}
	}
	if res == nil {
		host, nerr := render.New()
		if nerr != nil {
			return fail(fmt.Errorf("local ASR needs the system Chromium render host: %w", nerr))
		}
		inproc, terr := asr.TranscribeLocal(ctx, host, audioPath, opts)
		host.Close()
		if terr != nil {
			return fail(terr)
		}
		res = inproc
	}
	if res == nil {
		return fail(fmt.Errorf("local ASR returned no result"))
	}

	segments := make([]protocol.TranscriptionSegment, 0, len(res.Segments))
	for _, s := range res.Segments {
		segments = append(segments, protocol.TranscriptionSegment{
			StartMs: int64(math.Round(s.Start * 1000)), EndMs: int64(math.Round(s.End * 1000)), Text: s.Text,
		})
	}
	if len(segments) == 0 && strings.TrimSpace(res.Text) != "" {
		segments = append(segments, protocol.TranscriptionSegment{StartMs: 0, EndMs: int64(math.Round(res.Duration * 1000)), Text: res.Text})
	}
	tr := &protocol.TranscriptionResult{Segments: segments, Language: res.Language}
	cues := make([]subtitles.Cue, 0, len(tr.Segments))
	for _, seg := range tr.Segments {
		cues = append(cues, subtitles.Cue{StartMs: seg.StartMs, EndMs: seg.EndMs, Text: seg.Text})
	}
	transcriptText := subtitles.PlainText(cues)

	src := assets.Source{Kind: "generate", Provider: req.ProviderID, Protocol: localASRProtocol, Model: res.Model, JobID: job.ID, Prompt: truncatePrompt(req.Prompt)}
	stored := make([]assets.Asset, 0, 2)
	if !req.NoAssets {
		if transcriptFormat != "srt" && transcriptText != "" {
			asset, aerr := assetStore.PutBytes([]byte(transcriptText), "text/plain; charset=utf-8", src)
			if aerr != nil {
				return fail(aerr)
			}
			stored = append(stored, asset)
		}
		if transcriptFormat != "text" {
			if srt := subtitles.FormatSRT(cues); srt != "" {
				asset, aerr := assetStore.PutBytes([]byte(srt), assets.MimeSRT, src)
				if aerr != nil {
					return fail(aerr)
				}
				stored = append(stored, asset)
			}
		}
	}

	out := &Result{Status: protocol.StatusSucceeded, Assets: stored, Transcription: tr, Text: transcriptText, Outputs: BuildOutputs(stored)}
	if data, merr := json.Marshal(map[string]any{
		"status":        out.Status,
		"text":          out.Text,
		"transcription": out.Transcription,
		"usage":         map[string]any{},
		"outputs":       out.Outputs,
	}); merr == nil {
		job.Result = data
	}
	finishJob(jobStore, job, jobs.StatusSucceeded, "", stored, nil)
	out.Job = job
	if !req.NoAssets && len(stored) > 0 {
		indexbg.TriggerIfEnabled(config.Home())
	}
	return out, nil
}

// noModelHint appends the local ASR installation hint to "no model selected"
// errors for the transcription capability.
func noModelHint(capability protocol.Capability) string {
	if capability == protocol.CapabilityTranscription {
		return " — or install the built-in local SenseVoice with `vivat asr install`"
	}
	return ""
}

// maxStoredPromptRunes caps the prompt text stored on job/asset records
// (PromptChars keeps the full length). Keyword search and embedding only need
// a bounded prefix.
const maxStoredPromptRunes = 4000

// truncatePrompt returns s unchanged when short, or cut to
// maxStoredPromptRunes runes with an ellipsis.
func truncatePrompt(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxStoredPromptRunes {
		return s
	}
	return string(r[:maxStoredPromptRunes]) + "…"
}
