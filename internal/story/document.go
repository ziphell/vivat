// Package story implements script-source@1: the story document family rooted
// at the screenplay. One document is one episode/script:
//
//	scenes → beats → blocks
//
// with stable global ids. Blocks carry the surface form: prose (novel),
// action/dialogue/transition (script), shot (storyboard); one form is primary
// and the others are views/derivations of the same units. Edits go through
// atomic ops with a revision CAS (the TLML engineering pattern), and Check
// runs plot-level rules without any rendering host.
package story

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/pathx"
)

const (
	// SchemaVersion is the script-source document version.
	SchemaVersion = 1
	// DefaultSourceFile is the file inside a script directory (XML source).
	DefaultSourceFile = "script.xml"
	// MaxOpsPerApply bounds one atomic batch.
	MaxOpsPerApply = 100
)

// Primary forms (surface grammars) a document can be written in.
const (
	FormScript     = "script"
	FormNovel      = "novel"
	FormStoryboard = "storyboard"
)

// Block kinds. prose belongs to the novel form; action/dialogue/transition to
// the script form; shot to the storyboard form; note is shared.
const (
	KindProse      = "prose"
	KindAction     = "action"
	KindDialogue   = "dialogue"
	KindShot       = "shot"
	KindTransition = "transition"
	KindNote       = "note"
)

// Beat function roles (the plot vocabulary; unknown roles are warnings, not
// schema errors, so an author can extend the vocabulary per project).
const (
	RoleSetup        = "setup"
	RoleDevelop      = "develop"
	RoleObstacle     = "obstacle"     // what blocks the scene goal
	RoleComplication = "complication" // a new wrinkle that raises the stakes
	RoleDecision     = "decision"     // a character chooses and commits
	RoleTurn         = "turn"
	RoleReversal     = "reversal" // a turn that flips the scene's value
	RoleReveal       = "reveal"
	RolePayoff       = "payoff"
	RoleHook         = "hook"
	RoleCliffhanger  = "cliffhanger"
	RoleResolve      = "resolve"
)

// KnownRoleList lists the built-in beat roles in narrative order (for messages).
var KnownRoleList = []string{
	RoleSetup, RoleDevelop, RoleObstacle, RoleComplication, RoleDecision,
	RoleTurn, RoleReversal, RoleReveal, RolePayoff, RoleHook, RoleCliffhanger, RoleResolve,
}

// KnownRoles is the built-in beat role vocabulary.
var KnownRoles = map[string]bool{
	RoleSetup: true, RoleDevelop: true, RoleObstacle: true, RoleComplication: true,
	RoleDecision: true, RoleTurn: true, RoleReversal: true, RoleReveal: true,
	RolePayoff: true, RoleHook: true, RoleCliffhanger: true, RoleResolve: true,
}

// BlockKindValid reports whether kind is a known block kind.
func BlockKindValid(kind string) bool {
	switch kind {
	case KindProse, KindAction, KindDialogue, KindShot, KindTransition, KindNote:
		return true
	}
	return false
}

// FormValid reports whether form is a known primary form.
func FormValid(form string) bool {
	return form == FormScript || form == FormNovel || form == FormStoryboard
}

