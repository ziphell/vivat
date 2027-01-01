package editing

import (
	"fmt"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/subtitles"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/timeline"
	"github.com/vivat-ai/vivat/internal/understand"
	"github.com/vivat-ai/vivat/internal/voices"
)

func toolTimeout(args map[string]any, fallback time.Duration) time.Duration {
	if _, ok := args["timeout_seconds"]; ok {
		if sec := floatArg(args, "timeout_seconds", 0); sec > 0 {
			return time.Duration(sec * float64(time.Second))
		}
	}
	return fallback
}

func (s *loopState) toolRecording(args map[string]any) toolOutcome {
	action := strings.ToLower(strings.TrimSpace(strArg(args, "action")))
	if action == "" {
		action = "probe"
	}
	ref := strings.TrimSpace(strArg(args, "media"))
	if ref == "" {
		ref = strings.TrimSpace(strArg(args, "ref"))
	}
	if ref == "" {
		return errorOutcome("recording requires media (asset:<id> or a local media path)")
	}
	withHost := func() (*render.Host, error) { return render.Shared() }
	switch action {
	case "probe":
		p, err := recording.ProbeMedia(ref)
		if err != nil {
			return errorOutcome("%s", err.Error())
		}
		return toolOutcome{ok: true, result: map[string]any{"ok": true, "action": "probe", "media": ref, "probe": p}, summary: fmt.Sprintf("probe %s", ref)}
	case "analyze":
		host, herr := withHost()
		if herr != nil {
			return errorOutcome("%s", herr.Error())
		}
		defer host.Close()
		analysis, err := recording.Analyze(s.ctx, host, ref, recording.MotionOptions{
			FPS:        floatArg(args, "fps", 0),
			Start:      floatArg(args, "from", 0),
			End:        floatArg(args, "to", 0),
			MaxEdge:    intArg(args, "max_edge"),
			Threshold:  floatArg(args, "threshold", 0),
			MaxSamples: intArg(args, "max_samples"),
			Timeout:    toolTimeout(args, 0),
		})
		if err != nil {
			return errorOutcome("%s", err.Error())
		}
		return toolOutcome{ok: true, result: map[string]any{"ok": true, "action": "analyze", "media": ref, "analysis": analysis}, summary: fmt.Sprintf("analyze %s", ref)}
	case "beats":
		host, herr := withHost()
		if herr != nil {
			return errorOutcome("%s", herr.Error())
		}
		defer host.Close()
		sens := floatArg(args, "sensitivity", 0.5)
		if sens <= 0 {
			sens = 0.5
		}
		res, err := recording.Beats(s.ctx, host, ref, floatArg(args, "bucket", 0), sens)
		if err != nil {
			return errorOutcome("%s", err.Error())
		}
		return toolOutcome{ok: true, result: map[string]any{"ok": true, "action": "beats", "media": ref, "duration": res.Duration, "analysis": res.Analysis}, summary: fmt.Sprintf("beats %s", ref)}
	case "loudness":
		host, herr := withHost()
		if herr != nil {
			return errorOutcome("%s", herr.Error())
		}
		defer host.Close()
		res, err := recording.Loudness(s.ctx, host, ref, timeline.LoudnessOptions{
			From: floatArg(args, "from", 0),
			To:   floatArg(args, "to", 0),
		})
		if err != nil {
			return errorOutcome("%s", err.Error())
		}
		payload := map[string]any{"ok": true, "action": "loudness", "media": ref, "duration": res.Duration}
		if res.Loudness != nil {
			payload["integratedLufs"] = res.Loudness.IntegratedLufs
			payload["maxMomentaryLufs"] = res.Loudness.MaxMomentaryLufs
			payload["maxShortTermLufs"] = res.Loudness.MaxShortTermLufs
			payload["loudnessRangeLu"] = res.Loudness.LoudnessRangeLu
			payload["truePeakDbtp"] = res.Loudness.TruePeakDbtp
			payload["samplePeakDbfs"] = res.Loudness.SamplePeakDbfs
		}
		return toolOutcome{ok: true, result: payload, summary: fmt.Sprintf("loudness %s", ref)}
	case "audio", "extract_audio", "extract-audio":
		host, herr := withHost()
		if herr != nil && !strings.HasPrefix(strings.ToLower(ref), "asset:") {
			return errorOutcome("%s", herr.Error())
		}
		if host != nil {
			defer host.Close()
		}
		res, err := recording.AudioWithOptions(s.ctx, host, ref, recording.AudioOptions{
			From: floatArg(args, "from", 0),
			To:   floatArg(args, "to", 0),
			Save: boolArg(args, "save"),
		})
		if err != nil {
			return errorOutcome("%s", err.Error())
		}
		payload := map[string]any{
			"ok": true, "action": "extract_audio", "media": ref, "path": res.Path,
			"mime": res.Mime, "bytes": res.Bytes, "format": res.Format,
			"from": res.From, "to": res.To, "duration": res.Duration,
			"saved": res.Asset.ID != "",
		}
		if res.Asset.ID != "" {
			payload["asset"] = res.Asset
		}
		return toolOutcome{ok: true, result: payload, summary: fmt.Sprintf("extract_audio %s", ref)}
	default:
		return errorOutcome("unknown recording action %q (probe|analyze|beats|loudness|extract_audio)", action)
	}
}

