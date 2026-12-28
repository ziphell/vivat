package story

import (
	"fmt"
	"sort"
	"strings"
)

// The navigation layer is the story document's answer to an agent's context
// budget: a story of any size should be read like a large code repository — an
// index first (outline), then targeted reads (read / grep / refs / pov) —
// instead of dumping the whole document into the context window.

const (
	defaultOutlineLimit = 200
	defaultGrepLimit    = 50
	maxGrepLimit        = 500
)

// OutlineOptions selects a window of the document's outline.
type OutlineOptions struct {
	// Depth is "scene" (default: one line per scene) or "beat" (beats listed
	// under each scene with id, role, summary and block count).
	Depth string
	// Scene limits the outline to one scene (scene id or a beat id inside it).
	Scene string
	// From is the 1-based index of the first scene to return (default 1).
	From int
	// Limit is the maximum number of scenes to return (default 200).
	Limit int
	// Seconds adds the estimated screen time per returned scene (the same
	// reading-speed heuristics as EstimateRuntime) to OutlineScene.Seconds.
	Seconds bool
}

// OutlineBeat is one beat in the outline.
type OutlineBeat struct {
	ID      string `json:"id"`
	Role    string `json:"role,omitempty"`
	Summary string `json:"summary,omitempty"`
	Blocks  int    `json:"blocks"`
}

// OutlineScene is one scene in the outline.
type OutlineScene struct {
	Index      int           `json:"index"` // 1-based document index
	ID         string        `json:"id"`
	Heading    string        `json:"heading"`
	POV        string        `json:"pov,omitempty"`
	Goal       string        `json:"goal,omitempty"`
	ValueShift string        `json:"valueShift,omitempty"`
	Beats      int           `json:"beats"`
	Blocks     int           `json:"blocks"`
	Seconds    float64       `json:"seconds,omitempty"`
	BeatList   []OutlineBeat `json:"beatList,omitempty"`
}

// OutlineCharacter is one character in the outline's cast index.
type OutlineCharacter struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// OutlineResult is the compact document map: counts, the cast index and a
// window of scenes. `Truncated` plus `NextFrom` tell the caller how to fetch
// the rest (like paging through a code map).
type OutlineResult struct {
	Name        string             `json:"name,omitempty"`
	Revision    int                `json:"revision"`
	Counts      Counts             `json:"counts"`
	TargetSec   float64            `json:"targetSeconds,omitempty"`
	Characters  []OutlineCharacter `json:"characters,omitempty"`
	From        int                `json:"from"`
	Returned    int                `json:"returned"`
	TotalScenes int                `json:"totalScenes"`
	Truncated   bool               `json:"truncated,omitempty"`
	NextFrom    int                `json:"nextFrom,omitempty"`
	Scenes      []OutlineScene     `json:"scenes"`
}

// BuildOutline produces the document outline (the index view).
func BuildOutline(doc *Document, opts OutlineOptions) (*OutlineResult, error) {
	if doc == nil {
		return nil, fmt.Errorf("nil document")
	}
	depth := strings.ToLower(strings.TrimSpace(opts.Depth))
	if depth == "" {
		depth = "scene"
	}
	if depth != "scene" && depth != "beat" {
		return nil, fmt.Errorf("depth must be scene|beat (got %q)", opts.Depth)
	}
	from := opts.From
	if from <= 0 {
		from = 1
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = defaultOutlineLimit
	}
	first, last := 0, len(doc.Scenes)
	if opts.Scene != "" {
		si := -1
		for i := range doc.Scenes {
			if doc.Scenes[i].ID == opts.Scene {
				si = i
				break
			}
			for bi := range doc.Scenes[i].Beats {
				if doc.Scenes[i].Beats[bi].ID == opts.Scene {
					si = i
					break
				}
			}
			if si >= 0 {
				break
			}
		}
		if si < 0 {
			return nil, fmt.Errorf("scene %q not found", opts.Scene)
		}
		first, last = si, si+1
		from = 1
	}
	res := &OutlineResult{
		Name: doc.Name, Revision: doc.Revision, Counts: doc.Counts(), TargetSec: doc.TargetSeconds,
		TotalScenes: len(doc.Scenes), Scenes: []OutlineScene{},
	}
	for i := range doc.Characters {
		c := &doc.Characters[i]
		res.Characters = append(res.Characters, OutlineCharacter{ID: c.ID, Name: c.Name})
	}
	start := first + from - 1
	if start > last {
		start = last
	}
	end := start + limit
	if end > last {
		end = last
	}
	res.From = from
	for i := start; i < end; i++ {
		sc := &doc.Scenes[i]
		os := OutlineScene{
			Index: i + 1, ID: sc.ID, Heading: SceneHeading(*sc), POV: sc.POV,
			Goal: sc.Goal, ValueShift: sc.ValueShift, Beats: len(sc.Beats),
		}
		for bi := range sc.Beats {
			b := &sc.Beats[bi]
			os.Blocks += len(b.Blocks)
			if depth == "beat" {
				os.BeatList = append(os.BeatList, OutlineBeat{ID: b.ID, Role: b.Role, Summary: b.Summary, Blocks: len(b.Blocks)})
			}
		}
		if opts.Seconds {
			os.Seconds = roundSec(sceneEstimateSeconds(doc, sc))
		}
		res.Scenes = append(res.Scenes, os)
	}
	res.Returned = len(res.Scenes)
	if end < last {
		res.Truncated = true
		res.NextFrom = from + res.Returned
	}
	return res, nil
}

