package story

import (
	"fmt"
	"sort"
	"strings"
)

// OpField is one field accepted by an atomic op, as published by the
// machine-readable schema (`vivat story schema --json`).
type OpField struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"` // string | string[] | number | integer | boolean
	Required    bool     `json:"required"`
	Enum        []string `json:"enum,omitempty"`
	Description string   `json:"description,omitempty"`
}

// OpDef is one atomic op: its name, a one-line summary and its fields.
type OpDef struct {
	Name    string    `json:"name"`
	Summary string    `json:"summary"`
	Fields  []OpField `json:"fields"`
	Notes   string    `json:"notes,omitempty"`
}

// OpSchema is the complete op vocabulary of one document kind.
type OpSchema struct {
	Set         string  `json:"set"`      // script | shots | kernel | series
	Document    string  `json:"document"` // script-source@1, shots-source@1, ...
	Description string  `json:"description,omitempty"`
	DocPointer  string  `json:"docPointer,omitempty"`
	Ops         []OpDef `json:"ops"`
}

// ---- field helpers ----

func sf(name string) OpField  { return OpField{Name: name, Type: "string"} }
func sfl(name string) OpField { return OpField{Name: name, Type: "string[]"} }
func nf(name string) OpField  { return OpField{Name: name, Type: "number"} }
func inf(name string) OpField { return OpField{Name: name, Type: "integer"} }
func bf(name string) OpField  { return OpField{Name: name, Type: "boolean"} }

func desc(f OpField, text string) OpField {
	f.Description = text
	return f
}

func req(f OpField) OpField {
	f.Required = true
	return f
}

func enum(f OpField, vals ...string) OpField {
	f.Enum = append([]string(nil), vals...)
	return f
}

// ---- shared field sets ----

func sceneCardFields() []OpField {
	return []OpField{
		desc(sf("goal"), "scene goal (what the POV is after)"),
		desc(sf("conflict"), "what blocks the goal"),
		desc(sf("outcome"), "how the scene resolves"),
		desc(sf("valueShift"), "the value at stake flipping"),
	}
}

func sceneSettingFields() []OpField {
	return []OpField{
		sf("intExt"), sf("location"), sf("timeOfDay"),
		desc(sf("pov"), "POV character id"),
		desc(sf("storyTime"), "symbolic story time (never seconds)"),
		sf("notes"),
	}
}

func characterCoreFields() []OpField {
	return []OpField{
		sf("goal"), sf("voice"), sf("notes"),
		desc(sf("want"), "core constant: what the character consciously wants (in character-driven work it stands on its own, not just serves the theme)"),
		desc(sf("need"), "core constant: what the character actually needs"),
		desc(sf("lie"), "core constant: the lie the character believes"),
		desc(sf("truth"), "core constant: the truth that replaces the lie"),
		desc(sf("wound"), "core constant: the wound behind the lie"),
	}
}

func shotBlockFields() []OpField {
	return []OpField{
		desc(sf("framing"), "shot kind: e.g. 特写 / 全景 (kind=shot only)"),
		desc(sf("movement"), "camera movement (kind=shot only)"),
		desc(nf("durationSec"), "estimated seconds (kind=shot only)"),
		desc(sf("ref"), "asset or file reference for the shot (kind=shot only)"),
	}
}

func beatFieldNames() []OpField {
	return []OpField{
		desc(enum(sf("role"), KnownRoleList...), "beat function role"),
		sf("summary"),
		desc(sf("device"), "narrative device id (e.g. foreshadow, hook)"),
		desc(sf("payoff"), "beat id paid off by this beat — written on the earlier setup/foreshadow beat and pointing forward to the later payoff beat"),
		sfl("tags"),
		desc(sfl("covers"), "kernel event ids this beat adapts"),
		desc(sfl("characters"), "beat-level cast (overrides scene cast for presence)"),
		desc(sfl("when"), "flag ids required true before this beat"),
		desc(sfl("sets"), "flag ids set true by this beat"),
		desc(sfl("clears"), "flag ids set false by this beat"),
	}
}