// Document is one script-source@1 document (index: script.xml, XML source).
// The optional
// Characters / Facts / Knowledge sections are the per-document knowledge
// ledger: truth facts plus what each character knows, when they learned it and
// what they (possibly wrongly) believe.
type Document struct {
	Version int    `json:"version"`
	Name    string `json:"name,omitempty"`
	Form    string `json:"form,omitempty"` // primary form: script (default) | novel | storyboard
	// Expression is the story's reason to exist — one sentence the author
	// says they must say (the first cause). Optional; recorded as script meta
	// so checks and later readers know what the form is serving.
	Expression string      `json:"expression,omitempty"`
	Revision   int         `json:"revision,omitempty"`
	Characters []Character `json:"characters,omitempty"`
	Facts      []Fact      `json:"facts,omitempty"`
	Flags      []Flag      `json:"flags,omitempty"`
	Knowledge  []Knowledge `json:"knowledge,omitempty"`
	Memory     []Memory    `json:"memory,omitempty"`
	States     []State     `json:"states,omitempty"`
	Arcs       []Arc       `json:"arcs,omitempty"`
	Relations  []Relation  `json:"relations,omitempty"`
	// Adaptation anchoring to an IP kernel (ip-source@1, DefaultKernelFile):
	// IP is the kernel path relative to this file ("" = sibling ip.xml when
	// present), Omits lists kernel event ids deliberately left out, Adds lists
	// adaptation-only additions (free labels, not canon).
	IP    string   `json:"ip,omitempty"`
	Omits []string `json:"omits,omitempty"`
	Adds  []string `json:"adds,omitempty"`
	// TargetSeconds is the episode pacing budget (0 = not set). Setting it
	// opts the document into the episode pacing rules (runtime budget, opening
	// hook, ending hook).
	TargetSeconds float64 `json:"targetSeconds,omitempty"`
	// Pacing coefficients for the runtime estimate (0 = default): DialogueCPS
	// chars/second for dialogue (default 4; slow short-drama speech with pauses), ActionCPS for action/prose (default
	// 8), SceneBaseSeconds added to every scene that has written content
	// (default 0), ShotSeconds for a shot without durationSec (default 2). Lower dialogueCps
	// (e.g. 3–3.5) when dialogue needs pauses and reactions.
	DialogueCPS      float64 `json:"dialogueCps,omitempty"`
	ActionCPS        float64 `json:"actionCps,omitempty"`
	SceneBaseSeconds float64 `json:"sceneBaseSeconds,omitempty"`
	ShotSeconds      float64 `json:"shotSeconds,omitempty"`
	Scenes           []Scene `json:"scenes"`
	// Carry is the continuity inherited from the earlier episodes of a series
	// (attached by LoadFile when the script is listed in a series.xml; never
	// serialized). Ledger lookups (knowledge, state, relations, memories,
	// audience) count carried entries as effective from the start of the episode.
	Carry *SeriesCarry `json:"-"`
	// KernelFacts are the facts of the IP kernel the document adapts
	// (ip-source@1): injected by LoadFile/CheckFile when the kernel has facts,
	// so a fact the kernel defines is usable (mentions, reveals, knowledge,
	// POV) without being re-declared locally. Kept in JSON so an Apply clone
	// keeps it; never written to script.xml.
	KernelFacts []Fact `json:"kernelFacts,omitempty"`
	// SeriesScope is the series-wide view attached by LoadFile/CheckFile when
	// the script belongs to a series: which kernel events the episodes cover or
	// omit, so kernel coverage is graded for the series, not one episode.
	SeriesScope *SeriesScope `json:"-"`
	// idSet caches allIDs for the duration of one Apply batch (never
	// serialized): the ops that mint ids keep it in sync, the ones that remove
	// entities drop it so ids can be reused like a fresh scan would allow.
	idSet map[string]bool
}

// effectiveFacts is the fact table the read paths (knowledge, POV, audience,
// leak scan) resolve against: the facts the document declares, then the IP
// kernel's facts, then the facts carried from earlier episodes of a series —
// matched by id, the earlier source wins.
func (d *Document) effectiveFacts() []Fact {
	n := len(d.Facts) + len(d.KernelFacts)
	if d.Carry != nil {
		n += len(d.Carry.Facts) + len(d.Carry.Knowledge)
	}
	out := make([]Fact, 0, n)
	seen := make(map[string]bool, n)
	add := func(id, text string, public bool) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, Fact{ID: id, Text: text, Public: public})
	}
	for i := range d.Facts {
		f := &d.Facts[i]
		add(f.ID, f.Text, f.Public)
	}
	for i := range d.KernelFacts {
		f := &d.KernelFacts[i]
		add(f.ID, f.Text, f.Public)
	}
	if d.Carry != nil {
		for i := range d.Carry.Facts {
			f := &d.Carry.Facts[i]
			add(f.ID, f.Text, f.Public)
		}
		for i := range d.Carry.Knowledge {
			ck := &d.Carry.Knowledge[i]
			add(ck.Fact, ck.FactText, false)
		}
	}
	return out
}

