package story

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// PersonaFinding is one possible out-of-character moment reported by the LLM
// persona scan.
type PersonaFinding struct {
	Scene      string  `json:"scene,omitempty"`
	Character  string  `json:"character,omitempty"`
	Block      string  `json:"block,omitempty"`
	Issue      string  `json:"issue,omitempty"` // out_of_character | unmotivated_shift | contradiction
	Quote      string  `json:"quote,omitempty"`
	Reason     string  `json:"reason,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
}

// PersonaScanOptions configures a character-consistency scan.
type PersonaScanOptions struct {
	Scene         string
	MinConfidence float64
	// Provider, Model and Temperature describe the model call for the cache
	// key only — Ask performs the call. Temperature < 0 means the provider's
	// default.
	Provider    string
	Model       string
	Temperature float64
	// CacheDir enables the on-disk report cache (see LeakScanOptions.CacheDir);
	// Refresh ignores an existing entry and recomputes it.
	CacheDir string
	Refresh  bool
	Ask      func(ctx context.Context, system, prompt string) (string, error)
}

// PersonaScanReport is the answer of `vivat story personascan`.
type PersonaScanReport struct {
	OK       bool             `json:"ok"`
	Name     string           `json:"name,omitempty"`
	Revision int              `json:"revision"`
	Scenes   []string         `json:"scenes"`
	Units    int              `json:"units"`
	Findings []PersonaFinding `json:"findings"`
	Issues   []CheckIssue     `json:"issues"`
	// Cached is true when the report came from the report cache instead of a
	// fresh model call; CacheKey is the short content+parameters fingerprint
	// (empty when caching is off).
	Cached   bool   `json:"cached,omitempty"`
	CacheKey string `json:"cacheKey,omitempty"`
}

const personaScanSystemPrompt = "You are a character consistency editor for fiction. You verify that a character's " +
	"speech and actions stay true to who they are at this point in the story. You receive the character's core " +
	"(want, need, lie, truth, wound), their current dynamic state (goal, outward mask, inner tension), recent " +
	"memories, and the scene blocks written for them. A contradiction CAN be intentional when the current state or " +
	"tension explains it — do not flag those. Report ONLY clear problems: (1) out_of_character — behaviour or speech " +
	"that contradicts the core constants without any state or tension to justify it; (2) unmotivated_shift — a sudden " +
	"change of stance/goal with no event in the scene to cause it; (3) contradiction — a line that contradicts the " +
	"character's own stated goal/mask in this state. Cite a short exact quote and explain the conflict. " +
	"Do NOT flag a memorable one-liner, catchphrase, joke, taunt, rhetorical flourish or defiant declaration " +
	"merely because it is terse or dramatic — only when its content contradicts the core or the current state. " +
	"When in doubt, leave it out (or report with confidence below 0.6). Answer with " +
	`strict JSON only: {"findings":[{"block":"<block id>","issue":"out_of_character|unmotivated_shift|contradiction","quote":"<short quote>","reason":"<why>","confidence":0.0}]}`

type personaUnit struct {
	Scene       string
	Character   string
	CharacterNm string
	Core        Character
	State       *State
	Memories    []POVMemory
	Present     []string
	Blocks      []*Block
}

// personaUnits builds the (scene, character) units for characters that carry
// enough persona data (at least two core constants, or an effective state). Blocks follow the
// knower rule: narration → scene POV, dialogue → speaker.
func personaUnits(doc *Document, sceneFilter string) ([]personaUnit, []string, error) {
	filterIdx := -1
	if sceneFilter != "" {
		order := discourseOrder(doc)
		if pos, ok := order[sceneFilter]; ok {
			filterIdx = pos[0]
		} else {
			return nil, nil, fmt.Errorf("scene %q not found", sceneFilter)
		}
	}
	chars := map[string]Character{}
	for i := range doc.Characters {
		chars[strings.TrimSpace(doc.Characters[i].ID)] = doc.Characters[i]
	}
	// A character is scanned when they carry enough persona to judge against:
	// at least two core constants (want / need / lie / truth / wound) or an
	// effective state. A one-field NPC (e.g. only a want) is skipped — it has
	// no persona sheet to drift from.
	hasPersona := func(id string, state *State) bool {
		c := chars[id]
		n := 0
		for _, v := range []string{c.Want, c.Need, c.Lie, c.Truth, c.Wound} {
			if v != "" {
				n++
			}
		}
		return n >= 2 || state != nil
	}
	var units []personaUnit
	scenes := []string{}
	for si := range doc.Scenes {
		if filterIdx >= 0 && si != filterIdx {
			continue
		}
		sc := &doc.Scenes[si]
		var order []string
		byKnower := map[string][]*Block{}
		for bi := range sc.Beats {
			for ki := range sc.Beats[bi].Blocks {
				blk := &sc.Beats[bi].Blocks[ki]
				if strings.TrimSpace(blk.Text) == "" {
					continue
				}
				var knower string
				switch blk.Kind {
				case KindDialogue:
					knower = strings.TrimSpace(blk.Character)
				case KindProse, KindAction, KindShot:
					knower = strings.TrimSpace(sc.POV)
				default:
					continue
				}
				if knower == "" {
					continue
				}
				if _, ok := byKnower[knower]; !ok {
					order = append(order, knower)
				}
				byKnower[knower] = append(byKnower[knower], blk)
			}
		}
		scanned := false
		for _, id := range order {
			state := currentStateAt(doc, id, si)
			if !hasPersona(id, state) {
				continue
			}
			mem := memoryStreamAt(doc, id, si)
			if len(mem) > 5 {
				mem = mem[len(mem)-5:]
			}
			units = append(units, personaUnit{
				Scene: sc.ID, Character: id, CharacterNm: chars[id].Name, Core: chars[id],
				State: state, Memories: mem, Present: append([]string(nil), sc.Characters...), Blocks: byKnower[id],
			})
			scanned = true
		}
		if scanned {
			scenes = append(scenes, sc.ID)
		}
	}
	return units, scenes, nil
}

func (u personaUnit) prompt() string {
	var b strings.Builder
	who := u.Character
	if u.CharacterNm != "" {
		who += " (" + u.CharacterNm + ")"
	}
	fmt.Fprintf(&b, "Character: %s\nScene: %s\n\n", who, u.Scene)
	b.WriteString("CORE (constant):\n")
	core := make([]string, 0, 5)
	if u.Core.Want != "" {
		core = append(core, "want: "+u.Core.Want)
	}
	if u.Core.Need != "" {
		core = append(core, "need: "+u.Core.Need)
	}
	if u.Core.Lie != "" {
		core = append(core, "lie: "+u.Core.Lie)
	}
	if u.Core.Truth != "" {
		core = append(core, "truth: "+u.Core.Truth)
	}
	if u.Core.Wound != "" {
		core = append(core, "wound: "+u.Core.Wound)
	}
	if len(core) == 0 {
		b.WriteString("(none)\n")
	} else {
		for _, c := range core {
			b.WriteString("- " + c + "\n")
		}
	}
	b.WriteString("\nCURRENT STATE (at this scene):\n")
	if u.State == nil {
		b.WriteString("(none)\n")
	} else {
		if u.State.Goal != "" {
			b.WriteString("- goal: " + u.State.Goal + "\n")
		}
		if u.State.Mask != "" {
			b.WriteString("- mask: " + u.State.Mask + "\n")
		}
		if u.State.Tension != "" {
			b.WriteString("- tension: " + u.State.Tension + "\n")
		}
	}
	if len(u.Memories) > 0 {
		b.WriteString("\nRECENT MEMORIES:\n")
		for _, m := range u.Memories {
			b.WriteString("- " + m.Text)
			if m.Feeling != "" {
				b.WriteString(" (" + m.Feeling + ")")
			}
			b.WriteString("\n")
		}
	}
	if len(u.Present) > 0 {
		b.WriteString("\nPRESENT: " + strings.Join(u.Present, ", ") + "\n")
	}
	b.WriteString("\nBLOCKS:\n")
	used := 0
	for _, blk := range u.Blocks {
		line := fmt.Sprintf("[%s] %s", blk.ID, blk.Kind)
		if blk.Kind == KindDialogue {
			line += " (speaker " + blk.Character + ")"
		}
		line += ": " + strings.TrimSpace(blk.Text) + "\n"
		if used+len(line) > leakScanBlockBudget {
			b.WriteString("(further blocks omitted for length)\n")
			break
		}
		b.WriteString(line)
		used += len(line)
	}
	b.WriteString("\nReturn JSON only: {\"findings\":[{\"block\":\"…\",\"issue\":\"out_of_character|unmotivated_shift|contradiction\",\"quote\":\"…\",\"reason\":\"…\",\"confidence\":0.0}]} or {\"findings\":[]}.")
	return b.String()
}

// ParsePersonaFindings parses the model answer (object with findings or a bare
// array, optionally wrapped in prose/code fences).
func ParsePersonaFindings(text string) ([]PersonaFinding, error) {
	s := strings.TrimSpace(text)
	objStart, objEnd := strings.Index(s, "{"), strings.LastIndex(s, "}")
	arrStart, arrEnd := strings.Index(s, "["), strings.LastIndex(s, "]")
	if objStart >= 0 && objEnd > objStart && (arrStart < 0 || objStart < arrStart) {
		var wrapper struct {
			Findings []PersonaFinding `json:"findings"`
		}
		if err := json.Unmarshal([]byte(s[objStart:objEnd+1]), &wrapper); err != nil {
			return nil, fmt.Errorf("parse persona scan JSON: %w", err)
		}
		if wrapper.Findings == nil {
			return []PersonaFinding{}, nil
		}
		return wrapper.Findings, nil
	}
	if arrStart >= 0 && arrEnd > arrStart {
		var list []PersonaFinding
		if err := json.Unmarshal([]byte(s[arrStart:arrEnd+1]), &list); err != nil {
			return nil, fmt.Errorf("parse persona scan JSON: %w", err)
		}
		return list, nil
	}
	return nil, errors.New("no JSON findings in model response")
}

// PersonaScan runs an advisory LLM character-consistency scan: per (scene,
// character with persona data) it asks whether the character's blocks break
// character (out_of_character / unmotivated_shift / contradiction). Findings
// become warning issues with code persona_drift; not merged into check.
func PersonaScan(ctx context.Context, doc *Document, opts PersonaScanOptions) (*PersonaScanReport, error) {
	if doc == nil {
		return nil, errors.New("nil document")
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	minConf := opts.MinConfidence
	if minConf <= 0 {
		minConf = 0.6
	}
	scene := strings.TrimSpace(opts.Scene)
	units, scenes, err := personaUnits(doc, scene)
	if err != nil {
		return nil, err
	}
	cacheDir := strings.TrimSpace(opts.CacheDir)
	cachePath, cacheKey := "", ""
	if cacheDir != "" {
		kh := newScanKey("personascan", personaScanSystemPrompt, scanKeyParams(opts.Provider, opts.Model, opts.Temperature, minConf, scene)...)
		for _, u := range units {
			kh.add(u.Scene + "\x1f" + u.Character)
			kh.add(u.prompt())
		}
		key := kh.sum()
		cacheKey = key[:16]
		cachePath = scanCachePath(cacheDir, "personascan", key)
		if !opts.Refresh {
			var cached PersonaScanReport
			if scanCacheLoad(cachePath, &cached) {
				cached.Cached = true
				cached.CacheKey = cacheKey
				cached.Name = doc.Name
				cached.Revision = doc.Revision
				return &cached, nil
			}
		}
	}
	if opts.Ask == nil {
		return nil, errors.New("a text-model caller (Ask) is required")
	}
	report := &PersonaScanReport{
		Name: doc.Name, Revision: doc.Revision, Scenes: scenes, Units: len(units),
		Findings: []PersonaFinding{}, Issues: []CheckIssue{}, OK: true, CacheKey: cacheKey,
	}
	seen := map[string]bool{}
	validIssue := map[string]bool{"out_of_character": true, "unmotivated_shift": true, "contradiction": true}
	for _, u := range units {
		answer, aerr := opts.Ask(ctx, personaScanSystemPrompt, u.prompt())
		if aerr != nil {
			return nil, fmt.Errorf("persona scan %s/%s: %w", u.Scene, u.Character, aerr)
		}
		findings, perr := ParsePersonaFindings(answer)
		if perr != nil {
			return nil, fmt.Errorf("persona scan %s/%s: %w", u.Scene, u.Character, perr)
		}
		blockIDs := map[string]bool{}
		for _, blk := range u.Blocks {
			blockIDs[blk.ID] = true
		}
		for _, f := range findings {
			f.Scene = u.Scene
			f.Character = u.Character
			f.Block = strings.TrimSpace(f.Block)
			if !blockIDs[f.Block] {
				continue
			}
			f.Issue = strings.ToLower(strings.TrimSpace(f.Issue))
			if f.Issue == "" {
				f.Issue = "out_of_character"
			}
			if !validIssue[f.Issue] {
				f.Issue = "out_of_character"
			}
			if f.Confidence > 0 && f.Confidence < minConf {
				continue
			}
			if f.Confidence == 0 {
				f.Confidence = 1
			}
			key := u.Scene + "\x00" + f.Block + "\x00" + f.Issue
			if seen[key] {
				continue
			}
			seen[key] = true
			report.Findings = append(report.Findings, f)
			msg := fmt.Sprintf("block %s (%s, scene %s): %s", f.Block, u.Character, u.Scene, f.Issue)
			if f.Quote != "" {
				msg += fmt.Sprintf(" — %q", f.Quote)
			}
			if f.Reason != "" {
				msg += " (" + f.Reason + ")"
			}
			msg += fmt.Sprintf(" [confidence %.2f]", f.Confidence)
			report.Issues = append(report.Issues, CheckIssue{Severity: "warning", Code: "persona_drift", Message: msg, Scene: u.Scene, Block: f.Block})
		}
	}
	sort.SliceStable(report.Findings, func(i, j int) bool {
		if report.Findings[i].Scene != report.Findings[j].Scene {
			return report.Findings[i].Scene < report.Findings[j].Scene
		}
		return report.Findings[i].Block < report.Findings[j].Block
	})
	report.OK = len(report.Findings) == 0
	if cachePath != "" {
		_ = scanCacheSave(cachePath, report)
	}
	return report, nil
}

// IssueCounts returns (errors, warnings) for the findings.
func (r *PersonaScanReport) IssueCounts() (errs, warns int) {
	for _, issue := range r.Issues {
		if issue.Severity == "error" {
			errs++
		} else {
			warns++
		}
	}
	return errs, warns
}