func (s *loopState) toolUnderstand(args map[string]any) toolOutcome {
	refs := append([]string{}, stringListArg(args, "media")...)
	refs = append(refs, stringListArg(args, "refs")...)
	refs = append(refs, stringListArg(args, "images")...)
	if single := strings.TrimSpace(strArg(args, "ref")); single != "" {
		refs = append([]string{single}, refs...)
	}
	thread := strings.TrimSpace(strArg(args, "thread"))
	if len(refs) == 0 && thread == "" {
		return errorOutcome("understand requires media (asset:<id>, local path, timeline or array of images) unless thread is given")
	}
	opts := understand.Options{
		Prompt:       strArg(args, "prompt"),
		Instructions: strArg(args, "instructions"),
		Thread:       thread,
		Project:      strArg(args, "project"),
		Mode:         strArg(args, "mode"),
		Sampling:     strArg(args, "sampling"),
		FPS:          floatArg(args, "fps", 0),
		From:         floatArg(args, "from", 0),
		To:           floatArg(args, "to", 0),
		MaxEdge:      intArg(args, "max_edge"),
		Provider:     strArg(args, "provider"),
		Model:        strArg(args, "model"),
		ASRProvider:  strArg(args, "asr_provider"),
		ASRModel:     strArg(args, "asr_model"),
		Timeout:      toolTimeout(args, s.timeout),
	}
	if raw, ok := args["frames"]; ok && raw != nil {
		switch v := raw.(type) {
		case string:
			sv := strings.ToLower(strings.TrimSpace(v))
			switch sv {
			case "", "auto":
			case "off", "0":
				opts.Frames, opts.FramesSet = 0, true
			default:
				return errorOutcome("understand frames must be 0..%d or \"off\"", understand.MaxFrames)
			}
		case float64:
			n := int(v)
			if n < 0 || n > understand.MaxFrames {
				return errorOutcome("understand frames must be 0..%d or \"off\"", understand.MaxFrames)
			}
			opts.Frames, opts.FramesSet = n, true
		case int:
			if v < 0 || v > understand.MaxFrames {
				return errorOutcome("understand frames must be 0..%d or \"off\"", understand.MaxFrames)
			}
			opts.Frames, opts.FramesSet = v, true
		default:
			return errorOutcome("understand frames must be 0..%d or \"off\"", understand.MaxFrames)
		}
	}
	if _, ok := args["audio"]; ok {
		opts.NoAudio = !boolArg(args, "audio")
	}
	if len(refs) == 1 {
		opts.Ref = refs[0]
	} else if len(refs) > 1 {
		opts.Refs = refs
	}
	res, err := understand.Run(s.ctx, s.cfg, opts)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	payload := map[string]any{
		"ok": true, "text": res.Text, "facts": res.Facts, "route": res.Route, "mediaType": res.MediaType,
	}
	if res.Ref != "" {
		payload["ref"] = res.Ref
	}
	if len(res.Refs) > 0 {
		payload["refs"] = res.Refs
	}
	if res.Thread != "" {
		payload["thread"] = res.Thread
	}
	if res.ParentThread != "" {
		payload["parentThread"] = res.ParentThread
	}
	if res.Provider != "" {
		payload["provider"] = res.Provider
	}
	if res.Model != "" {
		payload["model"] = res.Model
	}
	if res.Cached {
		payload["cached"] = true
	}
	if len(res.Usage) > 0 {
		payload["usage"] = res.Usage
	}
	if len(res.Warnings) > 0 {
		payload["warnings"] = res.Warnings
	}
	if len(res.MotionCandidates) > 0 {
		payload["motionCandidates"] = res.MotionCandidates
	}
	if res.NeedsFollowUp {
		payload["needsFollowUp"] = true
	}
	if res.Preliminary {
		payload["preliminary"] = true
	}
	if len(res.FollowUps) > 0 {
		payload["followUps"] = res.FollowUps
	}
	if strings.TrimSpace(res.Transcript) != "" {
		payload["transcript"] = res.Transcript
	}
	summary := fmt.Sprintf("understand %s via %s", mediaLabel(res.Ref, res.Refs), res.Route)
	return toolOutcome{ok: true, result: payload, summary: summary}
}