// ---- script-source@1 ----

// ScriptOpSchema returns the op vocabulary of script-source@1 (story apply).
func ScriptOpSchema() OpSchema {
	return OpSchema{
		Set:         "script",
		Document:    "script-source@1",
		Description: "Story/script document (script.xml): scenes → beats → blocks plus characters, facts, knowledge, flags, memory, states, arcs and relations.",
		DocPointer:  "vivat skill show story-writing",
		Ops: []OpDef{
			{Name: "set_meta", Summary: "update document metadata", Fields: []OpField{
				sf("name"),
				desc(enum(sf("form"), FormScript, FormNovel, FormStoryboard), "primary form"),
				desc(sf("expression"), "the story's reason to exist — one sentence the author must say (expression → form → material)"),
				desc(sf("ip"), "path of the IP kernel (ip.xml)"),
				desc(sfl("omits"), "kernel event ids deliberately omitted"),
				desc(sfl("adds"), "kernel event ids added by this adaptation"),
				desc(nf("targetSeconds"), "episode pacing target in seconds (0 clears)"),
				desc(nf("dialogueCps"), "dialogue pacing chars/second (default 4; lower to 3–3.5 for pauses/reactions)"),
				desc(nf("actionCps"), "action/prose chars/second (default 8)"),
				desc(nf("sceneBaseSeconds"), "base seconds added to every scene with content (default 0)"),
				desc(nf("shotSeconds"), "default seconds for a shot without durationSec (default 2)"),
			}},
			{Name: "add_scene", Summary: "add a scene", Fields: append(append([]OpField{
				sf("id"),
			}, sceneSettingFields()...), append(sceneCardFields(), desc(nf("targetSeconds"), "scene pacing target in seconds"),
				desc(sfl("characters"), "scene cast (character ids)"),
				desc(sf("after"), "insert after this scene id"),
				desc(inf("index"), "insert at this 0-based index"))...)},
			{Name: "update_scene", Summary: "update scene fields (explicit \"\" clears)", Fields: append(append([]OpField{
				req(sf("scene")),
			}, sceneSettingFields()...), append(sceneCardFields(), nf("targetSeconds"), sfl("characters"))...)},
			{Name: "move_scene", Summary: "reorder a scene in place", Notes: "give after or index, not both", Fields: []OpField{
				req(sf("scene")), desc(sf("after"), "place after this scene id"), desc(inf("index"), "place at this 0-based index"),
			}},
			{Name: "remove_scene", Summary: "remove a scene (and its beats/blocks)", Fields: []OpField{req(sf("scene"))}},

			{Name: "add_beat", Summary: "add a beat to a scene", Fields: append(append([]OpField{
				req(sf("scene")), sf("id"),
			}, beatFieldNames()...), desc(sf("after"), "insert after this beat id"), desc(inf("index"), "insert at this 0-based index"))},
			{Name: "update_beat", Summary: "update beat fields", Fields: append([]OpField{req(sf("beat"))}, beatFieldNames()...)},
			{Name: "move_beat", Summary: "reorder a beat, or move it to another scene", Notes: "give after or index, not both", Fields: []OpField{
				req(sf("beat")), desc(sf("scene"), "target scene id (default: same scene)"),
				desc(sf("after"), "place after this beat id"), desc(inf("index"), "place at this 0-based index"),
			}},
			{Name: "remove_beat", Summary: "remove a beat (and its blocks)", Fields: []OpField{req(sf("beat"))}},

			{Name: "add_block", Summary: "add a typed block to a beat", Fields: append(append([]OpField{
				req(sf("beat")),
				req(enum(sf("kind"), KindProse, KindAction, KindDialogue, KindShot, KindTransition, KindNote)),
				sf("id"),
				desc(sf("character"), "speaker character id (kind=dialogue)"),
				sf("parenthetical"),
				sf("text"),
				desc(sf("intent"), "what the speaker is after with the line (kind=dialogue only)"),
				desc(sfl("mentions"), "fact ids mentioned in this block"),
				desc(sfl("reveals"), "fact ids revealed to the audience by this block"),
			}, shotBlockFields()...), desc(sf("after"), "insert after this block id"), desc(inf("index"), "insert at this 0-based index"))},
			{Name: "update_block", Summary: "update block fields (explicit \"\" / [] clears)", Fields: append([]OpField{
				req(sf("block")),
				enum(sf("kind"), KindProse, KindAction, KindDialogue, KindShot, KindTransition, KindNote),
				desc(sf("character"), "speaker character id (kind=dialogue)"),
				sf("parenthetical"), sf("text"),
				desc(sf("intent"), "what the speaker is after with the line (kind=dialogue only)"),
				sfl("mentions"), sfl("reveals"),
			}, shotBlockFields()...)},
			{Name: "move_block", Summary: "reorder a block, or move it to another beat", Notes: "give after or index, not both", Fields: []OpField{
				req(sf("block")), desc(sf("beat"), "target beat id (default: same beat)"),
				desc(sf("after"), "place after this block id"), desc(inf("index"), "place at this 0-based index"),
			}},
			{Name: "remove_block", Summary: "remove a block", Fields: []OpField{req(sf("block"))}},

			{Name: "add_character", Summary: "add a character to the cast", Fields: append([]OpField{
				sf("id"),
				desc(sf("name"), "character name — in grounded/realist work it carries family, class and era; in fable/allegory a symbolic name can be intentional"),
			}, characterCoreFields()...)},
			{Name: "update_character", Summary: "update character fields", Fields: append([]OpField{req(sf("character")), sf("name")}, characterCoreFields()...)},
			{Name: "remove_character", Summary: "remove a character (must not be referenced)", Fields: []OpField{req(sf("character"))}},

			{Name: "add_fact", Summary: "add a truth fact", Fields: []OpField{
				sf("id"), req(sf("text")),
				desc(bf("public"), "true when the fact is common knowledge from the start"),
			}},
			{Name: "update_fact", Summary: "update a fact", Fields: []OpField{req(sf("fact")), sf("text"), bf("public")}},
			{Name: "remove_fact", Summary: "remove a fact (must not be referenced)", Fields: []OpField{req(sf("fact"))}},

			{Name: "add_knowledge", Summary: "record that a character knows a fact", Fields: []OpField{
				req(sf("character")), req(sf("fact")),
				desc(sf("at"), "scene or beat id where the knowledge starts (omit = from the start)"),
				desc(sf("via"), "how they learned it"), desc(sf("belief"), "what they believe (may be wrong)"),
			}},
			{Name: "update_knowledge", Summary: "update via/belief of a knowledge entry", Fields: []OpField{
				req(sf("character")), req(sf("fact")),
				desc(sf("at"), "anchor (needed when the character has several entries for the fact)"),
				sf("via"), sf("belief"),
			}},
			{Name: "remove_knowledge", Summary: "remove a knowledge entry", Fields: []OpField{
				req(sf("character")), req(sf("fact")), desc(sf("at"), "anchor (needed when the character has several entries for the fact)"),
			}},

			{Name: "add_flag", Summary: "add a world flag", Fields: []OpField{
				sf("id"), sf("desc"), desc(bf("initial"), "initial value (default false)"),
			}},
			{Name: "update_flag", Summary: "update a flag", Fields: []OpField{req(sf("flag")), sf("desc"), bf("initial")}},
			{Name: "remove_flag", Summary: "remove a flag (must not be referenced by a beat)", Fields: []OpField{req(sf("flag"))}},

			{Name: "add_memory", Summary: "add a character's subjective memory", Fields: []OpField{
				req(sf("character")), req(sf("at")), req(sf("text")),
				sf("feeling"), desc(sf("distortion"), "how the memory is distorted in their own version"),
				desc(sf("event"), "beat/event id the memory is about"), desc(sf("via"), "how they learned/remember it"),
				desc(nf("salience"), "0..1 importance"),
			}},
			{Name: "update_memory", Summary: "update a memory entry", Fields: []OpField{
				req(sf("character")), req(sf("at")), sf("text"),
				sf("feeling"), sf("distortion"), sf("event"), sf("via"), nf("salience"),
			}},
			{Name: "remove_memory", Summary: "remove a memory entry", Fields: []OpField{req(sf("character")), req(sf("at"))}},

			{Name: "add_state", Summary: "add a character's dynamic state at a scene/beat", Notes: "needs at least one of goal, mask, tension", Fields: []OpField{
				req(sf("character")), req(sf("at")),
				desc(sf("goal"), "state goal"), desc(sf("mask"), "what they show"), desc(sf("tension"), "inner tension"),
			}},
			{Name: "update_state", Summary: "update a character state", Fields: []OpField{
				req(sf("character")), req(sf("at")), sf("goal"), sf("mask"), sf("tension"),
			}},
			{Name: "remove_state", Summary: "remove a character state", Fields: []OpField{req(sf("character")), req(sf("at"))}},

			{Name: "add_arc", Summary: "add a character growth arc", Fields: []OpField{
				sf("id"), req(sf("character")), req(sf("from")), req(sf("to")),
				sf("want"), sf("need"), sf("lie"), sf("truth"),
				desc(sfl("turns"), "beat ids that turn the arc"),
			}},
			{Name: "update_arc", Summary: "update an arc", Fields: []OpField{
				req(sf("arc")), sf("character"), sf("from"), sf("to"),
				sf("want"), sf("need"), sf("lie"), sf("truth"), sfl("turns"),
			}},
			{Name: "remove_arc", Summary: "remove an arc", Fields: []OpField{req(sf("arc"))}},

			{Name: "add_relation", Summary: "add a relation between two characters", Notes: "needs kind or stance", Fields: []OpField{
				req(sf("from")), req(sf("to")),
				desc(sf("at"), "scene or beat id where the relation starts (omit = from the start)"),
				sf("kind"), sf("stance"),
			}},
			{Name: "update_relation", Summary: "update a relation", Fields: []OpField{
				req(sf("from")), req(sf("to")), desc(sf("at"), "anchor"), sf("kind"), sf("stance"),
			}},
			{Name: "remove_relation", Summary: "remove a relation", Fields: []OpField{
				req(sf("from")), req(sf("to")), desc(sf("at"), "anchor"),
			}},
		},
	}
}