// attachKernelFacts injects the facts of the document's IP kernel (if any) so
// kernel-defined facts resolve without local declarations.
func attachKernelFacts(doc *Document, docPath string) {
	if doc == nil || strings.TrimSpace(docPath) == "" {
		return
	}
	k, _, err := LoadKernelFor(doc, docPath)
	if err != nil || k == nil || len(k.Facts) == 0 {
		return
	}
	doc.KernelFacts = append([]Fact(nil), k.Facts...)
}

// Character is one cast member's sheet (id = the id used by scene cast lists,
// pov and dialogue speakers).
type Character struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	Goal  string `json:"goal,omitempty"`
	Voice string `json:"voice,omitempty"`
	Notes string `json:"notes,omitempty"`
	// Character-core constants of an arc (unchanging spine): the want that
	// drives them, the need they resist, the lie they believe, the truth they
	// must accept and the wound behind it. All optional.
	Want  string `json:"want,omitempty"`
	Need  string `json:"need,omitempty"`
	Lie   string `json:"lie,omitempty"`
	Truth string `json:"truth,omitempty"`
	Wound string `json:"wound,omitempty"`
}

// State is one entry of a character's dynamic state ledger: goal / outward
// mask / inner tension from the scene or beat At onward (latest entry at or
// before a scene wins). State changes should have a cause in their scene
// (turn/reveal/payoff beat, flag change, knowledge or memory).
type State struct {
	Character string `json:"character"`
	At        string `json:"at"`
	Goal      string `json:"goal,omitempty"`
	Mask      string `json:"mask,omitempty"`
	Tension   string `json:"tension,omitempty"`
}