func mediaLabel(ref string, refs []string) string {
	if ref != "" {
		return ref
	}
	if len(refs) == 1 {
		return refs[0]
	}
	return fmt.Sprintf("%d media refs", len(refs))
}

func (s *loopState) toolTranscribe(args map[string]any) toolOutcome {
	ref := strings.TrimSpace(strArg(args, "media"))
	if ref == "" {
		ref = strings.TrimSpace(strArg(args, "ref"))
	}
	if ref == "" {
		ref = strings.TrimSpace(strArg(args, "audio"))
	}
	if ref == "" {
		return errorOutcome("transcribe requires media (asset:<id> or a local audio/video path)")
	}
	provider := strArg(args, "provider")
	model := strArg(args, "model")
	providerID, modelID, err := surface.ResolveTarget(s.cfg, protocol.CapabilityTranscription, provider, model)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	refs, err := gen.ResolveMediaRefs([]string{ref}, "audio")
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	extra := map[string]any{}
	if raw, ok := args["extra"].(map[string]any); ok {
		for k, v := range raw {
			extra[k] = v
		}
	}
	if lang := strArg(args, "language"); lang != "" {
		if _, exists := extra["language"]; !exists {
			extra["language"] = lang
		}
	}
	if _, ok := args["no_itn"]; ok {
		extra["noItn"] = boolArg(args, "no_itn")
	}
	vl, err := gen.Run(s.ctx, s.cfg, gen.Request{
		Capability:       protocol.CapabilityTranscription,
		ProviderID:       providerID,
		Model:            modelID,
		Audios:           refs,
		TranscriptFormat: "both",
		NoAssets:         true,
		Extra:            extra,
		Timeout:          toolTimeout(args, s.timeout),
	})
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	payload := map[string]any{"ok": true, "provider": providerID, "model": modelID, "media": ref}
	text := ""
	if vl != nil {
		text = vl.Text
		if vl.Transcription != nil {
			payload["transcription"] = vl.Transcription
			cues := make([]subtitles.Cue, 0, len(vl.Transcription.Segments))
			plainCues := make([]map[string]any, 0, len(vl.Transcription.Segments))
			for i, seg := range vl.Transcription.Segments {
				cues = append(cues, subtitles.Cue{Index: i + 1, StartMs: seg.StartMs, EndMs: seg.EndMs, Text: seg.Text})
				plainCues = append(plainCues, map[string]any{
					"start": float64(seg.StartMs) / 1000, "end": float64(seg.EndMs) / 1000, "text": seg.Text,
				})
			}
			payload["cues"] = plainCues
			payload["srt"] = subtitles.FormatSRT(cues)
			if strings.TrimSpace(text) == "" {
				parts := make([]string, 0, len(vl.Transcription.Segments))
				for _, seg := range vl.Transcription.Segments {
					if s := strings.TrimSpace(seg.Text); s != "" {
						parts = append(parts, s)
					}
				}
				text = strings.Join(parts, "\n")
			}
		}
		if len(vl.Usage) > 0 {
			payload["usage"] = vl.Usage
		}
		if vl.Job != nil && vl.Job.ID != "" {
			payload["jobId"] = vl.Job.ID
		}
	}
	payload["text"] = text
	return toolOutcome{ok: true, result: payload, summary: fmt.Sprintf("transcribe %s (%s/%s)", ref, providerID, modelID)}
}