// ---- shots-source@1 ----

// ShotsOpSchema returns the op vocabulary of shots-source@1 (story shots apply).
func ShotsOpSchema() OpSchema {
	shotEntryFields := func() []OpField {
		return []OpField{
			desc(sf("selected"), "selected take (asset ref or job id)"),
			bf("approved"),
			desc(sf("prompt"), "override the derived generation prompt"),
			desc(sfl("refs"), "reference assets/files (override)"),
			sf("provider"), sf("model"),
			desc(nf("durationSec"), "override duration in seconds"),
			sf("note"),
		}
	}
	return OpSchema{
		Set:         "shots",
		Document:    "shots-source@1",
		Description: "Shot production ledger (shots.xml beside script.xml): decisions only — selected/approved takes, requirement overrides, explicit takes, style anchors.",
		DocPointer:  "vivat skill show story-writing",
		Ops: []OpDef{
			{Name: "set_meta", Summary: "update ledger metadata", Fields: []OpField{
				sf("name"),
				desc(sf("stylePrompt"), "episode style prompt"),
				desc(sfl("styleRefs"), "episode style reference assets/files"),
				sf("provider"), sf("model"),
			}},
			{Name: "add_shot", Summary: "add a ledger entry for a shot block", Fields: append([]OpField{
				desc(req(sf("block")), "shot block id in script.xml"),
			}, shotEntryFields()...)},
			{Name: "update_shot", Summary: "update a shot entry (explicit \"\" / [] / 0 clears)", Fields: append([]OpField{
				req(sf("block")),
			}, shotEntryFields()...)},
			{Name: "remove_shot", Summary: "remove a shot entry", Fields: []OpField{req(sf("block"))}},
			{Name: "add_take", Summary: "attach media to a shot (asset or job)", Notes: "give exactly one of asset or job; creates the shot entry when missing", Fields: []OpField{
				req(sf("block")),
				desc(sf("asset"), "asset ref (mutually exclusive with job)"),
				desc(sf("job"), "generation job id (mutually exclusive with asset)"),
				desc(sf("requirement"), "requirement fingerprint to record for a job take (default: current)"),
				sf("note"),
			}},
			{Name: "remove_take", Summary: "detach a take from a shot", Notes: "give asset or job", Fields: []OpField{
				req(sf("block")), sf("asset"), sf("job"),
			}},
		},
	}
}