// ---------------------------------------------------------------------------

// ReadResult is one entity read by id, with the context needed to place it:
// a scene (with its beats and blocks), a beat (blocks + the scene card), a
// block (plus its beat and scene card, with prev/next block ids for stepping),
// or a definition sheet (character / fact / flag / arc).
type ReadResult struct {
	Kind      string     `json:"kind"` // scene | beat | block | character | fact | flag | arc
	ID        string     `json:"id"`
	SceneCard *POVScene  `json:"sceneCard,omitempty"`
	Scene     *Scene     `json:"scene,omitempty"`
	Beat      *Beat      `json:"beat,omitempty"`
	Block     *Block     `json:"block,omitempty"`
	Character *Character `json:"character,omitempty"`
	Fact      *Fact      `json:"fact,omitempty"`
	Flag      *Flag      `json:"flag,omitempty"`
	Arc       *Arc       `json:"arc,omitempty"`
	PrevBeat  string     `json:"prevBeat,omitempty"`
	NextBeat  string     `json:"nextBeat,omitempty"`
	PrevBlock string     `json:"prevBlock,omitempty"`
	NextBlock string     `json:"nextBlock,omitempty"`
}

// povSceneCardFor builds the scene card of one scene.
func povSceneCardFor(sc *Scene) *POVScene {
	card := &POVScene{
		ID: sc.ID, IntExt: sc.IntExt, Location: sc.Location, TimeOfDay: sc.TimeOfDay,
		StoryTime: sc.StoryTime, Notes: sc.Notes,
		Goal: sc.Goal, Conflict: sc.Conflict, Outcome: sc.Outcome, ValueShift: sc.ValueShift,
	}
	for bi := range sc.Beats {
		b := &sc.Beats[bi]
		card.Beats = append(card.Beats, POVBeat{ID: b.ID, Role: b.Role, Summary: b.Summary})
	}
	return card
}

