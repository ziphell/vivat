package story

import (
	"fmt"
	"math"
	"strings"
)

// SceneRuntime is the estimated screen time of one scene, timed from the
// written blocks with the same reading-speed heuristics the TLML projection
// uses (dialogue ≈ 5 chars/s, action/prose ≈ 8 chars/s, a shot takes its
// durationSec or the 2 s default; a page ≈ 60 seconds).
type SceneRuntime struct {
	Scene         string  `json:"scene"`
	Seconds       float64 `json:"seconds"`
	Pages         float64 `json:"pages"`
	TargetSeconds float64 `json:"targetSeconds,omitempty"`
}

// RuntimeReport is the pacing estimate of a document: the estimated runtime
// (from written blocks only), the per-scene breakdown and the pacing issues.
//
// Setting Document.TargetSeconds opts the episode into the episode-level
// rules:
//   - episode_runtime: the estimate differs from the target by more than 15%;
//   - opening_hook_missing: the first scene has no hook beat (role hook /
//     cliffhanger, or a hook / cold-open device);
//   - ending_hook_missing: the last scene has no hook beat.
//
// A scene TargetSeconds adds scene_over_target when the scene estimates more
// than 25% over its target.
type RuntimeReport struct {
	TargetSeconds float64        `json:"targetSeconds,omitempty"`
	TotalSeconds  float64        `json:"totalSeconds"`
	Pages         float64        `json:"pages"`
	Scenes        []SceneRuntime `json:"scenes,omitempty"`
	Issues        []CheckIssue   `json:"issues,omitempty"`
}

// Pacing coefficient defaults (overridable per document via set_meta /
// script.xml root attributes: dialogueCps, actionCps, sceneBaseSeconds,
// shotSeconds).
const (
	defaultDialogueCPS      = 4.0
	defaultActionCPS        = 8.0
	defaultShotSeconds      = 2.0
	defaultSceneBaseSeconds = 0.0
)

// pacingParams resolves the document's pacing coefficients (0 = default).
func pacingParams(doc *Document) (dialogueCPS, actionCPS, shotSeconds, sceneBase float64) {
	dialogueCPS, actionCPS, shotSeconds, sceneBase = defaultDialogueCPS, defaultActionCPS, defaultShotSeconds, defaultSceneBaseSeconds
	if doc != nil {
		if doc.DialogueCPS > 0 {
			dialogueCPS = doc.DialogueCPS
		}
		if doc.ActionCPS > 0 {
			actionCPS = doc.ActionCPS
		}
		if doc.ShotSeconds > 0 {
			shotSeconds = doc.ShotSeconds
		}
		if doc.SceneBaseSeconds > 0 {
			sceneBase = doc.SceneBaseSeconds
		}
	}
	return dialogueCPS, actionCPS, shotSeconds, sceneBase
}

func pacedDialogueSeconds(text string, cps float64) float64 {
	d := float64(runeCountNoSpace(text)) / cps
	if d < 1.2 {
		d = 1.2
	}
	return roundSec(d)
}

func pacedCardSeconds(text string, cps float64) float64 {
	d := float64(runeCountNoSpace(text)) / cps
	if d < 1.5 {
		d = 1.5
	}
	return roundSec(d)
}

// sceneEstimateSeconds times the written blocks of one scene with the
// document's pacing coefficients; a scene with written content also takes the
// scene base seconds (staging / transitions / pauses).
func sceneEstimateSeconds(doc *Document, sc *Scene) float64 {
	dialogueCPS, actionCPS, shotSeconds, sceneBase := pacingParams(doc)
	var total float64
	for bi := range sc.Beats {
		beat := &sc.Beats[bi]
		for ki := range beat.Blocks {
			blk := &beat.Blocks[ki]
			switch blk.Kind {
			case KindDialogue:
				if t := strings.TrimSpace(blk.Text); t != "" {
					total += pacedDialogueSeconds(t, dialogueCPS)
				}
			case KindProse, KindAction:
				if t := strings.TrimSpace(blk.Text); t != "" {
					total += pacedCardSeconds(t, actionCPS)
				}
			case KindShot:
				if blk.Shot != nil && blk.Shot.Duration > 0 {
					total += blk.Shot.Duration
				} else if t := strings.TrimSpace(blk.Text); t != "" {
					total += pacedCardSeconds(t, actionCPS)
				} else {
					total += shotSeconds
				}
			}
		}
	}
	if total > 0 {
		total += sceneBase
	}
	return total
}

