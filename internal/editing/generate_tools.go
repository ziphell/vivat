package editing

import (
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/surface"
)

// toolGenerate runs one generation request inside the editing loop for image,
// video or audio capabilities and returns stored assets. The tool is
// synchronous (bounded by the per-call timeout); dry_run returns the plan.
func (s *loopState) toolGenerate(args map[string]any, forced string) toolOutcome {
	capStr := strings.ToLower(strings.TrimSpace(forced))
	if capStr == "" {
		capStr = strings.ToLower(strings.TrimSpace(strArg(args, "capability")))
	}
	var capability protocol.Capability
	switch capStr {
	case "image":
		capability = protocol.CapabilityImage
	case "video":
		capability = protocol.CapabilityVideo
	case "audio":
		capability = protocol.CapabilityAudio
	default:
		return errorOutcome("generate requires capability image|video|audio (got %q)", capStr)
	}
	payload, list, providerID, modelID, err := s.runGenerate(args, capability, strings.TrimSpace(strArg(args, "prompt")), nil, nil)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	summary := fmt.Sprintf("generate %s (%s/%s)", capStr, providerID, modelID)
	if boolArg(args, "dry_run") {
		summary += " [dry-run plan]"
	} else {
		summary += fmt.Sprintf(": %d asset(s)", len(list))
	}
	out := toolOutcome{ok: true, result: payload, summary: summary}
	if len(list) > 0 {
		out.exportAssets = list
	}
	return out
}

// runGenerate builds and runs a gen.Request from tool arguments. prompt is the
// resolved prompt text (callers may derive it from a shot requirement), and
// extraRefs/extraMeta are appended to the caller's image refs and job metadata.
func (s *loopState) runGenerate(args map[string]any, capability protocol.Capability, prompt string, extraRefs []string, extraMeta map[string]string) (map[string]any, []assets.Asset, string, string, error) {
	if prompt == "" {
		capName := strings.ToLower(string(capability))
		return nil, nil, "", "", fmt.Errorf("generate requires prompt for %s", capName)
	}
	provider := strArg(args, "provider")
	model := strArg(args, "model")
	providerID, modelID, err := surface.ResolveTarget(s.cfg, capability, provider, model)
	if err != nil {
		return nil, nil, "", "", err
	}
	imageRefs := append([]string{}, stringListArg(args, "image_refs")...)
	imageRefs = append(imageRefs, stringListArg(args, "images")...)
	imageRefs = append(imageRefs, stringListArg(args, "refs")...)
	imageRefs = append(imageRefs, extraRefs...)
	images, err := gen.ResolveMediaRefs(imageRefs, "image")
	if err != nil {
		return nil, nil, "", "", err
	}
	videos, err := gen.ResolveMediaRefs(stringListArg(args, "video_refs"), "video")
	if err != nil {
		return nil, nil, "", "", err
	}
	videos2, err := gen.ResolveMediaRefs(stringListArg(args, "videos"), "video")
	if err != nil {
		return nil, nil, "", "", err
	}
	videos = append(videos, videos2...)
	audioRefs := append([]string{}, stringListArg(args, "audio_refs")...)
	audioRefs = append(audioRefs, stringListArg(args, "audios")...)
	audios, err := gen.ResolveMediaRefs(audioRefs, "audio")
	if err != nil {
		return nil, nil, "", "", err
	}
	srtRefs := append([]string{}, stringListArg(args, "srt_refs")...)
	srtRefs = append(srtRefs, stringListArg(args, "subtitles")...)
	if srt := strings.TrimSpace(strArg(args, "srt")); srt != "" {
		srtRefs = append(srtRefs, srt)
	}
	subtitles, err := gen.ResolveMediaRefs(srtRefs, "subtitle")
	if err != nil {
		return nil, nil, "", "", err
	}

	extra := map[string]any{}
	if raw, ok := args["extra"].(map[string]any); ok {
		for k, v := range raw {
			extra[k] = v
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
	var imageParams map[string]any
	if raw, ok := args["image_parameters"].(map[string]any); ok {
		imageParams = raw
	}
	meta := map[string]string{}
	if raw, ok := args["meta"].(map[string]any); ok {
		for k, v := range raw {
			if v == nil {
				continue
			}
			if sv, ok := v.(string); ok {
				if sv = strings.TrimSpace(sv); sv != "" {
					meta[k] = sv
				}
				continue
			}
			meta[k] = fmt.Sprint(v)
		}
	}
	for k, v := range extraMeta {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			meta[k] = v
		}
	}

	req := gen.Request{
		Capability:      capability,
		ProviderID:      providerID,
		Model:           modelID,
		Prompt:          prompt,
		Instructions:    strArg(args, "instructions"),
		Images:          images,
		Videos:          videos,
		Audios:          audios,
		Subtitles:       subtitles,
		AspectRatio:     strArg(args, "aspect_ratio"),
		Resolution:      strArg(args, "resolution"),
		Quality:         strArg(args, "quality"),
		Duration:        intArg(args, "duration"),
		ImageCount:      intArg(args, "count"),
		Mode:            strArg(args, "mode"),
		ProviderOptions: provOpts,
		ImageParameters: imageParams,
		Extra:           extra,
		Meta:            meta,
		DryRun:          boolArg(args, "dry_run"),
		Timeout:         toolTimeout(args, s.timeout),
	}
	if raw, ok := args["generate_audio"]; ok && raw != nil {
		b := boolArg(args, "generate_audio")
		req.GenerateAudio = &b
	}
	if raw, ok := args["watermark"]; ok && raw != nil {
		req.Watermark = boolArg(args, "watermark")
	}
	vl, err := gen.Run(s.ctx, s.cfg, req)
	if err != nil {
		return nil, nil, providerID, modelID, err
	}
	payload := map[string]any{
		"ok": true, "capability": string(capability), "provider": providerID, "model": modelID, "prompt": prompt,
	}
	var list []assets.Asset
	if vl != nil {
		if vl.DryRun || vl.Plan != nil {
			payload["dryRun"] = true
			if vl.Plan != nil {
				payload["plan"] = vl.Plan
			}
		}
		list = vl.Assets
		if len(list) > 0 {
			payload["assets"] = list
			ids := make([]string, 0, len(list))
			for _, a := range list {
				if a.ID != "" {
					ids = append(ids, a.ID)
				}
			}
			payload["assetIds"] = ids
		}
		if len(vl.Outputs) > 0 {
			payload["outputs"] = vl.Outputs
		}
		if strings.TrimSpace(vl.Text) != "" {
			payload["text"] = vl.Text
		}
		if len(vl.Usage) > 0 {
			payload["usage"] = vl.Usage
		} else if vl.Job != nil && len(vl.Job.Usage) > 0 {
			payload["usage"] = vl.Job.Usage
		}
		if vl.Job != nil && vl.Job.ID != "" {
			payload["jobId"] = vl.Job.ID
		}
		if vl.Replayed {
			payload["replayed"] = true
		}
		if len(vl.Notes) > 0 {
			payload["notes"] = vl.Notes
		}
	}
	return payload, list, providerID, modelID, nil
}