// Read resolves one story id to its entity (go-to-definition). Supported ids:
// scene, beat, block, character, fact, flag and arc.
func Read(doc *Document, id string) (*ReadResult, error) {
	if doc == nil {
		return nil, fmt.Errorf("nil document")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("id is required")
	}
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		if sc.ID == id {
			cp := *sc
			cp.Beats = make([]Beat, len(sc.Beats))
			for bi := range sc.Beats {
				b := sc.Beats[bi]
				b.Blocks = append([]Block(nil), sc.Beats[bi].Blocks...)
				cp.Beats[bi] = b
			}
			cp.Characters = append([]string(nil), sc.Characters...)
			return &ReadResult{Kind: "scene", ID: id, Scene: &cp}, nil
		}
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			if beat.ID == id {
				cp := *beat
				cp.Blocks = append([]Block(nil), beat.Blocks...)
				res := &ReadResult{Kind: "beat", ID: id, Beat: &cp, SceneCard: povSceneCardFor(sc)}
				if bi > 0 {
					res.PrevBeat = sc.Beats[bi-1].ID
				}
				if bi+1 < len(sc.Beats) {
					res.NextBeat = sc.Beats[bi+1].ID
				}
				return res, nil
			}
			for ki := range beat.Blocks {
				blk := &beat.Blocks[ki]
				if blk.ID != id {
					continue
				}
				cp := *blk
				bctx := Beat{ID: beat.ID, Role: beat.Role, Summary: beat.Summary, Blocks: nil}
				res := &ReadResult{Kind: "block", ID: id, Block: &cp, Beat: &bctx, SceneCard: povSceneCardFor(sc)}
				if ki > 0 {
					res.PrevBlock = beat.Blocks[ki-1].ID
				}
				if ki+1 < len(beat.Blocks) {
					res.NextBlock = beat.Blocks[ki+1].ID
				}
				return res, nil
			}
		}
	}
	for i := range doc.Characters {
		if doc.Characters[i].ID == id {
			cp := doc.Characters[i]
			return &ReadResult{Kind: "character", ID: id, Character: &cp}, nil
		}
	}
	for i := range doc.Facts {
		if doc.Facts[i].ID == id {
			cp := doc.Facts[i]
			return &ReadResult{Kind: "fact", ID: id, Fact: &cp}, nil
		}
	}
	for i := range doc.Flags {
		if doc.Flags[i].ID == id {
			cp := doc.Flags[i]
			return &ReadResult{Kind: "flag", ID: id, Flag: &cp}, nil
		}
	}
	for i := range doc.Arcs {
		if doc.Arcs[i].ID == id {
			cp := doc.Arcs[i]
			cp.Turns = append([]string(nil), doc.Arcs[i].Turns...)
			return &ReadResult{Kind: "arc", ID: id, Arc: &cp}, nil
		}
	}
	return nil, fmt.Errorf("id %q not found in scenes, beats, blocks, characters, facts, flags or arcs", id)
}

// ---------------------------------------------------------------------------

// GrepOptions configures a literal text search over the document.
type GrepOptions struct {
	Pattern       string
	Scene         string // limit to one scene (scene id or beat id)
	What          string // limit to one kind: scene|beat|block|character|fact|flag|memory|state|relation|arc
	CaseSensitive bool
	Limit         int // default 50, max 500
}

// grepKinds are the match kinds GrepOptions.What accepts.
var grepKinds = []string{"scene", "beat", "block", "character", "fact", "flag", "memory", "state", "relation", "arc"}

// validateGrepWhat rejects an unknown GrepOptions.What value.
func validateGrepWhat(what string) error {
	what = strings.ToLower(strings.TrimSpace(what))
	if what == "" {
		return nil
	}
	for _, k := range grepKinds {
		if k == what {
			return nil
		}
	}
	return fmt.Errorf("unknown what %q (want %s)", what, strings.Join(grepKinds, "|"))
}

// GrepMatch is one text match with its locator.
type GrepMatch struct {
	Kind    string `json:"kind"` // block | beat | scene | character | fact | flag | memory | state | relation | arc
	Scene   string `json:"scene,omitempty"`
	Beat    string `json:"beat,omitempty"`
	Block   string `json:"block,omitempty"`
	Field   string `json:"field,omitempty"`
	Snippet string `json:"snippet"`
}

// GrepResult is the answer of a text search.
type GrepResult struct {
	Pattern   string      `json:"pattern"`
	Total     int         `json:"total"`
	Returned  int         `json:"returned"`
	Truncated bool        `json:"truncated,omitempty"`
	Matches   []GrepMatch `json:"matches"`
}

const grepSnippetRadius = 28

// grepSnippet returns the text around a byte-offset match, clipped to
// grepSnippetRadius runes on each side (newlines collapsed to spaces).
func grepSnippet(text string, byteIdx, byteLen int) string {
	r := []rune(text)
	if byteIdx < 0 {
		byteIdx = 0
	}
	if byteIdx+byteLen > len(text) {
		byteLen = len(text) - byteIdx
	}
	before := len([]rune(text[:byteIdx]))
	matchRunes := len([]rune(text[byteIdx : byteIdx+byteLen]))
	lo := before - grepSnippetRadius
	if lo < 0 {
		lo = 0
	}
	hi := before + matchRunes + grepSnippetRadius
	if hi > len(r) {
		hi = len(r)
	}
	out := string(r[lo:hi])
	out = strings.ReplaceAll(out, "\n", " ")
	out = strings.ReplaceAll(out, "\r", " ")
	if lo > 0 {
		out = "…" + out
	}
	if hi < len(r) {
		out += "…"
	}
	return out
}