func (s *loopState) toolTTS(args map[string]any) toolOutcome {
	text := strings.TrimSpace(strArg(args, "text"))
	if text == "" {
		text = strings.TrimSpace(strArg(args, "prompt"))
	}
	if text == "" {
		return errorOutcome("tts requires text (or prompt)")
	}
	provider := strArg(args, "provider")
	model := strArg(args, "model")
	providerID, modelID, err := surface.ResolveTarget(s.cfg, protocol.CapabilityAudio, provider, model)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	extra := map[string]any{}
	if raw, ok := args["extra"].(map[string]any); ok {
		for k, v := range raw {
			extra[k] = v
		}
	}
	if voice := strArg(args, "voice"); voice != "" {
		extra["audioVoice"] = voice
	}
	if lang := strArg(args, "language"); lang != "" {
		if _, exists := extra["language"]; !exists {
			extra["language"] = lang
		}
	}
	if speed := floatArg(args, "speed", 0); speed > 0 {
		extra["audioSpeed"] = speed
	}
	if instr := strArg(args, "instructions"); instr != "" {
		if _, exists := extra["audioInstructions"]; !exists {
			extra["audioInstructions"] = instr
		}
	}
	var provOpts map[string]map[string]any
	if raw, ok := args["provider_options"].(map[string]any); ok {
		provOpts = map[string]map[string]any{}
		for k, v := range raw {
			if m, ok := v.(map[string]any); ok {
				provOpts[k] = m
			}
		}
	}
	req := gen.Request{
		Capability:      protocol.CapabilityAudio,
		ProviderID:      providerID,
		Model:           modelID,
		Prompt:          text,
		Instructions:    strArg(args, "instructions"),
		Duration:        intArg(args, "duration"),
		Extra:           extra,
		ProviderOptions: provOpts,
		Timeout:         toolTimeout(args, s.timeout),
	}
	vl, err := gen.Run(s.ctx, s.cfg, req)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	payload := map[string]any{"ok": true, "provider": providerID, "model": modelID, "prompt": text}
	if vl != nil {
		assetsList := vl.Assets
		payload["assets"] = assetsList
		ids := make([]string, 0, len(assetsList))
		for _, a := range assetsList {
			if a.ID != "" {
				ids = append(ids, a.ID)
			}
		}
		payload["assetIds"] = ids
		if len(vl.Usage) > 0 {
			payload["usage"] = vl.Usage
		}
		if vl.Job != nil && vl.Job.ID != "" {
			payload["jobId"] = vl.Job.ID
		}
	}
	ids, _ := payload["assetIds"].([]string)
	return toolOutcome{ok: true, result: payload, summary: fmt.Sprintf("tts (%s/%s): %d asset(s)", providerID, modelID, len(ids))}
}

func (s *loopState) toolVoices(args map[string]any) toolOutcome {
	families, err := voices.Filter(strArg(args, "family"), strArg(args, "search"))
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	return toolOutcome{ok: true, result: map[string]any{"ok": true, "families": families}, summary: fmt.Sprintf("%d voice families", len(families))}
}
