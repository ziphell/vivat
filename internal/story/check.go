package story

import (
	"fmt"
	"os"
	"strings"
)

// CheckIssue is one problem found by Check.
type CheckIssue struct {
	Severity string `json:"severity"` // error | warning
	Code     string `json:"code"`
	Message  string `json:"message"`
	Scene    string `json:"scene,omitempty"`
	Beat     string `json:"beat,omitempty"`
	Block    string `json:"block,omitempty"`
	Episode  string `json:"episode,omitempty"` // set by series check
}

// CheckReport is the answer of `vivat story check`.
type CheckReport struct {
	OK         bool   `json:"ok"`
	Path       string `json:"path"`
	Name       string `json:"name,omitempty"`
	Form       string `json:"form,omitempty"`
	Revision   int    `json:"revision"`
	Characters int    `json:"characters"`
	Facts      int    `json:"facts"`
	Flags      int    `json:"flags"`
	Memory     int    `json:"memory"`
	States     int    `json:"states"`
	Arcs       int    `json:"arcs"`
	Relations  int    `json:"relations"`
	Kernel     string `json:"kernel,omitempty"`
	Scenes     int    `json:"scenes"`
	Beats      int    `json:"beats"`
	Blocks     int    `json:"blocks"`
	Shots      int    `json:"shots"`
	// Runtime is the pacing estimate (estimated seconds / pages and pacing
	// issues); always present on a successful check. The per-scene breakdown
	// (Runtime.Scenes) is only filled with CheckOptions.RuntimeScenes — on a
	// large script it dominates the JSON; story outline --seconds gives
	// seconds for selected scenes.
	Runtime *RuntimeReport `json:"runtime,omitempty"`
	// ShotsCoverage is the production coverage summary when a sibling
	// shots.xml exists (see shots.go); nil without a ledger. (Shots is the
	// count of shot blocks.)
	ShotsCoverage *ShotsCounts `json:"shotsCoverage,omitempty"`
	Issues        []CheckIssue `json:"issues"`
}

// sceneTurnRoles are the beat roles that count as a scene's turn function.
var sceneTurnRoles = map[string]bool{
	RoleTurn: true, RoleReversal: true, RoleReveal: true, RolePayoff: true, RoleHook: true, RoleCliffhanger: true,
}

type beatPos struct {
	scene  int
	beat   int
	exists bool
}

// CheckOptions toggles optional detail in a CheckReport.
type CheckOptions struct {
	// RuntimeScenes includes the per-scene runtime breakdown
	// (RuntimeReport.Scenes); off by default.
	RuntimeScenes bool
}

// CheckFile loads a script document and runs the plot checks on it.
func CheckFile(arg string) *CheckReport {
	return CheckFileWithOptions(arg, CheckOptions{})
}

// CheckFileWithOptions is CheckFile with CheckOptions.
func CheckFileWithOptions(arg string, opts CheckOptions) *CheckReport {
	file, _, err := ResolveSource(arg)
	if err != nil {
		report := &CheckReport{Path: arg, Issues: []CheckIssue{}}
		report.addIssue("error", "path", err.Error(), "", "", "")
		return report
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		report := &CheckReport{Path: file, Issues: []CheckIssue{}}
		report.addIssue("error", "read", err.Error(), "", "", "")
		return report
	}
	doc, perr := ParseDocumentXML(raw)
	if perr != nil {
		report := &CheckReport{Path: file, Issues: []CheckIssue{}}
		report.addIssue("error", "parse", fmt.Sprintf("parse %s: %v", file, perr), "", "", "")
		return report
	}
	attachKernelFacts(doc, file)
	if carry, cerr := SeriesCarryForFile(file); cerr == nil {
		doc.Carry = carry
	}
	if doc.Carry != nil {
		doc.SeriesScope = SeriesScopeForFile(file)
	}
	report := CheckWithOptions(doc, file, opts)
	attachShots(report, doc, file)
	return report
}

// Check runs the script-source checks: structure (Validate) plus plot rules
// (heading, POV/cast, scene function, beat roles, foreshadow/payoff, shot
// coverage/timing for storyboard form, empty blocks).
func Check(doc *Document, path string) *CheckReport {
	return CheckWithOptions(doc, path, CheckOptions{})
}

