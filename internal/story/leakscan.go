package story

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// LeakFinding is one possible knowledge leak reported by the LLM text scan.
type LeakFinding struct {
	Scene      string  `json:"scene,omitempty"`
	Character  string  `json:"character,omitempty"`
	Block      string  `json:"block,omitempty"`
	Fact       string  `json:"fact,omitempty"`
	Quote      string  `json:"quote,omitempty"`
	Reason     string  `json:"reason,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
}

// LeakScanOptions configures a text-level leak scan.
type LeakScanOptions struct {
	// Scene limits the scan to one scene (scene id or a beat id inside it).
	Scene string
	// MinConfidence drops findings below this confidence (default 0.75).
	MinConfidence float64
	// Provider, Model and Temperature describe the model call for the cache
	// key only — Ask performs the call. Temperature < 0 means the provider's
	// default.
	Provider    string
	Model       string
	Temperature float64
	// CacheDir enables the on-disk report cache: a scan whose prompts and
	// parameters fingerprint the same returns the stored report instead of
	// calling the model again, so the same revision always answers the same.
	// Refresh ignores an existing entry and recomputes it.
	CacheDir string
	Refresh  bool
	// Ask is the text-model call: it receives (ctx, system, prompt) and returns
	// the model's raw answer (expected to be JSON). Required for a fresh scan
	// (a cache hit does not call it).
	Ask func(ctx context.Context, system, prompt string) (string, error)
}

// LeakScanReport is the answer of `vivat story leakscan`.
type LeakScanReport struct {
	OK       bool          `json:"ok"`
	Name     string        `json:"name,omitempty"`
	Revision int           `json:"revision"`
	Scenes   []string      `json:"scenes"`
	Units    int           `json:"units"`
	Findings []LeakFinding `json:"findings"`
	Issues   []CheckIssue  `json:"issues"`
	// Cached is true when the report came from the report cache instead of a
	// fresh model call; CacheKey is the short content+parameters fingerprint
	// (empty when caching is off).
	Cached   bool   `json:"cached,omitempty"`
	CacheKey string `json:"cacheKey,omitempty"`
}

const leakScanSystemPrompt = "You are a continuity editor for fiction. You verify viewpoint discipline: a character's " +
	"narration, inner monologue and dialogue must not reveal, imply, presuppose or act on a fact that the character " +
	"does not know yet at this point in the story. You receive the facts the character KNOWS and the SECRET facts they " +
	"must not know yet, followed by the scene blocks written from their viewpoint or spoken by them. Report a finding " +
	"ONLY when a block clearly relies on one of the listed SECRET facts; cite the secret fact id and a short exact " +
	"quote from the block. Do not flag a character's ignorance, wrong beliefs, feelings, or generic observations that " +
	"are not tied to a secret fact. Answer with strict JSON only, no prose: " +
	`{"findings":[{"block":"<block id>","fact":"<secret fact id>","quote":"<short quote>","reason":"<why>","confidence":0.0}]}`

type leakUnit struct {
	Scene       string
	SceneIndex  int
	Character   string
	CharacterNm string
	Blocks      []*Block
	Known       []POVFact
	Secrets     []Fact
}

// leakUnits builds the (scene, knower) scan units for the document: narration
// blocks (prose/action/shot) belong to the scene POV, dialogue to its speaker;
// note/transition blocks are ignored. A knower's blocks are split into segments
// whenever their known set changes (knowledge is resolved per beat), so a fact
// learned at a later beat stays secret for the blocks before it. Units without
// secrets or blocks are skipped.
func leakUnits(doc *Document, sceneFilter string) ([]leakUnit, []string, error) {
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
		names[doc.Characters[i].ID] = doc.Characters[i].Name
	}
	order := discourseOrder(doc)
	var units []leakUnit
	scenes := []string{}
	for si := range doc.Scenes {
		if filterIdx >= 0 && si != filterIdx {
			continue
		}
		sc := &doc.Scenes[si]
		type blockAt struct {
			blk *Block
			bi  int
		}
		var knowerOrder []string
		byKnower := map[string][]blockAt{}
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			for ki := range beat.Blocks {
				blk := &beat.Blocks[ki]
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
					knowerOrder = append(knowerOrder, knower)
				}
				byKnower[knower] = append(byKnower[knower], blockAt{blk: blk, bi: bi})
			}
		}
		scanned := false
		for _, knower := range knowerOrder {
			// Knowledge is resolved per beat: a knower's blocks are grouped into
			// segments sharing the same known set, so a fact learned at a later beat
			// of the scene stays secret for the blocks before it.
			type segment struct {
				known  []POVFact
				sig    string
				blocks []*Block
			}
			var segs []*segment
			var cur *segment
			for _, ba := range byKnower[knower] {
				known := knownFactsAtPositionWith(doc, order, knower, [2]int{si, ba.bi})
				ids := make([]string, len(known))
				for i, kf := range known {
					ids[i] = kf.Fact
				}
				sig := strings.Join(ids, "\x00")
				if cur == nil || cur.sig != sig {
					cur = &segment{known: known, sig: sig}
					segs = append(segs, cur)
				}
				cur.blocks = append(cur.blocks, ba.blk)
			}
			for _, seg := range segs {
				knownSet := map[string]bool{}
				for _, kf := range seg.known {
					knownSet[kf.Fact] = true
				}
				secrets := make([]Fact, 0)
				for _, f := range doc.effectiveFacts() {
					if f.Public || knownSet[f.ID] {
						continue
					}
					secrets = append(secrets, f)
				}
				if len(secrets) == 0 {
					continue
				}
				units = append(units, leakUnit{
					Scene: sc.ID, SceneIndex: si, Character: knower, CharacterNm: names[knower],
					Blocks: seg.blocks, Known: seg.known, Secrets: secrets,
				})
				scanned = true
			}
		}
		if scanned {
			scenes = append(scenes, sc.ID)
		}
	}
	return units, scenes, nil
}

const leakScanBlockBudget = 16000

func (u leakUnit) prompt() string {
	var b strings.Builder
	who := u.Character
	if u.CharacterNm != "" {
		who += " (" + u.CharacterNm + ")"
	}
	fmt.Fprintf(&b, "Viewpoint character: %s\nScene: %s\n\n", who, u.Scene)
	b.WriteString("KNOWN FACTS (this character knows these at this scene):\n")
	if len(u.Known) == 0 {
		b.WriteString("(none)\n")
	}
	for _, kf := range u.Known {
		if kf.Belief != "" {
			fmt.Fprintf(&b, "- %s: %s (character believes: %s)\n", kf.Fact, kf.Text, kf.Belief)
		} else {
			fmt.Fprintf(&b, "- %s: %s\n", kf.Fact, kf.Text)
		}
	}
	b.WriteString("\nSECRET FACTS (this character must NOT know these yet):\n")
	for _, f := range u.Secrets {
		fmt.Fprintf(&b, "- %s: %s\n", f.ID, f.Text)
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
	b.WriteString("\nReturn JSON only: {\"findings\":[{\"block\":\"…\",\"fact\":\"…\",\"quote\":\"…\",\"reason\":\"…\",\"confidence\":0.0}]} or {\"findings\":[]}.")
	return b.String()
}

// ParseLeakFindings parses the model answer into findings. It accepts a JSON
// object {"findings":[…]} or a bare array, optionally wrapped in prose or code
// fences (the first '{' … last '}' or first '[' … last ']' is decoded).
func ParseLeakFindings(text string) ([]LeakFinding, error) {
	s := strings.TrimSpace(text)
	objStart, objEnd := strings.Index(s, "{"), strings.LastIndex(s, "}")
	arrStart, arrEnd := strings.Index(s, "["), strings.LastIndex(s, "]")
	if objStart >= 0 && objEnd > objStart && (arrStart < 0 || objStart < arrStart) {
		var wrapper struct {
			Findings []LeakFinding `json:"findings"`
		}
		if err := json.Unmarshal([]byte(s[objStart:objEnd+1]), &wrapper); err != nil {
			return nil, fmt.Errorf("parse leak scan JSON: %w", err)
		}
		if wrapper.Findings == nil {
			return []LeakFinding{}, nil
		}
		return wrapper.Findings, nil
	}
	if arrStart >= 0 && arrEnd > arrStart {
		var list []LeakFinding
		if err := json.Unmarshal([]byte(s[arrStart:arrEnd+1]), &list); err != nil {
			return nil, fmt.Errorf("parse leak scan JSON: %w", err)
		}
		return list, nil
	}
	return nil, errors.New("no JSON findings in model response")
}

// LeakScan runs the text-level knowledge-leak scan: for every (scene, knower,
// knowledge segment) unit it asks the model whether any block reveals or acts
// on a fact the knower does not know yet. This is advisory (issue severity
// "warning", code knowledge_leak_llm) and complements the deterministic
// mentions-based knowledge_leak check.
func LeakScan(ctx context.Context, doc *Document, opts LeakScanOptions) (*LeakScanReport, error) {
	if doc == nil {
		return nil, errors.New("nil document")
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	minConf := opts.MinConfidence
	if minConf <= 0 {
		minConf = 0.75
	}
	scene := strings.TrimSpace(opts.Scene)
	units, scenes, err := leakUnits(doc, scene)
	if err != nil {
		return nil, err
	}
	// Report cache: the key is the fingerprint of the exact prompts (document
	// content, prompt templates, scene filter) plus the call parameters, so an
	// unchanged script + settings gives the same report back without another
	// model call and a sampled model cannot flip a gate between runs.
	cacheDir := strings.TrimSpace(opts.CacheDir)
	cachePath, cacheKey := "", ""
	if cacheDir != "" {
		kh := newScanKey("leakscan", leakScanSystemPrompt, scanKeyParams(opts.Provider, opts.Model, opts.Temperature, minConf, scene)...)
		for _, u := range units {
			kh.add(u.Scene + "\x1f" + u.Character)
			kh.add(u.prompt())
		}
		key := kh.sum()
		cacheKey = key[:16]
		cachePath = scanCachePath(cacheDir, "leakscan", key)
		if !opts.Refresh {
			var cached LeakScanReport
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
	report := &LeakScanReport{
		Name: doc.Name, Revision: doc.Revision, Scenes: scenes, Units: len(units),
		Findings: []LeakFinding{}, Issues: []CheckIssue{}, OK: true, CacheKey: cacheKey,
	}
	seen := map[string]bool{}
	for _, u := range units {
		answer, aerr := opts.Ask(ctx, leakScanSystemPrompt, u.prompt())
		if aerr != nil {
			return nil, fmt.Errorf("leak scan %s/%s: %w", u.Scene, u.Character, aerr)
		}
		findings, perr := ParseLeakFindings(answer)
		if perr != nil {
			return nil, fmt.Errorf("leak scan %s/%s: %w", u.Scene, u.Character, perr)
		}
		blockIDs := map[string]bool{}
		for _, blk := range u.Blocks {
			blockIDs[blk.ID] = true
		}
		secretIDs := map[string]bool{}
		for _, f := range u.Secrets {
			secretIDs[f.ID] = true
		}
		for _, f := range findings {
			f.Scene = u.Scene
			f.Character = u.Character
			f.Block = strings.TrimSpace(f.Block)
			f.Fact = strings.TrimSpace(f.Fact)
			if !blockIDs[f.Block] || !secretIDs[f.Fact] {
				continue // hallucinated block/fact or a fact the character does know
			}
			if f.Confidence > 0 && f.Confidence < minConf {
				continue
			}
			if f.Confidence == 0 {
				f.Confidence = 1
			}
			key := u.Scene + "\x00" + f.Block + "\x00" + f.Fact
			if seen[key] {
				continue
			}
			seen[key] = true
			report.Findings = append(report.Findings, f)
			msg := fmt.Sprintf("block %s (%s, scene %s): possible knowledge leak of fact %q", f.Block, u.Character, u.Scene, f.Fact)
			if f.Quote != "" {
				msg += fmt.Sprintf(" — %q", f.Quote)
			}
			if f.Reason != "" {
				msg += " (" + f.Reason + ")"
			}
			msg += fmt.Sprintf(" [confidence %.2f]", f.Confidence)
			report.Issues = append(report.Issues, CheckIssue{
				Severity: "warning", Code: "knowledge_leak_llm", Message: msg,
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
func (r *LeakScanReport) IssueCounts() (errs, warns int) {
	for _, issue := range r.Issues {
		if issue.Severity == "error" {
			errs++
		} else {
			warns++
		}
	}
	return errs, warns
}