// ---- ip-source@1 ----

// KernelOpSchema returns the op vocabulary of ip-source@1 (story kernel apply).
func KernelOpSchema() OpSchema {
	return OpSchema{
		Set:         "kernel",
		Document:    "ip-source@1",
		Description: "IP kernel (ip.xml): medium-agnostic canon shared by adaptations — characters, facts, canon events.",
		DocPointer:  "vivat skill show story-writing",
		Ops: []OpDef{
			{Name: "set_meta", Summary: "update kernel metadata", Fields: []OpField{sf("name")}},
			{Name: "add_character", Summary: "add a character to canon", Fields: []OpField{sf("id"), sf("name"), sf("goal"), sf("voice"), sf("notes")}},
			{Name: "update_character", Summary: "update a canon character", Fields: []OpField{req(sf("character")), sf("name"), sf("goal"), sf("voice"), sf("notes")}},
			{Name: "remove_character", Summary: "remove a canon character (must not participate in an event)", Fields: []OpField{req(sf("character"))}},
			{Name: "add_fact", Summary: "add a canon fact", Fields: []OpField{sf("id"), req(sf("text")), bf("public")}},
			{Name: "update_fact", Summary: "update a canon fact", Fields: []OpField{req(sf("fact")), sf("text"), bf("public")}},
			{Name: "remove_fact", Summary: "remove a canon fact", Fields: []OpField{req(sf("fact"))}},
			{Name: "add_event", Summary: "add a canon event", Fields: []OpField{
				sf("id"), sf("title"), sf("summary"), sf("storyTime"),
				sfl("characters"),
				desc(sfl("requires"), "event ids that must happen first"),
				desc(bf("variant"), "marks a variant event"),
				desc(sf("after"), "insert after this event id"), desc(inf("index"), "insert at this 0-based index"),
			}},
			{Name: "update_event", Summary: "update a canon event", Fields: []OpField{
				req(sf("event")), sf("title"), sf("summary"), sf("storyTime"), sfl("characters"), sfl("requires"), bf("variant"),
			}},
			{Name: "remove_event", Summary: "remove a canon event (must not be required by another)", Fields: []OpField{req(sf("event"))}},
		},
	}
}