// CheckWithOptions is Check with CheckOptions.
func CheckWithOptions(doc *Document, path string, opts CheckOptions) *CheckReport {
	report := &CheckReport{
		Path:   path,
		Name:   doc.Name,
		Form:   doc.FormOrDefault(),
		Scenes: len(doc.Scenes),
		Issues: []CheckIssue{},
	}
	counts := doc.Counts()
	report.Characters, report.Facts, report.Flags, report.Memory = counts.Characters, counts.Facts, counts.Flags, counts.Memory
	report.States, report.Arcs, report.Relations = counts.States, counts.Arcs, counts.Relations
	report.Beats, report.Blocks, report.Shots = counts.Beats, counts.Blocks, counts.Shots
	report.Revision = doc.Revision
	report.OK = true

	// An empty document is not a passing script: no scenes means nothing was
	// checked, so report it as an error (never an all-green ok: true).
	if len(doc.Scenes) == 0 {
		report.addIssue("error", "story_empty",
			"story has no scenes (empty document); add a scene with add_scene before checking", "", "", "")
	}

	structural := doc.Validate()
	report.Revision = doc.Revision
	if structural != nil {
		report.addIssue("error", "invalid", structural.Error(), "", "", "")
	}

	form := doc.FormOrDefault()
	if form == "" {
		form = FormScript
	}
	positions := map[string]beatPos{}
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			positions[doc.Scenes[si].Beats[bi].ID] = beatPos{scene: si, beat: bi, exists: true}
		}
	}
	declared := map[string]bool{}
	for i := range doc.Characters {
		declared[strings.TrimSpace(doc.Characters[i].ID)] = true
	}
	hasCast := len(doc.Characters) > 0
	order := discourseOrder(doc)
	// knownAt answers "does this character know this fact at this discourse
	// position" in O(1) — a fact is known from the earliest anchor of its
	// knowledge entries onward (or from the start when a series carry already
	// knew it). Materializing a full known-fact set per (character, position)
	// grew with characters × beats × facts on large documents.
	publicFact := map[string]bool{}
	for _, f := range doc.effectiveFacts() {
		if f.Public {
			publicFact[f.ID] = true
		}
	}
	minAnchor := map[string][2]int{} // character\x00fact → earliest anchor
	carryKnown := map[string]bool{}
	if doc.Carry != nil {
		for i := range doc.Carry.Knowledge {
			ck := &doc.Carry.Knowledge[i]
			carryKnown[ck.Character+"\x00"+ck.Fact] = true
		}
	}
	for i := range doc.Knowledge {
		k := &doc.Knowledge[i]
		anchor, ok := anchorPosition(order, k.At)
		if !ok {
			continue
		}
		key := k.Character + "\x00" + k.Fact
		if cur, has := minAnchor[key]; !has || posBefore(anchor, cur) {
			minAnchor[key] = anchor
		}
	}
	knownAt := func(character string, pos [2]int, fact string) bool {
		fact = strings.TrimSpace(fact)
		if publicFact[fact] {
			return true
		}
		if character == "" {
			return false
		}
		key := character + "\x00" + fact
		if carryKnown[key] {
			return true
		}
		a, ok := minAnchor[key]
		return ok && !posBefore(pos, a)
	}

	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		endPos := [2]int{si, len(sc.Beats) - 1}
		missingLoc := strings.TrimSpace(sc.Location) == ""
		missingTOD := strings.TrimSpace(sc.TimeOfDay) == ""
		if missingLoc || missingTOD {
			severity := "error"
			if form == FormNovel {
				severity = "warning"
			}
			report.addIssue(severity, "heading_missing",
				fmt.Sprintf("scene %s: heading needs location and timeOfDay (location=%q timeOfDay=%q)", sc.ID, sc.Location, sc.TimeOfDay),
				sc.ID, "", "")
		}
		if form == FormScript && strings.TrimSpace(sc.IntExt) == "" {
			report.addIssue("warning", "heading_intext",
				fmt.Sprintf("scene %s: heading has no intExt (INT|EXT|INT/EXT)", sc.ID), sc.ID, "", "")
		}
		// Scene card (dramatic spine): goal / conflict / outcome.
		var spineMissing []string
		if strings.TrimSpace(sc.Goal) == "" {
			spineMissing = append(spineMissing, "goal")
		}
		if strings.TrimSpace(sc.Conflict) == "" {
			spineMissing = append(spineMissing, "conflict")
		}
		if strings.TrimSpace(sc.Outcome) == "" {
			spineMissing = append(spineMissing, "outcome")
		}
		if len(spineMissing) > 0 {
			report.addIssue("warning", "scene_spine_missing",
				fmt.Sprintf("scene %s: scene card is missing %s (goal: what the POV wants here · conflict: what blocks it · outcome: what the scene turns to)", sc.ID, strings.Join(spineMissing, ", ")),
				sc.ID, "", "")
		}
		cast := map[string]bool{}
		for _, c := range sc.Characters {
			cast[c] = true
		}
		if pov := strings.TrimSpace(sc.POV); pov != "" && len(sc.Characters) > 0 && !cast[pov] {
			report.addIssue("error", "pov_not_present",
				fmt.Sprintf("scene %s: POV %q is not among the present characters (%s)", sc.ID, pov, strings.Join(sc.Characters, ", ")),
				sc.ID, "", "")
		}
		castSeen := map[string]bool{}
		warnCastUnknown := func(id string) {
			id = strings.TrimSpace(id)
			if !hasCast || id == "" || declared[id] || castSeen[id] {
				return
			}
			castSeen[id] = true
			report.addIssue("warning", "cast_unknown",
				fmt.Sprintf("scene %s: character %q is not declared in the document characters", sc.ID, id), sc.ID, "", "")
		}
		warnCastUnknown(sc.POV)
		for _, c := range sc.Characters {
			warnCastUnknown(c)
		}

		hasTurn := false
		sceneHasContent := false
		questBeats := 0
		questSettled := false
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			if role := strings.TrimSpace(beat.Role); role != "" {
				if !KnownRoles[role] {
					report.addIssue("warning", "beat_unknown_role",
						fmt.Sprintf("beat %s: unknown role %q (known: %s)", beat.ID, role, strings.Join(KnownRoleList, ", ")),
						sc.ID, beat.ID, "")
				}
				if sceneTurnRoles[role] {
					hasTurn = true
				}
			}

			// Narrative device catalog: unknown devices and device-specific rules.
			if dev := strings.TrimSpace(beat.Device); dev != "" {
				if _, ok := DeviceByID(dev); !ok {
					report.addIssue("warning", "beat_unknown_device",
						fmt.Sprintf("beat %s: unknown device %q (see vivat story devices)", beat.ID, dev), sc.ID, beat.ID, "")
				}
				if deviceIs(dev, "quest-chain") {
					questBeats++
					if role := strings.TrimSpace(beat.Role); role == RolePayoff || role == RoleTurn || role == RoleResolve {
						questSettled = true
					}
				}
			}
			// Foreshadow / payoff references (accepts foreshadow and builtin/foreshadow).
			if deviceIs(beat.Device, "foreshadow") && strings.TrimSpace(beat.Payoff) == "" {
				report.addIssue("warning", "foreshadow_unpaid",
					fmt.Sprintf("beat %s: foreshadow has no payoff beat — write payoff on this setup beat pointing forward to the payoff beat id ({\"op\":\"update_beat\",\"beat\":\"%s\",\"payoff\":\"<payoff beat id>\"})", beat.ID, beat.ID), sc.ID, beat.ID, "")
			}
			if target := strings.TrimSpace(beat.Payoff); target != "" {
				pos, ok := positions[target]
				if !ok {
					report.addIssue("error", "payoff_missing",
						fmt.Sprintf("beat %s: payoff beat %q does not exist (payoff goes on the earlier setup beat and names the later payoff beat)", beat.ID, target), sc.ID, beat.ID, "")
				} else if pos.scene < si || (pos.scene == si && pos.beat <= bi) {
					report.addIssue("error", "payoff_before_setup",
						fmt.Sprintf("beat %s: payoff beat %q must come after the setup beat — payoff is written on the setup beat and points forward to the payoff beat, not on the payoff beat back to the setup", beat.ID, target), sc.ID, beat.ID, "")
				}
			}

			if strings.TrimSpace(beat.Summary) != "" {
				sceneHasContent = true
			}
			shots := 0
			for ki := range beat.Blocks {
				blk := &beat.Blocks[ki]
				if strings.TrimSpace(blk.Text) != "" {
					sceneHasContent = true
				}
				switch blk.Kind {
				case KindDialogue:
					speaker := strings.TrimSpace(blk.Character)
					if speaker != "" && len(sc.Characters) > 0 && !cast[speaker] {
						report.addIssue("error", "speaker_not_present",
							fmt.Sprintf("block %s: speaker %q is not among the present characters of scene %s (%s)", blk.ID, speaker, sc.ID, strings.Join(sc.Characters, ", ")),
							sc.ID, beat.ID, blk.ID)
					}
					warnCastUnknown(speaker)
				case KindShot:
					shots++
					if form == FormStoryboard && (blk.Shot == nil || blk.Shot.Duration <= 0) {
						report.addIssue("warning", "shot_duration_missing",
							fmt.Sprintf("shot %s: no durationSec estimate", blk.ID), sc.ID, beat.ID, blk.ID)
					}
				case KindProse, KindAction, KindTransition:
					if strings.TrimSpace(blk.Text) == "" {
						report.addIssue("warning", "block_empty",
							fmt.Sprintf("%s block %s has no text", blk.Kind, blk.ID), sc.ID, beat.ID, blk.ID)
					}
				}
				// Knowledge checks: narration is filtered through the scene POV;
				// dialogue through its speaker.
				knower := strings.TrimSpace(sc.POV)
				if blk.Kind == KindDialogue && strings.TrimSpace(blk.Character) != "" {
					knower = strings.TrimSpace(blk.Character)
				}
				if knower != "" {
					pos := [2]int{si, bi}
					for _, fid := range blk.Mentions {
						if !knownAt(knower, pos, fid) {
							report.addIssue("error", "knowledge_leak",
								fmt.Sprintf("block %s: %s mentions fact %q before knowing it (not known at beat %s of scene %s)", blk.ID, knower, fid, beat.ID, sc.ID),
								sc.ID, beat.ID, blk.ID)
						}
					}
				}
				for _, fid := range blk.Reveals {
					for _, c := range sc.Characters {
						if !knownAt(c, endPos, fid) {
							report.addIssue("warning", "reveal_not_recorded",
								fmt.Sprintf("block %s reveals fact %q in scene %s, but character %q has no knowledge of it at or before this scene", blk.ID, fid, sc.ID, c),
								sc.ID, beat.ID, blk.ID)
						}
					}
				}
			}
			if deviceIs(beat.Device, "reveal") {
				recorded := false
				for ki := range beat.Blocks {
					if len(beat.Blocks[ki].Reveals) > 0 {
						recorded = true
						break
					}
				}
				if !recorded {
					report.addIssue("warning", "device_reveal_unrecorded",
						fmt.Sprintf("beat %s: reveal device has no block with reveals facts recorded", beat.ID), sc.ID, beat.ID, "")
				}
			}
			if form == FormStoryboard && shots == 0 {
				report.addIssue("warning", "shot_coverage",
					fmt.Sprintf("beat %s has no shot block (storyboard form)", beat.ID), sc.ID, beat.ID, "")
			}
		}
		if questBeats == 1 {
			report.addIssue("warning", "quest_chain_incomplete",
				fmt.Sprintf("scene %s: quest-chain has only one beat (a chain needs at least an opening and a settlement)", sc.ID), sc.ID, "", "")
		} else if questBeats > 1 && !questSettled {
			report.addIssue("warning", "quest_chain_unresolved",
				fmt.Sprintf("scene %s: quest-chain has no settlement beat (payoff/turn/resolve)", sc.ID), sc.ID, "", "")
		}

		if len(sc.Beats) == 0 || !sceneHasContent {
			report.addIssue("warning", "scene_empty",
				fmt.Sprintf("scene %s has no content (beats/blocks/summary)", sc.ID), sc.ID, "", "")
		}
		if len(sc.Beats) > 0 && !hasTurn {
			report.addIssue("warning", "scene_no_turn",
				fmt.Sprintf("scene %s has no turn-function beat (turn/reveal/payoff/hook/cliffhanger)", sc.ID), sc.ID, "", "")
		}
	}
	knownBySomeone := map[string]bool{}
	for i := range doc.Knowledge {
		knownBySomeone[strings.TrimSpace(doc.Knowledge[i].Fact)] = true
	}
	if doc.Carry != nil {
		for i := range doc.Carry.Knowledge {
			knownBySomeone[strings.TrimSpace(doc.Carry.Knowledge[i].Fact)] = true
		}
	}
	for fi := range doc.Facts {
		f := &doc.Facts[fi]
		if f.Public || knownBySomeone[f.ID] {
			continue
		}
		report.addIssue("warning", "fact_unestablished",
			fmt.Sprintf("fact %q is neither public nor known by any character (add knowledge or mark public)", f.ID), "", "", "")
	}
	// Episodic memory checks: authored memories must come from a scene the
	// character was in (or say how they know it), and divergent accounts of the
	// same kernel event are flagged (intentional when unreliable narration).
	if len(doc.Memory) > 0 {
		for i := range doc.Memory {
			m := &doc.Memory[i]
			p, ok := order[m.At]
			if !ok {
				continue
			}
			si := p[0]
			sc := &doc.Scenes[si]
			if strings.TrimSpace(m.Via) != "" || len(sc.Characters) == 0 {
				continue
			}
			present := false
			if p[1] >= 0 {
				// Anchored at a beat: beat-level presence (beat.characters, POV,
				// dialogue speaker or reveal witness), not mere scene cast.
				present = beatHasCharacter(sc, &sc.Beats[p[1]], m.Character)
			} else {
				for _, c := range sc.Characters {
					if c == m.Character {
						present = true
						break
					}
				}
			}
			if !present {
				report.addIssue("warning", "memory_without_witness",
					fmt.Sprintf("memory of %s at %s: character %q is not present there (set via if they were told, or list them in the beat/scene cast)", m.Text, m.At, m.Character),
					sc.ID, "", "")
			}
		}
		type memGroup struct {
			texts map[string]bool
			chars []string
			seen  map[string]bool
		}
		groups := map[string]*memGroup{}
		var events []string
		for i := range doc.Memory {
			m := &doc.Memory[i]
			ev := strings.TrimSpace(m.Event)
			if ev == "" {
				continue
			}
			g := groups[ev]
			if g == nil {
				g = &memGroup{texts: map[string]bool{}, seen: map[string]bool{}}
				groups[ev] = g
				events = append(events, ev)
			}
			g.texts[m.Text] = true
			if !g.seen[m.Character] {
				g.seen[m.Character] = true
				g.chars = append(g.chars, m.Character)
			}
		}
		for _, ev := range events {
			g := groups[ev]
			if len(g.texts) > 1 {
				report.addIssue("warning", "memory_conflict",
					fmt.Sprintf("memory of event %q differs between characters (%s); intentional if unreliable narration", ev, strings.Join(g.chars, ", ")),
					"", "", "")
			}
		}
	}
	// Arc and dynamic-state checks.
	if len(doc.Arcs) > 0 {
		for i := range doc.Arcs {
			a := &doc.Arcs[i]
			if len(a.Turns) == 0 {
				report.addIssue("warning", "arc_turn_missing",
					fmt.Sprintf("arc %s (%s): no turning beats declared (turns)", a.ID, a.Character), "", "", "")
			}
			if ov := arcCoreOverrides(doc, a); len(ov) > 0 {
				report.addIssue("warning", "arc_core_conflict",
					fmt.Sprintf("arc %s (%s): %s (empty arc fields inherit the character core; keep the override or align them)", a.ID, a.Character, strings.Join(ov, "; ")),
					"", "", "")
			}
		}
	}
	causes := newCauseIndex(doc, order)
	if len(doc.States) > 0 {
		// The first state entry for a character is the opening stance: an entry
		// needs a cause when another entry of the same character sits earlier.
		earlier := make([]bool, len(doc.States))
		type anchorIdx struct {
			pos [2]int
			idx int
		}
		groups := map[string][]anchorIdx{}
		for i := range doc.States {
			st := &doc.States[i]
			pos, ok := order[st.At]
			if !ok {
				continue
			}
			groups[st.Character] = append(groups[st.Character], anchorIdx{pos: pos, idx: i})
		}
		for _, list := range groups {
			for a := 1; a < len(list); a++ {
				for b := a; b > 0 && posBefore(list[b].pos, list[b-1].pos); b-- {
					list[b], list[b-1] = list[b-1], list[b]
				}
			}
			for k := 1; k < len(list); k++ {
				earlier[list[k].idx] = true
			}
		}
		for i := range doc.States {
			st := &doc.States[i]
			if !earlier[i] {
				continue
			}
			pos := order[st.At]
			if !causes.hasCause(st.Character, pos[0], causeMaxBeat(doc, pos)) {
				report.addIssue("warning", "state_without_cause",
					fmt.Sprintf("state change for %s at %s: scene %s has no turn/reveal beat they are present for, flag change, or their knowledge/memory/arc turn to cause it", st.Character, st.At, doc.Scenes[pos[0]].ID),
					doc.Scenes[pos[0]].ID, "", "")
			}
		}
	}
	if len(doc.Relations) > 0 {
		// The first entry for a pair (including a start-anchored one) is the
		// opening stance; later entries for the pair need a cause.
		earlier := make([]bool, len(doc.Relations))
		type anchorIdx struct {
			pos [2]int
			idx int
		}
		groups := map[string][]anchorIdx{}
		startAnchored := map[string]bool{}
		for i := range doc.Relations {
			r := &doc.Relations[i]
			at := strings.TrimSpace(r.At)
			pair := r.From + "\x00" + r.To
			if at == "" {
				startAnchored[pair] = true
				continue
			}
			pos, ok := order[at]
			if !ok {
				continue
			}
			groups[pair] = append(groups[pair], anchorIdx{pos: pos, idx: i})
		}
		for pair, list := range groups {
			if startAnchored[pair] {
				for _, ai := range list {
					earlier[ai.idx] = true
				}
				continue
			}
			for a := 1; a < len(list); a++ {
				for b := a; b > 0 && posBefore(list[b].pos, list[b-1].pos); b-- {
					list[b], list[b-1] = list[b-1], list[b]
				}
			}
			for k := 1; k < len(list); k++ {
				earlier[list[k].idx] = true
			}
		}
		for i := range doc.Relations {
			if !earlier[i] {
				continue
			}
			r := &doc.Relations[i]
			pos := order[strings.TrimSpace(r.At)]
			if !causes.hasCause(r.From, pos[0], causeMaxBeat(doc, pos)) {
				report.addIssue("warning", "relation_without_cause",
					fmt.Sprintf("relation %s → %s changes at %s: scene %s has no turn/reveal beat they are present for, flag change, or their knowledge/memory/arc turn to cause it", r.From, r.To, r.At, doc.Scenes[pos[0]].ID),
					doc.Scenes[pos[0]].ID, "", "")
			}
		}
	}
	sim := Simulate(doc)
	for _, issue := range sim.Issues {
		if issue.Code == "invalid" {
			continue // already reported above via Validate
		}
		report.Issues = append(report.Issues, issue)
		if issue.Severity == "error" {
			report.OK = false
		}
	}
	runtime := EstimateRuntime(doc)
	if !opts.RuntimeScenes {
		runtime.Scenes = nil
	}
	report.Runtime = runtime
	for _, issue := range runtime.Issues {
		report.Issues = append(report.Issues, issue)
		if issue.Severity == "error" {
			report.OK = false
		}
	}
	checkKernelFor(report, doc, path)
	return report
}

