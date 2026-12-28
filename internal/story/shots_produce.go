package story

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// ShotGenerationSpec is the ready-to-submit generation derived from one shot:
// the prompt text, reference images, target provider/model, duration and the
// job metadata that makes a finished generation job a take of that shot.
type ShotGenerationSpec struct {
	Block       string            `json:"block"`
	Prompt      string            `json:"prompt"`
	Refs        []string          `json:"refs,omitempty"` // image refs: entry refs + style refs
	Provider    string            `json:"provider,omitempty"`
	Model       string            `json:"model,omitempty"`
	DurationSec float64           `json:"durationSec,omitempty"`
	Fingerprint string            `json:"fingerprint"`
	Meta        map[string]string `json:"meta"`
	Requirement ShotRequirement   `json:"requirement"`
}

// GenPrompt renders the requirement as a generation prompt. The text is
// deterministic (same requirement → same prompt): the block text, the entry
// prompt override, intent, camera spec, scene context with cast and style.
func (r ShotRequirement) GenPrompt() string {
	var lines []string
	head := strings.TrimSpace(r.Text)
	if head == "" {
		head = r.Block
	}
	lines = append(lines, head)
	if p := strings.TrimSpace(r.Prompt); p != "" {
		lines = append(lines, p)
	}
	if v := strings.TrimSpace(r.Intent); v != "" {
		lines = append(lines, "Intent: "+v)
	}
	var cam []string
	if v := strings.TrimSpace(r.Framing); v != "" {
		cam = append(cam, "framing "+v)
	}
	if v := strings.TrimSpace(r.Movement); v != "" {
		cam = append(cam, "movement "+v)
	}
	if r.DurationSec > 0 {
		cam = append(cam, "about "+strconv.FormatFloat(r.DurationSec, 'f', -1, 64)+"s")
	}
	if len(cam) > 0 {
		lines = append(lines, "Camera: "+strings.Join(cam, ", "))
	}
	var scene []string
	for _, v := range []string{strings.TrimSpace(r.IntExt), strings.TrimSpace(r.Location), strings.TrimSpace(r.TimeOfDay)} {
		if v != "" {
			scene = append(scene, v)
		}
	}
	if len(scene) > 0 {
		line := "Scene: " + strings.Join(scene, " · ")
		if v := strings.TrimSpace(r.POV); v != "" {
			line += " · POV " + v
		}
		if len(r.Cast) > 0 {
			line += " · cast " + strings.Join(r.Cast, ", ")
		}
		lines = append(lines, line)
	}
	if v := strings.TrimSpace(r.StylePrompt); v != "" {
		lines = append(lines, "Style: "+v)
	}
	return strings.Join(lines, "\n")
}

// MetaFor builds the job metadata that tags a generation job as a take of this
// shot (shot block id, canonical absolute script path, requirement fingerprint).
func (r ShotRequirement) MetaFor(scriptFile string) map[string]string {
	return r.MetaForFingerprint(r.Fingerprint(), scriptFile)
}

// MetaForFingerprint is MetaFor with an explicit fingerprint (the board's
// value, which equals r.Fingerprint()).
func (r ShotRequirement) MetaForFingerprint(fp, scriptFile string) map[string]string {
	abs := strings.TrimSpace(scriptFile)
	if abs != "" {
		if a, err := filepath.Abs(abs); err == nil {
			abs = a
		}
	}
	return map[string]string{
		"shot":        r.Block,
		"script":      abs,
		"requirement": fp,
	}
}

// BuildShotGenerationSpec derives the generation inputs of one shot block:
// prompt (GenPrompt), reference images (entry refs + style refs, sorted),
// provider/model/duration from the requirement, and the meta that turns the
// finished job into a take of that shot.
func BuildShotGenerationSpec(doc *Document, shots *Shots, scriptFile, block string) (*ShotGenerationSpec, error) {
	if doc == nil || shots == nil {
		return nil, fmt.Errorf("nil document or shots ledger")
	}
	detail, err := BuildShotDetail(doc, shots, nil, block)
	if err != nil {
		return nil, err
	}
	req := detail.Requirement
	refs := append(append([]string{}, req.Refs...), req.StyleRefs...)
	spec := &ShotGenerationSpec{
		Block:       req.Block,
		Prompt:      req.GenPrompt(),
		Refs:        sortedUniqueStrings(refs),
		Provider:    strings.TrimSpace(req.Provider),
		Model:       strings.TrimSpace(req.Model),
		DurationSec: req.DurationSec,
		Fingerprint: detail.State.Fingerprint,
		Meta:        req.MetaForFingerprint(detail.State.Fingerprint, scriptFile),
		Requirement: req,
	}
	return spec, nil
}