// hookBeat reports whether a beat is a hook-function beat: role hook or
// cliffhanger, or a hook / cold-open device.
func hookBeat(beat *Beat) bool {
	role := strings.TrimSpace(beat.Role)
	if role == RoleHook || role == RoleCliffhanger {
		return true
	}
	return deviceIs(beat.Device, "hook") || deviceIs(beat.Device, "cold-open")
}

func sceneHasHook(sc *Scene) bool {
	for bi := range sc.Beats {
		if hookBeat(&sc.Beats[bi]) {
			return true
		}
	}
	return false
}

// EstimateRuntime estimates the episode runtime from what is written and grades
// it against the pacing targets (see RuntimeReport).
func EstimateRuntime(doc *Document) *RuntimeReport {
	report := &RuntimeReport{TargetSeconds: doc.TargetSeconds, Scenes: []SceneRuntime{}, Issues: []CheckIssue{}}
	var total float64
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		sec := sceneEstimateSeconds(doc, sc)
		total += sec
		report.Scenes = append(report.Scenes, SceneRuntime{
			Scene: sc.ID, Seconds: roundSec(sec), Pages: roundSec(sec / 60), TargetSeconds: sc.TargetSeconds,
		})
		if sc.TargetSeconds > 0 && sec > sc.TargetSeconds*1.25 {
			report.Issues = append(report.Issues, CheckIssue{
				Severity: "warning", Code: "scene_over_target",
				Message: fmt.Sprintf("scene %s: estimated %.1fs is over its %.0fs target (+%.0f%%)", sc.ID, sec, sc.TargetSeconds, (sec/sc.TargetSeconds-1)*100),
				Scene:   sc.ID,
			})
		}
	}
	report.TotalSeconds = roundSec(total)
	report.Pages = roundSec(total / 60)
	if doc.TargetSeconds > 0 {
		dev := (total - doc.TargetSeconds) / doc.TargetSeconds
		if math.Abs(dev) > 0.15 {
			dir := "over"
			if dev < 0 {
				dir = "under"
			}
			report.Issues = append(report.Issues, CheckIssue{
				Severity: "warning", Code: "episode_runtime",
				Message: fmt.Sprintf("estimated runtime %.1fs (%.1f pages) is %.0f%% %s the %.0fs target", report.TotalSeconds, report.Pages, math.Abs(dev)*100, dir, doc.TargetSeconds),
			})
		}
		if len(doc.Scenes) > 0 && !sceneHasHook(&doc.Scenes[0]) {
			report.Issues = append(report.Issues, CheckIssue{
				Severity: "warning", Code: "opening_hook_missing",
				Message: fmt.Sprintf("scene %s (first scene): no hook beat — open with a hook / cliffhanger beat (or a hook / cold-open device)", doc.Scenes[0].ID),
				Scene:   doc.Scenes[0].ID,
			})
		}
		if len(doc.Scenes) > 0 && !sceneHasHook(&doc.Scenes[len(doc.Scenes)-1]) {
			report.Issues = append(report.Issues, CheckIssue{
				Severity: "warning", Code: "ending_hook_missing",
				Message: fmt.Sprintf("scene %s (last scene): no hook beat — end the episode on a hook / cliffhanger beat", doc.Scenes[len(doc.Scenes)-1].ID),
				Scene:   doc.Scenes[len(doc.Scenes)-1].ID,
			})
		}
	}
	return report
}