func (r *CheckReport) addIssue(severity, code, message, scene, beat, block string) {
	r.Issues = append(r.Issues, CheckIssue{Severity: severity, Code: code, Message: message, Scene: scene, Beat: beat, Block: block})
	if severity == "error" {
		r.OK = false
	}
}

// IssueCounts returns (errors, warnings).
func (r *CheckReport) IssueCounts() (errs, warns int) {
	for _, issue := range r.Issues {
		if issue.Severity == "error" {
			errs++
		} else {
			warns++
		}
	}
	return errs, warns
}

// causeMaxBeat returns the last beat index of the anchor's scene that can
// cause it: the whole scene for a scene anchor (beat -1), the anchor beat
// itself for a beat anchor.
func causeMaxBeat(doc *Document, pos [2]int) int {
	if pos[1] >= 0 {
		return pos[1]
	}
	if pos[0] >= 0 && pos[0] < len(doc.Scenes) {
		return len(doc.Scenes[pos[0]].Beats) - 1
	}
	return -1
}

// turnFunctionRole reports whether a beat role counts as a scene turn function.
func turnFunctionRole(role string) bool { return sceneTurnRoles[strings.TrimSpace(role)] }

// causeIndex answers cause queries for state / relation changes without
// rescanning the ledgers per entry. Per scene it keeps the first beat with a
// flag change; the first beat where a character is present at a turn-function
// or reveal beat is computed lazily per (character, scene); knowledge, memory
// and arc-turn anchors are indexed per (character, scene) by their smallest
// beat index (a scene anchor counts as beat -1).
type causeIndex struct {
	doc         *Document
	order       map[string][2]int
	flagBeat    map[int]int
	charBeat    map[causeKey]int
	knowledgeAt map[causeKey]int
	memoryAt    map[causeKey]int
	arcTurnAt   map[causeKey]int
}