// Grep is a literal, case-insensitive-by-default search over the text of the
// document: scene fields, beat summaries, block text/intent and the entity
// sheets (characters, facts, flags, memories, states, relations, arcs). With
// Scene set, only that scene's scene/beat/block text is searched.
func Grep(doc *Document, opts GrepOptions) (*GrepResult, error) {
	if doc == nil {
		return nil, fmt.Errorf("nil document")
	}
	pattern := opts.Pattern
	if strings.TrimSpace(pattern) == "" {
		return nil, fmt.Errorf("pattern is required")
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = defaultGrepLimit
	}
	if limit > maxGrepLimit {
		limit = maxGrepLimit
	}
	sceneFilter := -1
	if opts.Scene != "" {
		for si := range doc.Scenes {
			if doc.Scenes[si].ID == opts.Scene {
				sceneFilter = si
				break
			}
			for bi := range doc.Scenes[si].Beats {
				if doc.Scenes[si].Beats[bi].ID == opts.Scene {
					sceneFilter = si
					break
				}
			}
			if sceneFilter >= 0 {
				break
			}
		}
		if sceneFilter < 0 {
			return nil, fmt.Errorf("scene %q not found", opts.Scene)
		}
	}
	if err := validateGrepWhat(opts.What); err != nil {
		return nil, err
	}
	what := strings.ToLower(strings.TrimSpace(opts.What))
	needle := pattern
	if !opts.CaseSensitive {
		needle = strings.ToLower(pattern)
	}
	res := &GrepResult{Pattern: pattern, Matches: []GrepMatch{}}
	add := func(m GrepMatch) {
		if len(res.Matches) < limit {
			res.Matches = append(res.Matches, m)
		}
		res.Total++
	}
	match := func(text string) (int, int, bool) {
		if text == "" {
			return 0, 0, false
		}
		hay := text
		if !opts.CaseSensitive {
			hay = strings.ToLower(text)
		}
		idx := strings.Index(hay, needle)
		if idx < 0 {
			return 0, 0, false
		}
		return idx, len(pattern), true
	}
	check := func(kind, field, text, scene, beat, block string) {
		if what != "" && kind != what {
			return
		}
		idx, ml, ok := match(text)
		if !ok {
			return
		}
		add(GrepMatch{Kind: kind, Field: field, Scene: scene, Beat: beat, Block: block, Snippet: grepSnippet(text, idx, ml)})
	}
	for si := range doc.Scenes {
		if sceneFilter >= 0 && si != sceneFilter {
			continue
		}
		sc := &doc.Scenes[si]
		for _, f := range []struct{ name, val string }{
			{"location", sc.Location}, {"storyTime", sc.StoryTime}, {"notes", sc.Notes},
			{"goal", sc.Goal}, {"conflict", sc.Conflict}, {"outcome", sc.Outcome}, {"valueShift", sc.ValueShift},
		} {
			check("scene", f.name, f.val, sc.ID, "", "")
		}
		for bi := range sc.Beats {
			b := &sc.Beats[bi]
			check("beat", "summary", b.Summary, sc.ID, b.ID, "")
			for ki := range b.Blocks {
				blk := &b.Blocks[ki]
				check("block", "text", blk.Text, sc.ID, b.ID, blk.ID)
				check("block", "intent", blk.Intent, sc.ID, b.ID, blk.ID)
			}
		}
	}
	if sceneFilter < 0 {
		for i := range doc.Characters {
			c := &doc.Characters[i]
			for _, f := range []struct{ name, val string }{
				{"name", c.Name}, {"goal", c.Goal}, {"voice", c.Voice}, {"notes", c.Notes},
				{"want", c.Want}, {"need", c.Need}, {"lie", c.Lie}, {"truth", c.Truth}, {"wound", c.Wound},
			} {
				check("character", f.name, f.val, "", "", "")
			}
		}
		for i := range doc.Facts {
			check("fact", "text", doc.Facts[i].Text, "", "", "")
		}
		for i := range doc.Flags {
			check("flag", "desc", doc.Flags[i].Desc, "", "", "")
		}
		for i := range doc.Memory {
			m := &doc.Memory[i]
			check("memory", "text", m.Text, "", "", "")
			check("memory", "distortion", m.Distortion, "", "", "")
			check("memory", "feeling", m.Feeling, "", "", "")
		}
		for i := range doc.States {
			st := &doc.States[i]
			check("state", "goal", st.Goal, "", "", "")
			check("state", "mask", st.Mask, "", "", "")
			check("state", "tension", st.Tension, "", "", "")
		}
		for i := range doc.Relations {
			r := &doc.Relations[i]
			check("relation", "kind", r.Kind, "", "", "")
			check("relation", "stance", r.Stance, "", "", "")
		}
		for i := range doc.Arcs {
			a := &doc.Arcs[i]
			for _, f := range []struct{ name, val string }{
				{"from", a.From}, {"to", a.To}, {"want", a.Want}, {"need", a.Need}, {"lie", a.Lie}, {"truth", a.Truth},
			} {
				check("arc", f.name, f.val, "", "", "")
			}
		}
	}
	res.Returned = len(res.Matches)
	res.Truncated = res.Total > res.Returned
	return res, nil
}