// Arc declares a character's growth arc: from a starting stance to an ending
// one, with want/need/lie/truth and the turning beats (Turns).
// Relation is one entry of a dynamic relationship ledger: From's kind/stance
// toward To from the scene/beat At onward (empty At = from the start). Latest
// entry at or before a scene wins per (From, To) pair.
type Relation struct {
	From   string `json:"from"`
	To     string `json:"to"`
	At     string `json:"at,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Stance string `json:"stance,omitempty"`
}

type Arc struct {
	ID        string   `json:"id"`
	Character string   `json:"character"`
	From      string   `json:"from"`
	To        string   `json:"to"`
	Want      string   `json:"want,omitempty"`
	Need      string   `json:"need,omitempty"`
	Lie       string   `json:"lie,omitempty"`
	Truth     string   `json:"truth,omitempty"`
	Turns     []string `json:"turns,omitempty"`
}

// Fact is one truth of the story world. Public facts are known to everyone
// from the start; other facts need knowledge entries to be known.
type Fact struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Public bool   `json:"public,omitempty"`
}

// Flag is one boolean world state used by the replay simulation. Initial=true
// means the flag is set before the story starts; beats set or clear it via
// Sets / Clears and require it via When.
type Flag struct {
	ID      string `json:"id"`
	Desc    string `json:"desc,omitempty"`
	Initial bool   `json:"initial,omitempty"`
}

// Knowledge records that a character knows a fact from a point in the
// discourse. At is a scene or beat id (empty = known before scene 1); a beat
// anchor applies from that beat onward and a scene anchor from the start of
// that scene (both inclusive). A character may have several entries for the
// same fact at different anchors (a belief revised later or corrected): the
// latest anchor at or before a point wins. Belief overrides what the character
// believes the fact to be (wrong beliefs are allowed).
type Knowledge struct {
	Character string `json:"character"`
	Fact      string `json:"fact"`
	At        string `json:"at,omitempty"`
	Via       string `json:"via,omitempty"` // witnessed | toldBy:<character> | inferred | read
	Belief    string `json:"belief,omitempty"`
}

// Memory is one authored episodic memory: what a character remembers from a
// scene or beat (At), in their own subjective version (Text; Distortion notes
// how it differs from what really happened), with an optional feeling, salience
// (0..1, default 0.5), kernel event id, and via (e.g. toldBy:<character> — a
// memory of something the character did not witness). Derived memories (beats
// where the character is present) are computed at read time and need no entry.
type Memory struct {
	Character  string  `json:"character"`
	At         string  `json:"at"`
	Text       string  `json:"text"`
	Feeling    string  `json:"feeling,omitempty"`
	Salience   float64 `json:"salience,omitempty"`
	Distortion string  `json:"distortion,omitempty"`
	Event      string  `json:"event,omitempty"`
	Via        string  `json:"via,omitempty"`
}

// Scene is one scene: heading, viewpoint, symbolic story time and present cast,
// plus the scene card — its dramatic spine: Goal (what the viewpoint wants
// here), Conflict (what blocks it), Outcome (what the scene turns to) and
// ValueShift (the value at stake flipping, e.g. "安全 → 危险").
type Scene struct {
	ID            string   `json:"id"`
	IntExt        string   `json:"intExt,omitempty"` // INT | EXT | INT/EXT
	Location      string   `json:"location,omitempty"`
	TimeOfDay     string   `json:"timeOfDay,omitempty"` // DAY | NIGHT | DAWN | DUSK | ...
	POV           string   `json:"pov,omitempty"`       // viewpoint character id
	StoryTime     string   `json:"storyTime,omitempty"` // symbolic story time (e.g. "三年前"), never seconds
	Characters    []string `json:"characters,omitempty"`
	Notes         string   `json:"notes,omitempty"`
	Goal          string   `json:"goal,omitempty"`
	Conflict      string   `json:"conflict,omitempty"`
	Outcome       string   `json:"outcome,omitempty"`
	ValueShift    string   `json:"valueShift,omitempty"`
	TargetSeconds float64  `json:"targetSeconds,omitempty"`
	Beats         []Beat   `json:"beats"`
}

// Beat is the pivot unit: a plot function inside a scene (summary for the
// outline view; blocks for the surface forms). Device/Payoff mark a narrative
// device instance such as a foreshadow with its payoff beat.
type Beat struct {
	ID      string   `json:"id"`
	Role    string   `json:"role,omitempty"`
	Summary string   `json:"summary,omitempty"`
	Device  string   `json:"device,omitempty"`
	Payoff  string   `json:"payoff,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	// Covers lists the IP kernel event ids this beat realizes (adaptation anchoring).
	Covers []string `json:"covers,omitempty"`
	// Characters lists who is present in this beat (optional). When set it is
	// the beat-level cast (presence for derived memories and cause attribution);
	// when empty, presence is derived from the scene POV, dialogue speakers and
	// witnesses of revealed facts.
	Characters []string `json:"characters,omitempty"`
	// World-state preconditions/effects for the replay simulation: When flags
	// must be set for the beat to fire; Clears are applied then Sets.
	When   []string `json:"when,omitempty"`
	Sets   []string `json:"sets,omitempty"`
	Clears []string `json:"clears,omitempty"`
	Blocks []Block  `json:"blocks"`
}

// Block is one typed unit of the surface forms. Mentions lists the fact ids
// the text touches (for the POV / speaker knowledge-leak check); Reveals lists
// the facts disclosed on the page in this block. Intent (dialogue only) is
// what the speaker is after with the line — the subtext / action, never
// spoken; it is metadata for writing and revision, not exported.
type Block struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"` // prose | action | dialogue | shot | transition | note
	Character     string   `json:"character,omitempty"`
	Parenthetical string   `json:"parenthetical,omitempty"`
	Intent        string   `json:"intent,omitempty"`
	Text          string   `json:"text,omitempty"`
	Mentions      []string `json:"mentions,omitempty"`
	Reveals       []string `json:"reveals,omitempty"`
	Shot          *Shot    `json:"shot,omitempty"`
}

// Shot is the storyboard payload: framing, camera movement, duration estimate
// and an optional reference to an asset or file. Duration is an estimate in
// seconds; it only becomes a real timeline time when projected to TLML.
type Shot struct {
	Framing  string  `json:"framing,omitempty"`
	Movement string  `json:"movement,omitempty"`
	Duration float64 `json:"durationSec,omitempty"`
	Ref      string  `json:"ref,omitempty"`
}