type causeKey struct {
	character string
	scene     int
}

func newCauseIndex(doc *Document, order map[string][2]int) *causeIndex {
	ix := &causeIndex{
		doc:         doc,
		order:       order,
		flagBeat:    map[int]int{},
		charBeat:    map[causeKey]int{},
		knowledgeAt: map[causeKey]int{},
		memoryAt:    map[causeKey]int{},
		arcTurnAt:   map[causeKey]int{},
	}
	setMin := func(m map[causeKey]int, key causeKey, beat int) {
		if cur, ok := m[key]; !ok || beat < cur {
			m[key] = beat
		}
	}
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		for bi := range sc.Beats {
			b := &sc.Beats[bi]
			if len(b.Sets) > 0 || len(b.Clears) > 0 {
				if cur, ok := ix.flagBeat[si]; !ok || bi < cur {
					ix.flagBeat[si] = bi
				}
			}
		}
	}
	for i := range doc.Knowledge {
		k := &doc.Knowledge[i]
		pos, ok := anchorPosition(order, k.At)
		if !ok {
			continue
		}
		setMin(ix.knowledgeAt, causeKey{strings.TrimSpace(k.Character), pos[0]}, pos[1])
	}
	for i := range doc.Memory {
		m := &doc.Memory[i]
		pos, ok := anchorPosition(order, m.At)
		if !ok {
			continue
		}
		setMin(ix.memoryAt, causeKey{strings.TrimSpace(m.Character), pos[0]}, pos[1])
	}
	for i := range doc.Arcs {
		a := &doc.Arcs[i]
		for _, tb := range a.Turns {
			pos, ok := anchorPosition(order, tb)
			if !ok {
				continue
			}
			setMin(ix.arcTurnAt, causeKey{strings.TrimSpace(a.Character), pos[0]}, pos[1])
		}
	}
	return ix
}