// ---------------------------------------------------------------------------

// RefItem is one usage of a target id.
type RefItem struct {
	Kind   string `json:"kind"`
	Scene  string `json:"scene,omitempty"`
	Beat   string `json:"beat,omitempty"`
	Block  string `json:"block,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// RefsResult lists where a target id is used (find-references).
type RefsResult struct {
	Target string         `json:"target"`
	Kind   string         `json:"kind"`
	Name   string         `json:"name,omitempty"`
	Counts map[string]int `json:"counts,omitempty"`
	Refs   []RefItem      `json:"refs"`
}

// BuildRefs resolves where a story id is used. Supported targets: character,
// fact, flag, beat, scene, block and arc.
func BuildRefs(doc *Document, id string) (*RefsResult, error) {
	if doc == nil {
		return nil, fmt.Errorf("nil document")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("id is required")
	}
	res := &RefsResult{Target: id, Refs: []RefItem{}}
	add := func(r RefItem) { res.Refs = append(res.Refs, r) }
	order := discourseOrder(doc)
	// anchoredRefs sorts ledger entries by discourse position (scene, beat)
	// rather than by their order in the ledger lists.
	type anchoredRef struct {
		pos [2]int
		ref RefItem
	}
	flushAnchored := func(items []anchoredRef) {
		sort.SliceStable(items, func(a, b int) bool { return posBefore(items[a].pos, items[b].pos) })
		for _, it := range items {
			add(it.ref)
		}
	}
	anchorPos := func(at string) [2]int {
		if pos, ok := anchorPosition(order, at); ok {
			return pos
		}
		return [2]int{1 << 30, 1 << 30}
	}

	hasChar := false
	var charName string
	for i := range doc.Characters {
		if doc.Characters[i].ID == id {
			hasChar = true
			charName = doc.Characters[i].Name
			break
		}
	}
	isFact := false
	for i := range doc.Facts {
		if doc.Facts[i].ID == id {
			isFact = true
			break
		}
	}
	isFlag := false
	for i := range doc.Flags {
		if doc.Flags[i].ID == id {
			isFlag = true
			break
		}
	}
	isScene, sceneIdx := false, -1
	for si := range doc.Scenes {
		if doc.Scenes[si].ID == id {
			isScene = true
			sceneIdx = si
			break
		}
	}
	isBeat, beatScene := false, -1
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			if doc.Scenes[si].Beats[bi].ID == id {
				isBeat = true
				beatScene = si
			}
		}
	}
	isBlock, blockScene, blockBeat := false, -1, -1
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			for ki := range doc.Scenes[si].Beats[bi].Blocks {
				if doc.Scenes[si].Beats[bi].Blocks[ki].ID == id {
					isBlock = true
					blockScene, blockBeat = si, bi
				}
			}
		}
	}
	isArc := false
	for i := range doc.Arcs {
		if doc.Arcs[i].ID == id {
			isArc = true
			break
		}
	}
	atPos := func(at string) (string, string) {
		scID, beatID := at, ""
		for si := range doc.Scenes {
			for bi := range doc.Scenes[si].Beats {
				if doc.Scenes[si].Beats[bi].ID == at {
					return doc.Scenes[si].ID, at
				}
			}
		}
		return scID, beatID
	}

	switch {
	case hasChar:
		res.Kind = "character"
		res.Name = charName
		for si := range doc.Scenes {
			sc := &doc.Scenes[si]
			if sc.POV == id {
				add(RefItem{Kind: "pov", Scene: sc.ID})
			}
			for _, c := range sc.Characters {
				if c == id {
					add(RefItem{Kind: "cast", Scene: sc.ID})
				}
			}
			for bi := range sc.Beats {
				b := &sc.Beats[bi]
				for _, c := range b.Characters {
					if c == id {
						add(RefItem{Kind: "beatCast", Scene: sc.ID, Beat: b.ID})
						break
					}
				}
				for ki := range b.Blocks {
					blk := &b.Blocks[ki]
					if blk.Kind == KindDialogue && blk.Character == id {
						add(RefItem{Kind: "dialogue", Scene: sc.ID, Beat: b.ID, Block: blk.ID, Detail: snippetOf(blk.Text)})
					}
				}
			}
		}
		var knowledgeRefs, stateRefs, memoryRefs, relationRefs []anchoredRef
		for i := range doc.Knowledge {
			k := &doc.Knowledge[i]
			if k.Character == id {
				sc, beat := atPos(k.At)
				d := k.Fact
				if k.Via != "" {
					d += " · " + k.Via
				}
				if k.Belief != "" {
					d += " · believes: " + k.Belief
				}
				knowledgeRefs = append(knowledgeRefs, anchoredRef{anchorPos(k.At), RefItem{Kind: "knowledge", Scene: sc, Beat: beat, Detail: d}})
			}
		}
		flushAnchored(knowledgeRefs)
		for i := range doc.States {
			st := &doc.States[i]
			if st.Character == id {
				sc, beat := atPos(st.At)
				stateRefs = append(stateRefs, anchoredRef{anchorPos(st.At), RefItem{Kind: "state", Scene: sc, Beat: beat, Detail: briefParts("goal="+st.Goal, "mask="+st.Mask, "tension="+st.Tension)}})
			}
		}
		flushAnchored(stateRefs)
		for i := range doc.Memory {
			m := &doc.Memory[i]
			if m.Character == id {
				sc, beat := atPos(m.At)
				memoryRefs = append(memoryRefs, anchoredRef{anchorPos(m.At), RefItem{Kind: "memory", Scene: sc, Beat: beat, Detail: snippetOf(m.Text)}})
			}
		}
		flushAnchored(memoryRefs)
		for i := range doc.Relations {
			r := &doc.Relations[i]
			if r.From == id || r.To == id {
				sc, beat := atPos(r.At)
				relationRefs = append(relationRefs, anchoredRef{anchorPos(r.At), RefItem{Kind: "relation", Scene: sc, Beat: beat, Detail: r.From + " → " + r.To + " " + briefParts(r.Kind, r.Stance)}})
			}
		}
		flushAnchored(relationRefs)
		for i := range doc.Arcs {
			a := &doc.Arcs[i]
			if a.Character == id {
				add(RefItem{Kind: "arc", Detail: a.ID + " (" + a.From + " → " + a.To + ")"})
			}
		}

	case isFact:
		res.Kind = "fact"
		var factKnows []anchoredRef
		for i := range doc.Knowledge {
			k := &doc.Knowledge[i]
			if k.Fact != id {
				continue
			}
			sc, beat := atPos(k.At)
			d := k.Character
			if k.Via != "" {
				d += " · " + k.Via
			}
			if k.Belief != "" {
				d += " · believes: " + k.Belief
			}
			factKnows = append(factKnows, anchoredRef{anchorPos(k.At), RefItem{Kind: "knowledge", Scene: sc, Beat: beat, Detail: d}})
		}
		flushAnchored(factKnows)
		for si := range doc.Scenes {
			for bi := range doc.Scenes[si].Beats {
				b := &doc.Scenes[si].Beats[bi]
				for ki := range b.Blocks {
					blk := &b.Blocks[ki]
					for _, f := range blk.Mentions {
						if f == id {
							add(RefItem{Kind: "mentions", Scene: doc.Scenes[si].ID, Beat: b.ID, Block: blk.ID, Detail: snippetOf(blk.Text)})
						}
					}
					for _, f := range blk.Reveals {
						if f == id {
							add(RefItem{Kind: "reveals", Scene: doc.Scenes[si].ID, Beat: b.ID, Block: blk.ID, Detail: snippetOf(blk.Text)})
						}
					}
				}
			}
		}

	case isFlag:
		res.Kind = "flag"
		for si := range doc.Scenes {
			for bi := range doc.Scenes[si].Beats {
				b := &doc.Scenes[si].Beats[bi]
				for _, f := range b.When {
					if f == id {
						add(RefItem{Kind: "when", Scene: doc.Scenes[si].ID, Beat: b.ID})
					}
				}
				for _, f := range b.Sets {
					if f == id {
						add(RefItem{Kind: "sets", Scene: doc.Scenes[si].ID, Beat: b.ID})
					}
				}
				for _, f := range b.Clears {
					if f == id {
						add(RefItem{Kind: "clears", Scene: doc.Scenes[si].ID, Beat: b.ID})
					}
				}
			}
		}

	case isBeat:
		res.Kind = "beat"
		sc := &doc.Scenes[beatScene]
		res.Name = sc.ID
		for si := range doc.Scenes {
			for bi := range doc.Scenes[si].Beats {
				b := &doc.Scenes[si].Beats[bi]
				if b.Payoff == id {
					add(RefItem{Kind: "payoffBy", Scene: doc.Scenes[si].ID, Beat: b.ID, Detail: b.Summary})
				}
			}
		}
		for i := range doc.Arcs {
			for _, tb := range doc.Arcs[i].Turns {
				if tb == id {
					add(RefItem{Kind: "arcTurn", Detail: doc.Arcs[i].ID + " (" + doc.Arcs[i].Character + ")"})
				}
			}
		}
		addAnchorsAt(doc, id, sc.ID, add)

	case isScene:
		res.Kind = "scene"
		addAnchorsAt(doc, doc.Scenes[sceneIdx].ID, doc.Scenes[sceneIdx].ID, add)

	case isBlock:
		res.Kind = "block"
		res.Name = doc.Scenes[blockScene].Beats[blockBeat].ID

	case isArc:
		res.Kind = "arc"

	default:
		return nil, fmt.Errorf("id %q not found in characters, facts, flags, beats, scenes, blocks or arcs", id)
	}
	res.Counts = map[string]int{}
	for _, r := range res.Refs {
		res.Counts[r.Kind]++
	}
	return res, nil
}

// addAnchorsAt lists the ledger entries anchored at a beat or scene id.
func addAnchorsAt(doc *Document, beatOrScene, sceneID string, add func(RefItem)) {
	match := func(at string) bool { return strings.TrimSpace(at) == beatOrScene }
	for i := range doc.Knowledge {
		k := &doc.Knowledge[i]
		if match(k.At) {
			add(RefItem{Kind: "knowledge", Scene: sceneID, Beat: beatIf(beatOrScene, sceneID), Detail: k.Character + " learns " + k.Fact})
		}
	}
	for i := range doc.Memory {
		m := &doc.Memory[i]
		if match(m.At) {
			add(RefItem{Kind: "memory", Scene: sceneID, Beat: beatIf(beatOrScene, sceneID), Detail: m.Character + ": " + snippetOf(m.Text)})
		}
	}
	for i := range doc.States {
		st := &doc.States[i]
		if match(st.At) {
			add(RefItem{Kind: "state", Scene: sceneID, Beat: beatIf(beatOrScene, sceneID), Detail: st.Character + " " + briefParts("goal="+st.Goal, "mask="+st.Mask, "tension="+st.Tension)})
		}
	}
	for i := range doc.Relations {
		r := &doc.Relations[i]
		if match(r.At) {
			add(RefItem{Kind: "relation", Scene: sceneID, Beat: beatIf(beatOrScene, sceneID), Detail: r.From + " → " + r.To + " " + briefParts(r.Kind, r.Stance)})
		}
	}
}

func beatIf(at, sceneID string) string {
	if at == sceneID {
		return ""
	}
	return at
}

func snippetOf(text string) string {
	s := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(text, "\n", " "), "\r", " "))
	r := []rune(s)
	if len(r) <= 40 {
		return s
	}
	return string(r[:40]) + "…"
}

func briefParts(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, strings.TrimSpace(p))
		}
	}
	return strings.Join(out, " · ")
}