// ---- series-source@1 ----

// SeriesOpSchema returns the op vocabulary of series-source@1 (story series apply).
func SeriesOpSchema() OpSchema {
	return OpSchema{
		Set:         "series",
		Document:    "series-source@1",
		Description: "Series manifest (series.xml): ordered episode list whose episodes share continuity.",
		DocPointer:  "vivat skill show story-writing",
		Ops: []OpDef{
			{Name: "set_meta", Summary: "update series metadata", Fields: []OpField{sf("name")}},
			{Name: "add_episode", Summary: "add an episode", Fields: []OpField{
				req(sf("path")), sf("id"), sf("title"),
				desc(sf("after"), "insert after this episode id"), desc(inf("index"), "insert at this 0-based index"),
			}},
			{Name: "update_episode", Summary: "update an episode", Fields: []OpField{req(sf("episode")), sf("path"), sf("title")}},
			{Name: "move_episode", Summary: "reorder an episode", Notes: "give after or index, not both", Fields: []OpField{
				req(sf("episode")), desc(sf("after"), "place after this episode id"), desc(inf("index"), "place at this 0-based index"),
			}},
			{Name: "remove_episode", Summary: "remove an episode", Fields: []OpField{req(sf("episode"))}},
		},
	}
}

// AllOpSchemas returns every op schema, in discovery order.
func AllOpSchemas() []OpSchema {
	return []OpSchema{ScriptOpSchema(), ShotsOpSchema(), KernelOpSchema(), SeriesOpSchema()}
}