// charTurnBeat returns the smallest beat index of the scene where the character
// is present at a turn-function beat or a beat that reveals a fact.
func (ix *causeIndex) charTurnBeat(character string, si int) (int, bool) {
	key := causeKey{character, si}
	if v, ok := ix.charBeat[key]; ok {
		return v, v >= 0
	}
	sc := &ix.doc.Scenes[si]
	first := -1
	for bi := range sc.Beats {
		b := &sc.Beats[bi]
		if turnFunctionRole(b.Role) || beatReveals(b) {
			if beatHasCharacter(sc, b, character) {
				first = bi
				break
			}
		}
	}
	ix.charBeat[key] = first
	return first, first >= 0
}

// hasCause reports whether something in scene si at or before maxBeat plausibly
// causes a change for one character: a flag change; a turn-function beat or a
// fact reveal they are present for at the beat level; or a knowledge entry
// they gain, a memory of theirs or a turn of their arc anchored in the scene
// at or before maxBeat. Unlike a scene-wide check this is scoped to the
// character: a reveal in a beat they are not in does not count for them.
func (ix *causeIndex) hasCause(character string, si, maxBeat int) bool {
	if si < 0 || si >= len(ix.doc.Scenes) {
		return false
	}
	sc := &ix.doc.Scenes[si]
	if maxBeat >= len(sc.Beats) {
		maxBeat = len(sc.Beats) - 1
	}
	if b, ok := ix.flagBeat[si]; ok && b <= maxBeat {
		return true
	}
	if b, ok := ix.charTurnBeat(character, si); ok && b <= maxBeat {
		return true
	}
	key := causeKey{character, si}
	if b, ok := ix.knowledgeAt[key]; ok && b <= maxBeat {
		return true
	}
	if b, ok := ix.memoryAt[key]; ok && b <= maxBeat {
		return true
	}
	if b, ok := ix.arcTurnAt[key]; ok && b <= maxBeat {
		return true
	}
	return false
}