// New returns an empty script-source document at revision 0.
func New(name, form string) *Document {
	if !FormValid(form) {
		form = FormScript
	}
	return &Document{Version: SchemaVersion, Name: strings.TrimSpace(name), Form: form, Scenes: []Scene{}}
}

// FormOrDefault returns the primary form (script when unset).
func (d *Document) FormOrDefault() string {
	if d != nil && FormValid(d.Form) {
		return d.Form
	}
	return FormScript
}

// ResolveSource resolves a script argument: a directory holding script.xml
// or the script file itself. A non-existent path with a .xml suffix is a
// file; anything else is a directory.
func ResolveSource(arg string) (file string, dir string, err error) {
	arg = pathx.Normalize(strings.TrimSpace(arg))
	if arg == "" {
		return "", "", errors.New("script source path is required")
	}
	info, err := os.Stat(arg)
	if err == nil {
		if info.IsDir() {
			return filepath.Join(arg, DefaultSourceFile), arg, nil
		}
		return arg, filepath.Dir(arg), nil
	}
	if !os.IsNotExist(err) {
		return "", "", err
	}
	if strings.EqualFold(filepath.Ext(arg), ".xml") {
		return arg, filepath.Dir(arg), nil
	}
	return filepath.Join(arg, DefaultSourceFile), arg, nil
}

// ResolveCreatePath returns the file to write for `script create`.
func ResolveCreatePath(arg string) (string, error) {
	arg = pathx.Normalize(strings.TrimSpace(arg))
	if arg == "" {
		return "", errors.New("script path is required")
	}
	if info, err := os.Stat(arg); err == nil {
		if info.IsDir() {
			return filepath.Join(arg, DefaultSourceFile), nil
		}
		return arg, nil
	}
	if strings.EqualFold(filepath.Ext(arg), ".xml") {
		return arg, nil
	}
	return filepath.Join(arg, DefaultSourceFile), nil
}

// LoadFile reads and validates a script-source XML file.
func LoadFile(file string) (*Document, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	doc, err := ParseDocumentXML(raw)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	// The IP kernel's facts are usable without local re-declaration.
	attachKernelFacts(doc, file)
	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	// Attach the series carry when this script is listed in a series.xml
	// (best effort: a series problem never blocks reading the script).
	if carry, cerr := SeriesCarryForFile(file); cerr == nil {
		doc.Carry = carry
	}
	if doc.Carry != nil {
		doc.SeriesScope = SeriesScopeForFile(file)
	}
	return doc, nil
}

// Marshal returns the canonical XML source bytes.
func (d *Document) Marshal() ([]byte, error) {
	d.normalize()
	return []byte(PrintXML(d)), nil
}

// SaveFile writes the document as canonical XML, creating parent directories.
func SaveFile(file string, doc *Document) error {
	raw, err := doc.Marshal()
	if err != nil {
		return err
	}
	if dir := filepath.Dir(file); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	perm := os.FileMode(0o644)
	if info, err := os.Stat(file); err == nil {
		perm = info.Mode().Perm()
	}
	return os.WriteFile(file, raw, perm)
}

func (d *Document) normalize() {
	if d.Version == 0 {
		d.Version = SchemaVersion
	}
	if d.Form == "" {
		d.Form = FormScript
	}
	if d.Scenes == nil {
		d.Scenes = []Scene{}
	}
	for si := range d.Scenes {
		if d.Scenes[si].Beats == nil {
			d.Scenes[si].Beats = []Beat{}
		}
		for bi := range d.Scenes[si].Beats {
			if d.Scenes[si].Beats[bi].Blocks == nil {
				d.Scenes[si].Beats[bi].Blocks = []Block{}
			}
		}
	}
}

