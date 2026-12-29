package story

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// PlausibilityFinding is one possible real-world/logic problem reported by the
// advisory LLM plausibility scan.
type PlausibilityFinding struct {
	Scene      string  `json:"scene,omitempty"`
	Block      string  `json:"block,omitempty"`
	Issue      string  `json:"issue,omitempty"` // physics | anachronism | logic | plausibility
	Quote      string  `json:"quote,omitempty"`
	Reason     string  `json:"reason,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
}

// PlausibilityScanOptions configures a physical / historical / logical
// plausibility scan.
type PlausibilityScanOptions struct {
	// Scene limits the scan to one scene (scene id or a beat id inside it).
	Scene string
	// MinConfidence drops findings below this confidence (default 0.7).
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

// PlausibilityScanReport is the answer of `vivat story plausibilityscan`.
type PlausibilityScanReport struct {
	OK       bool                  `json:"ok"`
	Name     string                `json:"name,omitempty"`
	Revision int                   `json:"revision"`
	Scenes   []string              `json:"scenes"`
	Units    int                   `json:"units"`
	Findings []PlausibilityFinding `json:"findings"`
	Issues   []CheckIssue          `json:"issues"`
	Cached   bool                  `json:"cached,omitempty"`
	CacheKey string                `json:"cacheKey,omitempty"`
}

const plausibilityScanSystemPrompt = "You are a continuity and plausibility editor for fiction. You check only concrete " +
	"real-world violations in the provided scene: " +
	"(1) physics — an object, device, body or environment cannot do what the text says under real-world physical or " +
	"technical rules (for example a SIM card storing recorded audio, incompatible batteries, a device doing something " +
	"it cannot do); " +
	"(2) anachronism — a device, technology, institution, custom, medical practice or fact that does not belong to the " +
	"story's established period or place (use the scene headings, storyTime, expression and facts as evidence; do not " +
	"invent an era when the story does not establish one); " +
	"(3) logic — a clear internal contradiction or impossible sequence within the provided material (an object destroyed " +
	"then used again, a locked room entered, an action contradicting an established fact). " +
	"Do NOT flag deliberate speculative, fantasy, alternate-history or sci-fi premises (infer the work's contract from " +
	"expression, facts and scene notes), metaphors, unreliable narration " +
	"(unless the text treats the claim as literal fact), ordinary fiction compression, or matters of taste. When in " +
	"doubt, leave it out or give confidence below 0.6. Cite a short exact quote from the block and state the concrete " +
	"real-world rule or contradiction. Answer with strict JSON only, no prose: " +
	`{"findings":[{"block":"<block id>","issue":"physics|anachronism|logic","quote":"<short quote>","reason":"<concrete rule or contradiction>","confidence":0.0}]}`

const (
	plausibilityBlockBudget = 16000
	plausibilityFactsBudget = 4000
)

type plausUnit struct {
	Scene      string
	Name       string
	Expression string
	Scenes     []string // headings of all scenes: setting/period evidence
	Facts      []string // established truth facts
	Heading    string
	Card       []string
	Cast       []string
	Beats      []string
	Blocks     []*Block
}

func plausSceneLine(sc *Scene) string {
	parts := []string{}
	if sc.IntExt != "" {
		parts = append(parts, sc.IntExt)
	}
	if sc.Location != "" {
		parts = append(parts, sc.Location)
	}
	if sc.TimeOfDay != "" {
		parts = append(parts, sc.TimeOfDay)
	}
	line := "- " + sc.ID + ": "
	if len(parts) > 0 {
		line += strings.Join(parts, " · ")
	} else {
		line += "(no heading)"
	}
	if sc.StoryTime != "" {
		line += " · storyTime: " + sc.StoryTime
	}
	if sc.POV != "" {
		line += " · POV " + sc.POV
	}
	return line
}

// plausUnits builds one scan unit per scene with written blocks. Unlike
// leakscan/personascan, plausibility problems are scene-level: every block of
// the scene is sent together with the story's setting evidence (all scene
// headings, expression, truth facts, scene card, cast) so anachronisms and
// cross-block logic contradictions can be judged.
func plausUnits(doc *Document, sceneFilter string) ([]plausUnit, []string, error) {
	filterIdx := -1
	if sceneFilter != "" {
		for si := range doc.Scenes {
			if doc.Scenes[si].ID == sceneFilter {
				filterIdx = si
				break
			}
			for bi := range doc.Scenes[si].Beats {
				if doc.Scenes[si].Beats[bi].ID == sceneFilter {
					filterIdx = si
					break
				}
			}
			if filterIdx >= 0 {
				break
			}
		}
		if filterIdx < 0 {
			return nil, nil, fmt.Errorf("scene %q not found", sceneFilter)
		}
	}
	names := map[string]string{}
	for i := range doc.Characters {
		names[strings.TrimSpace(doc.Characters[i].ID)] = doc.Characters[i].Name
	}
	headings := make([]string, 0, len(doc.Scenes))
	for si := range doc.Scenes {
		headings = append(headings, plausSceneLine(&doc.Scenes[si]))
	}
	facts := make([]string, 0)
	for _, f := range doc.effectiveFacts() {
		facts = append(facts, fmt.Sprintf("- %s: %s", f.ID, f.Text))
	}
	var units []plausUnit
	scenes := []string{}
	for si := range doc.Scenes {
		if filterIdx >= 0 && si != filterIdx {
			continue
		}
		sc := &doc.Scenes[si]
		var blocks []*Block
		beats := make([]string, 0, len(sc.Beats))
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			id := beat.ID
			if beat.Role != "" {
				id += " [" + beat.Role + "]"
			}
			if strings.TrimSpace(beat.Summary) != "" {
				id += " — " + strings.TrimSpace(beat.Summary)
			}
			if len(beat.Blocks) > 0 {
				beats = append(beats, "- "+id)
			}
			for ki := range beat.Blocks {
				blk := &beat.Blocks[ki]
				if strings.TrimSpace(blk.Text) == "" {
					continue
				}
				blocks = append(blocks, blk)
			}
		}
		if len(blocks) == 0 {
			continue
		}
		card := make([]string, 0, 4)
		for _, kv := range []struct{ name, val string }{
			{"goal", sc.Goal}, {"conflict", sc.Conflict}, {"outcome", sc.Outcome}, {"valueShift", sc.ValueShift},
		} {
			if strings.TrimSpace(kv.val) != "" {
				card = append(card, kv.name+": "+kv.val)
			}
		}
		if strings.TrimSpace(sc.Notes) != "" {
			card = append(card, "notes: "+strings.TrimSpace(sc.Notes))
		}
		cast := make([]string, 0, len(sc.Characters)+1)
		seenCast := map[string]bool{}
		addCast := func(id string) {
			id = strings.TrimSpace(id)
			if id == "" || seenCast[id] {
				return
			}
			seenCast[id] = true
			if nm := names[id]; nm != "" {
				cast = append(cast, id+" ("+nm+")")
			} else {
				cast = append(cast, id)
			}
		}
		addCast(sc.POV)
		for _, id := range sc.Characters {
			addCast(id)
		}
		units = append(units, plausUnit{
			Scene: sc.ID, Name: doc.Name, Expression: doc.Expression,
			Scenes: append([]string(nil), headings...), Facts: append([]string(nil), facts...),
			Heading: plausSceneLine(sc), Card: card, Cast: cast, Beats: beats, Blocks: blocks,
		})
		scenes = append(scenes, sc.ID)
	}
	return units, scenes, nil
}

func (u plausUnit) prompt() string {
	var b strings.Builder
	if u.Name != "" {
		fmt.Fprintf(&b, "Story: %s\n", u.Name)
	}
	if strings.TrimSpace(u.Expression) != "" {
		fmt.Fprintf(&b, "Premise (expression): %s\n", strings.TrimSpace(u.Expression))
	}
	b.WriteString("\nSCENES (headings — setting and period evidence):\n")
	if len(u.Scenes) == 0 {
		b.WriteString("(none)\n")
	}
	for _, line := range u.Scenes {
		b.WriteString(line + "\n")
	}
	b.WriteString("\nSTORY FACTS (established truth):\n")
	if len(u.Facts) == 0 {
		b.WriteString("(none)\n")
	}
	used := 0
	for _, line := range u.Facts {
		if used+len(line) > plausibilityFactsBudget {
			b.WriteString("(further facts omitted for length)\n")
			break
		}
		b.WriteString(line + "\n")
		used += len(line) + 1
	}
	b.WriteString("\nCURRENT SCENE:\n" + u.Heading + "\n")
	if len(u.Card) > 0 {
		b.WriteString("SCENE CARD:\n")
		for _, line := range u.Card {
			b.WriteString("- " + line + "\n")
		}
	}
	if len(u.Cast) > 0 {
		b.WriteString("CAST: " + strings.Join(u.Cast, ", ") + "\n")
	}
	if len(u.Beats) > 0 {
		b.WriteString("\nBEATS:\n")
		for _, line := range u.Beats {
			b.WriteString(line + "\n")
		}
	}
	b.WriteString("\nBLOCKS:\n")
	used = 0
	for _, blk := range u.Blocks {
		line := fmt.Sprintf("[%s] %s", blk.ID, blk.Kind)
		if blk.Kind == KindDialogue {
			line += " (speaker " + blk.Character + ")"
		}
		line += ": " + strings.TrimSpace(blk.Text) + "\n"
		if used+len(line) > plausibilityBlockBudget {
			b.WriteString("(further blocks omitted for length)\n")
			break
		}
		b.WriteString(line)
		used += len(line)
	}
	b.WriteString("\nReturn JSON only: {\"findings\":[{\"block\":\"…\",\"issue\":\"physics|anachronism|logic\",\"quote\":\"…\",\"reason\":\"…\",\"confidence\":0.0}]} or {\"findings\":[]}.")
	return b.String()
}

// ParsePlausibilityFindings parses the model answer into findings (object
// with findings or a bare array, optionally wrapped in prose/code fences).
func ParsePlausibilityFindings(text string) ([]PlausibilityFinding, error) {
	s := strings.TrimSpace(text)
	objStart, objEnd := strings.Index(s, "{"), strings.LastIndex(s, "}")
	arrStart, arrEnd := strings.Index(s, "["), strings.LastIndex(s, "]")
	if objStart >= 0 && objEnd > objStart && (arrStart < 0 || objStart < arrStart) {
		var wrapper struct {
			Findings []PlausibilityFinding `json:"findings"`
		}
		if err := json.Unmarshal([]byte(s[objStart:objEnd+1]), &wrapper); err != nil {
			return nil, fmt.Errorf("parse plausibility scan JSON: %w", err)
		}
		if wrapper.Findings == nil {
			return []PlausibilityFinding{}, nil
		}
		return wrapper.Findings, nil
	}
	if arrStart >= 0 && arrEnd > arrStart {
		var list []PlausibilityFinding
		if err := json.Unmarshal([]byte(s[arrStart:arrEnd+1]), &list); err != nil {
			return nil, fmt.Errorf("parse plausibility scan JSON: %w", err)
		}
		return list, nil
	}
	return nil, errors.New("no JSON findings in model response")
}

// PlausibilityScan runs the advisory LLM plausibility scan: per scene it asks
// whether any block violates real-world physical/technical rules, the story's
// established era/setting (anachronism), or internal logic/continuity.
// Findings become warning issues with code plausibility_llm; it never runs as
// part of the deterministic Check.
func PlausibilityScan(ctx context.Context, doc *Document, opts PlausibilityScanOptions) (*PlausibilityScanReport, error) {
	if doc == nil {
		return nil, errors.New("nil document")
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	minConf := opts.MinConfidence
	if minConf <= 0 {
		minConf = 0.7
	}
	scene := strings.TrimSpace(opts.Scene)
	units, scenes, err := plausUnits(doc, scene)
	if err != nil {
		return nil, err
	}
	cacheDir := strings.TrimSpace(opts.CacheDir)
	cachePath, cacheKey := "", ""
	if cacheDir != "" {
		kh := newScanKey("plausibilityscan", plausibilityScanSystemPrompt, scanKeyParams(opts.Provider, opts.Model, opts.Temperature, minConf, scene)...)
		for _, u := range units {
			kh.add(u.Scene)
			kh.add(u.prompt())
		}
		key := kh.sum()
		cacheKey = key[:16]
		cachePath = scanCachePath(cacheDir, "plausibilityscan", key)
		if !opts.Refresh {
			var cached PlausibilityScanReport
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
	report := &PlausibilityScanReport{
		Name: doc.Name, Revision: doc.Revision, Scenes: scenes, Units: len(units),
		Findings: []PlausibilityFinding{}, Issues: []CheckIssue{}, OK: true, CacheKey: cacheKey,
	}
	seen := map[string]bool{}
	validIssue := map[string]bool{"physics": true, "anachronism": true, "logic": true}
	for _, u := range units {
		answer, aerr := opts.Ask(ctx, plausibilityScanSystemPrompt, u.prompt())
		if aerr != nil {
			return nil, fmt.Errorf("plausibility scan %s: %w", u.Scene, aerr)
		}
		findings, perr := ParsePlausibilityFindings(answer)
		if perr != nil {
			return nil, fmt.Errorf("plausibility scan %s: %w", u.Scene, perr)
		}
		blockIDs := map[string]bool{}
		for _, blk := range u.Blocks {
			blockIDs[blk.ID] = true
		}
		for _, f := range findings {
			f.Scene = u.Scene
			f.Block = strings.TrimSpace(f.Block)
			if !blockIDs[f.Block] {
				continue // hallucinated block id
			}
			f.Issue = strings.ToLower(strings.TrimSpace(f.Issue))
			if !validIssue[f.Issue] {
				f.Issue = "plausibility"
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
			msg := fmt.Sprintf("block %s (scene %s): possible %s issue", f.Block, u.Scene, f.Issue)
			if f.Quote != "" {
				msg += fmt.Sprintf(" — %q", f.Quote)
			}
			if f.Reason != "" {
				msg += " (" + f.Reason + ")"
			}
			msg += fmt.Sprintf(" [confidence %.2f]", f.Confidence)
			report.Issues = append(report.Issues, CheckIssue{
				Severity: "warning", Code: "plausibility_llm", Message: msg,
				Scene: u.Scene, Block: f.Block,
			})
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
func (r *PlausibilityScanReport) IssueCounts() (errs, warns int) {
	for _, issue := range r.Issues {
		if issue.Severity == "error" {
			errs++
		} else {
			warns++
		}
	}
	return errs, warns
}