// OpSchemaNames lists the canonical schema set names.
func OpSchemaNames() []string { return []string{"script", "shots", "kernel", "series"} }

// OpSchemaFor resolves a schema set by name (with a few tolerant aliases).
func OpSchemaFor(set string) (OpSchema, bool) {
	switch strings.ToLower(strings.TrimSpace(set)) {
	case "", "script", "story", "scripts":
		return ScriptOpSchema(), true
	case "shots", "shot":
		return ShotsOpSchema(), true
	case "kernel", "ip":
		return KernelOpSchema(), true
	case "series", "episodes":
		return SeriesOpSchema(), true
	}
	return OpSchema{}, false
}

// OpNames lists every op name of a set, sorted alphabetically.
func (s OpSchema) OpNames() []string {
	names := make([]string, 0, len(s.Ops))
	for _, op := range s.Ops {
		names = append(names, op.Name)
	}
	sort.Strings(names)
	return names
}

// FindOp returns one op definition by name.
func (s OpSchema) FindOp(name string) (OpDef, bool) {
	name = strings.TrimSpace(name)
	for _, op := range s.Ops {
		if op.Name == name {
			return op, true
		}
	}
	return OpDef{}, false
}

// SuggestOpName returns the closest op name within a small edit distance, or
// "" when nothing is close enough.
func (s OpSchema) SuggestOpName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return ""
	}
	best, bestDist := "", 1<<30
	for _, op := range s.Ops {
		d := levenshtein(name, op.Name)
		if d < bestDist {
			best, bestDist = op.Name, d
		}
	}
	limit := 3
	if len(name) <= 4 {
		limit = 1
	}
	if bestDist <= limit {
		return best
	}
	return ""
}

// UnknownOpError builds the error for an op outside the schema: the closest
// valid op (did you mean), the full valid op list, and where to read fields.
func UnknownOpError(set, name string) error {
	schema, ok := OpSchemaFor(set)
	if !ok {
		return fmt.Errorf("unknown op %q", name)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "unknown op %q", name)
	if hint := schema.SuggestOpName(name); hint != "" {
		fmt.Fprintf(&b, " (did you mean %q?)", hint)
	}
	names := schema.OpNames()
	fmt.Fprintf(&b, "\nvalid ops (%d): %s", len(names), strings.Join(names, ", "))
	fmt.Fprintf(&b, "\nsee `vivat story schema --set %s` (add --json for types/required/enums) or `vivat skill show story-writing`", schema.Set)
	return fmt.Errorf("%s", b.String())
}

// levenshtein is the plain edit distance used for did-you-mean hints.
func levenshtein(a, b string) int {
	ar, br := []rune(a), []rune(b)
	if len(ar) == 0 {
		return len(br)
	}
	if len(br) == 0 {
		return len(ar)
	}
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for j := 0; j <= len(br); j++ {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		cur[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			cur[j] = minInt3(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(br)]
}

func minInt3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}