// Validate checks the structural invariants of the document: known version and
// form, globally unique non-empty ids, known block kinds, dialogue speakers
// and shot payloads.
func (d *Document) Validate() error {
	if d == nil {
		return errors.New("nil document")
	}
	if d.Version != SchemaVersion {
		return fmt.Errorf("unsupported script-source version %d (want %d)", d.Version, SchemaVersion)
	}
	if d.Form != "" && !FormValid(d.Form) {
		return fmt.Errorf("unknown form %q (want script|novel|storyboard)", d.Form)
	}
	if d.TargetSeconds < 0 {
		return fmt.Errorf("targetSeconds must be >= 0 (got %g)", d.TargetSeconds)
	}
	for _, f := range []struct {
		name string
		val  float64
	}{
		{"dialogueCps", d.DialogueCPS}, {"actionCps", d.ActionCPS},
		{"sceneBaseSeconds", d.SceneBaseSeconds}, {"shotSeconds", d.ShotSeconds},
	} {
		if f.val < 0 {
			return fmt.Errorf("%s must be >= 0 (got %g)", f.name, f.val)
		}
	}
	seen := map[string]string{}
	claim := func(id, kind string) error {
		id = strings.TrimSpace(id)
		if id == "" {
			return fmt.Errorf("%s: id is required", kind)
		}
		if prev, ok := seen[id]; ok {
			return fmt.Errorf("duplicate id %q (%s and %s)", id, prev, kind)
		}
		seen[id] = kind
		return nil
	}
	charIDs := map[string]bool{}
	for i := range d.Characters {
		c := &d.Characters[i]
		c.ID = strings.TrimSpace(c.ID)
		if c.ID == "" {
			return fmt.Errorf("character %d: id is required", i+1)
		}
		if charIDs[c.ID] {
			return fmt.Errorf("duplicate character id %q", c.ID)
		}
		charIDs[c.ID] = true
	}
	factIDs := map[string]bool{}
	for i := range d.Facts {
		f := &d.Facts[i]
		f.ID = strings.TrimSpace(f.ID)
		if f.ID == "" {
			return fmt.Errorf("fact %d: id is required", i+1)
		}
		if factIDs[f.ID] {
			return fmt.Errorf("duplicate fact id %q", f.ID)
		}
		factIDs[f.ID] = true
	}
	// Facts inherited from the IP kernel (KernelFacts) are valid references too.
	for i := range d.KernelFacts {
		if id := strings.TrimSpace(d.KernelFacts[i].ID); id != "" {
			factIDs[id] = true
		}
	}
	flagIDs := map[string]bool{}
	for i := range d.Flags {
		f := &d.Flags[i]
		f.ID = strings.TrimSpace(f.ID)
		if f.ID == "" {
			return fmt.Errorf("flag %d: id is required", i+1)
		}
		if flagIDs[f.ID] {
			return fmt.Errorf("duplicate flag id %q", f.ID)
		}
		flagIDs[f.ID] = true
	}
	beatIDs := map[string]bool{}
	sceneIDs := map[string]bool{}
	for si := range d.Scenes {
		sceneIDs[strings.TrimSpace(d.Scenes[si].ID)] = true
		for bi := range d.Scenes[si].Beats {
			beatIDs[d.Scenes[si].Beats[bi].ID] = true
		}
	}
	for si := range d.Scenes {
		sc := &d.Scenes[si]
		if err := claim(sc.ID, "scene"); err != nil {
			return err
		}
		if sc.TargetSeconds < 0 {
			return fmt.Errorf("scene %s: targetSeconds must be >= 0 (got %g)", sc.ID, sc.TargetSeconds)
		}
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			if err := claim(beat.ID, "beat"); err != nil {
				return err
			}
			for _, ref := range beat.When {
				if !flagIDs[ref] {
					return fmt.Errorf("beat %s: when references unknown flag %q", beat.ID, ref)
				}
			}
			for _, ref := range beat.Sets {
				if !flagIDs[ref] {
					return fmt.Errorf("beat %s: sets references unknown flag %q", beat.ID, ref)
				}
			}
			for _, ref := range beat.Clears {
				if !flagIDs[ref] {
					return fmt.Errorf("beat %s: clears references unknown flag %q", beat.ID, ref)
				}
			}
			for _, cid := range beat.Characters {
				if len(d.Characters) > 0 && !charIDs[cid] {
					return fmt.Errorf("beat %s: characters references unknown character %q", beat.ID, cid)
				}
			}
			for ki := range beat.Blocks {
				blk := &beat.Blocks[ki]
				if err := claim(blk.ID, "block"); err != nil {
					return err
				}
				if !BlockKindValid(blk.Kind) {
					return fmt.Errorf("block %s: unknown kind %q (want prose|action|dialogue|shot|transition|note)", blk.ID, blk.Kind)
				}
				if blk.Kind == KindDialogue && strings.TrimSpace(blk.Character) == "" {
					return fmt.Errorf("block %s: dialogue requires character", blk.ID)
				}
				if blk.Kind == KindShot && blk.Shot == nil {
					return fmt.Errorf("block %s: shot block requires shot fields", blk.ID)
				}
				if blk.Kind != KindShot && blk.Shot != nil {
					return fmt.Errorf("block %s: shot fields only apply to kind=shot", blk.ID)
				}
				if strings.TrimSpace(blk.Intent) != "" && blk.Kind != KindDialogue {
					return fmt.Errorf("block %s: intent only applies to kind=dialogue", blk.ID)
				}
				for _, fid := range blk.Mentions {
					if !factIDs[fid] {
						return fmt.Errorf("block %s: mentions unknown fact %q", blk.ID, fid)
					}
				}
				for _, fid := range blk.Reveals {
					if !factIDs[fid] {
						return fmt.Errorf("block %s: reveals unknown fact %q", blk.ID, fid)
					}
				}
			}
		}
	}
	pairs := map[string]bool{}
	for i := range d.Knowledge {
		k := &d.Knowledge[i]
		k.Character = strings.TrimSpace(k.Character)
		k.Fact = strings.TrimSpace(k.Fact)
		k.At = strings.TrimSpace(k.At)
		if k.Character == "" {
			return fmt.Errorf("knowledge %d: character is required", i+1)
		}
		if k.Fact == "" {
			return fmt.Errorf("knowledge %d: fact is required", i+1)
		}
		if len(d.Characters) > 0 && !charIDs[k.Character] {
			return fmt.Errorf("knowledge %d: unknown character %q", i+1, k.Character)
		}
		if !factIDs[k.Fact] {
			return fmt.Errorf("knowledge %d: unknown fact %q", i+1, k.Fact)
		}
		if k.At != "" && !sceneIDs[k.At] && !beatIDs[k.At] {
			return fmt.Errorf("knowledge %d: at %q is not a scene or beat id", i+1, k.At)
		}
		pair := k.Character + "\x00" + k.Fact + "\x00" + k.At
		if pairs[pair] {
			if k.At == "" {
				return fmt.Errorf("duplicate knowledge for character %q / fact %q (at start)", k.Character, k.Fact)
			}
			return fmt.Errorf("duplicate knowledge for character %q / fact %q at %q", k.Character, k.Fact, k.At)
		}
		pairs[pair] = true
	}
	memPairs := map[string]bool{}
	for i := range d.Memory {
		m := &d.Memory[i]
		m.Character = strings.TrimSpace(m.Character)
		m.At = strings.TrimSpace(m.At)
		m.Text = strings.TrimSpace(m.Text)
		if m.Character == "" {
			return fmt.Errorf("memory %d: character is required", i+1)
		}
		if m.At == "" {
			return fmt.Errorf("memory %d: at (scene or beat id) is required", i+1)
		}
		if m.Text == "" {
			return fmt.Errorf("memory %d: text is required", i+1)
		}
		if len(d.Characters) > 0 && !charIDs[m.Character] {
			return fmt.Errorf("memory %d: unknown character %q", i+1, m.Character)
		}
		if !sceneIDs[m.At] && !beatIDs[m.At] {
			return fmt.Errorf("memory %d: at %q is not a scene or beat id", i+1, m.At)
		}
		if m.Salience < 0 || m.Salience > 1 {
			return fmt.Errorf("memory %d: salience must be between 0 and 1 (got %g)", i+1, m.Salience)
		}
		pair := m.Character + "\x00" + m.At
		if memPairs[pair] {
			return fmt.Errorf("duplicate memory for character %q at %q", m.Character, m.At)
		}
		memPairs[pair] = true
	}
	statePairs := map[string]bool{}
	for i := range d.States {
		st := &d.States[i]
		st.Character = strings.TrimSpace(st.Character)
		st.At = strings.TrimSpace(st.At)
		if st.Character == "" {
			return fmt.Errorf("state %d: character is required", i+1)
		}
		if st.At == "" {
			return fmt.Errorf("state %d: at (scene or beat id) is required", i+1)
		}
		if len(d.Characters) > 0 && !charIDs[st.Character] {
			return fmt.Errorf("state %d: unknown character %q", i+1, st.Character)
		}
		if !sceneIDs[st.At] && !beatIDs[st.At] {
			return fmt.Errorf("state %d: at %q is not a scene or beat id", i+1, st.At)
		}
		pair := st.Character + "\x00" + st.At
		if statePairs[pair] {
			return fmt.Errorf("duplicate state for character %q at %q", st.Character, st.At)
		}
		statePairs[pair] = true
	}
	arcIDs := map[string]bool{}
	for i := range d.Arcs {
		a := &d.Arcs[i]
		a.ID = strings.TrimSpace(a.ID)
		a.Character = strings.TrimSpace(a.Character)
		if a.ID == "" {
			return fmt.Errorf("arc %d: id is required", i+1)
		}
		if arcIDs[a.ID] {
			return fmt.Errorf("duplicate arc id %q", a.ID)
		}
		arcIDs[a.ID] = true
		if a.Character == "" {
			return fmt.Errorf("arc %s: character is required", a.ID)
		}
		if len(d.Characters) > 0 && !charIDs[a.Character] {
			return fmt.Errorf("arc %s: unknown character %q", a.ID, a.Character)
		}
		if strings.TrimSpace(a.From) == "" || strings.TrimSpace(a.To) == "" {
			return fmt.Errorf("arc %s: from and to are required", a.ID)
		}
		for _, tb := range a.Turns {
			if !beatIDs[tb] {
				return fmt.Errorf("arc %s: turns references unknown beat %q", a.ID, tb)
			}
		}
	}
	relKeys := map[string]bool{}
	for i := range d.Relations {
		r := &d.Relations[i]
		r.From = strings.TrimSpace(r.From)
		r.To = strings.TrimSpace(r.To)
		r.At = strings.TrimSpace(r.At)
		if r.From == "" || r.To == "" {
			return fmt.Errorf("relation %d: from and to are required", i+1)
		}
		if r.From == r.To {
			return fmt.Errorf("relation %d: a character cannot relate to themselves", i+1)
		}
		if len(d.Characters) > 0 && (!charIDs[r.From] || !charIDs[r.To]) {
			return fmt.Errorf("relation %d: unknown character (%q → %q)", i+1, r.From, r.To)
		}
		if r.At != "" && !sceneIDs[r.At] && !beatIDs[r.At] {
			return fmt.Errorf("relation %d: at %q is not a scene or beat id", i+1, r.At)
		}
		key := r.From + "\x00" + r.To + "\x00" + r.At
		if relKeys[key] {
			return fmt.Errorf("duplicate relation %s → %s at %q", r.From, r.To, r.At)
		}
		relKeys[key] = true
	}
	return nil
}

// Counts is the document size summary.
type Counts struct {
	Characters int `json:"characters"`
	Facts      int `json:"facts"`
	Flags      int `json:"flags"`
	Memory     int `json:"memory"`
	States     int `json:"states"`
	Arcs       int `json:"arcs"`
	Relations  int `json:"relations"`
	Scenes     int `json:"scenes"`
	Beats      int `json:"beats"`
	Blocks     int `json:"blocks"`
	Shots      int `json:"shots"`
}

// Counts walks the document once.
func (d *Document) Counts() Counts {
	c := Counts{Characters: len(d.Characters), Facts: len(d.Facts), Flags: len(d.Flags), Memory: len(d.Memory), States: len(d.States), Arcs: len(d.Arcs), Relations: len(d.Relations), Scenes: len(d.Scenes)}
	for si := range d.Scenes {
		for bi := range d.Scenes[si].Beats {
			c.Beats++
			for ki := range d.Scenes[si].Beats[bi].Blocks {
				c.Blocks++
				if d.Scenes[si].Beats[bi].Blocks[ki].Kind == KindShot {
					c.Shots++
				}
			}
		}
	}
	return c
}
