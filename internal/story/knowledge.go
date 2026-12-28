package story

import (
	"fmt"
	"strings"
)

// POVFact is one fact a character knows at a point in the discourse.
type POVFact struct {
	Fact      string `json:"fact"`
	Text      string `json:"text"`
	Public    bool   `json:"public,omitempty"`
	Belief    string `json:"belief,omitempty"` // what the character believes instead of the truth
	LearnedAt string `json:"learnedAt,omitempty"`
	Via       string `json:"via,omitempty"`
}

// POVArc is a growth arc of the character as carried in the POV packet: the
// declared from → to stance, the turning beats and the effective core (the
// arc's own want / need / lie / truth where set, otherwise inherited from the
// character's core).
type POVArc struct {
	ID    string   `json:"id"`
	From  string   `json:"from"`
	To    string   `json:"to"`
	Want  string   `json:"want,omitempty"`
	Need  string   `json:"need,omitempty"`
	Lie   string   `json:"lie,omitempty"`
	Truth string   `json:"truth,omitempty"`
	Turns []string `json:"turns,omitempty"`
}

// POVScene is the scene the POV packet is for: its heading, notes, the scene
// card (goal / conflict / outcome / valueShift) and the beats the scene is
// built from.
type POVScene struct {
	ID         string    `json:"id"`
	IntExt     string    `json:"intExt,omitempty"`
	Location   string    `json:"location,omitempty"`
	TimeOfDay  string    `json:"timeOfDay,omitempty"`
	StoryTime  string    `json:"storyTime,omitempty"`
	Notes      string    `json:"notes,omitempty"`
	Goal       string    `json:"goal,omitempty"`
	Conflict   string    `json:"conflict,omitempty"`
	Outcome    string    `json:"outcome,omitempty"`
	ValueShift string    `json:"valueShift,omitempty"`
	Beats      []POVBeat `json:"beats,omitempty"`
}

// POVBeat is one beat of the current scene in the POV packet.
type POVBeat struct {
	ID      string `json:"id"`
	Role    string `json:"role,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// POVCast is another character present in the scene.
type POVCast struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	Voice string `json:"voice,omitempty"`
}

// POVSeries names the series context a POV packet was built in: the series,
// the episode and the episodes whose ledgers were carried in.
type POVSeries struct {
	Series  string   `json:"series,omitempty"`
	Episode string   `json:"episode,omitempty"`
	Prior   []string `json:"prior,omitempty"`
}

// POVContext is the filtered context packet for writing one scene from one
// character's viewpoint: their sheet, the scene card, only the facts they know
// there, what they learn in the scene, what they must not know yet, what the
// audience already knows (and the dramatic irony that follows), their memory
// stream, state, relations and arcs. Facts they do not know yet are only
// listed as Secrets (never as knowledge they can use).
type POVContext struct {
	Scene     string `json:"scene"`
	Character string `json:"character"`
	Name      string `json:"name,omitempty"`
	Goal      string `json:"goal,omitempty"`
	Voice     string `json:"voice,omitempty"`
	// Character-core constants and the dynamic state at this scene.
	Want    string    `json:"want,omitempty"`
	Need    string    `json:"need,omitempty"`
	Lie     string    `json:"lie,omitempty"`
	Truth   string    `json:"truth,omitempty"`
	Wound   string    `json:"wound,omitempty"`
	State   *State    `json:"state,omitempty"`
	Arcs    []POVArc  `json:"arcs,omitempty"`
	Present []string  `json:"present,omitempty"`
	Cast    []POVCast `json:"cast,omitempty"`
	// SceneCard is the current scene: heading, notes, dramatic spine and beats.
	SceneCard *POVScene `json:"sceneCard,omitempty"`
	// Knows holds the facts known by the end of the scene; Learns holds those
	// whose winning entry is anchored inside this scene (LearnedAt names the
	// beat); Secrets lists the non-public facts this character must not know
	// yet (not known by the end of the scene).
	Knows   []POVFact `json:"knows"`
	Learns  []POVFact `json:"learns,omitempty"`
	Secrets []POVFact `json:"secrets,omitempty"`
	// SecretsTotal is the full red-line count when Secrets was capped by
	// POVOptions.SecretsLimit (0 = not capped).
	SecretsTotal int `json:"secretsTotal,omitempty"`
	// Audience is what the audience has been told when the scene opens (public
	// facts + block.reveals in earlier scenes); Irony is the subset this
	// character does not know at scene start (dramatic irony / suspense).
	Audience []AudienceFact `json:"audience,omitempty"`
	Irony    []AudienceFact `json:"irony,omitempty"`
	// Memories is the episodic memory stream carried into this scene (authored
	// memories + beats of earlier scenes where the character was present).
	Memories  []POVMemory   `json:"memories,omitempty"`
	Relations []POVRelation `json:"relations,omitempty"`
	// Series is set when the episode belongs to a series (series.xml): the
	// ledgers above already include what carried over from prior episodes.
	Series *POVSeries `json:"series,omitempty"`
}

// anchorPosition resolves a discourse anchor (scene id, beat id, or "" = before
// the story) to a position [scene index, beat index]; a scene anchor is the
// start of that scene [si, -1].
func anchorPosition(order map[string][2]int, at string) ([2]int, bool) {
	at = strings.TrimSpace(at)
	if at == "" {
		return [2]int{-1, -1}, true
	}
	pos, ok := order[at]
	return pos, ok
}

// posBefore reports whether discourse position a comes strictly before b.
func posBefore(a, b [2]int) bool {
	if a[0] != b[0] {
		return a[0] < b[0]
	}
	return a[1] < b[1]
}

// sceneEndPos is the discourse position of the end of the scene with the given
// index (its last beat; the scene itself when it has none).
func sceneEndPos(doc *Document, sceneIndex int) [2]int {
	pos := [2]int{sceneIndex, -1}
	if sceneIndex >= 0 && sceneIndex < len(doc.Scenes) {
		pos[1] = len(doc.Scenes[sceneIndex].Beats) - 1
	}
	return pos
}

// knownFactsAtPosition returns the facts a character knows at a discourse
// position [scene index, beat index] (beat -1 = the start of the scene, before
// its first beat): public facts plus facts whose knowledge entry is anchored
// at or before the position. When a character has several entries for the same
// fact (a belief revised or corrected later) the latest anchor wins, so
// knowledge is resolved per beat rather than per scene. Ordered like doc.Facts.
func knownFactsAtPosition(doc *Document, character string, pos [2]int) []POVFact {
	return knownFactsAtPositionWith(doc, discourseOrder(doc), character, pos)
}

func knownFactsAtPositionWith(doc *Document, order map[string][2]int, character string, pos [2]int) []POVFact {
	type pick struct {
		entry *Knowledge
		pos   [2]int
		seq   int
	}
	best := map[string]pick{}
	// Series carry: knowledge from earlier episodes is effective before the
	// episode starts (anchor [-1,-1]); this episode's own entries override it.
	if doc.Carry != nil {
		for ci := range doc.Carry.Knowledge {
			ck := &doc.Carry.Knowledge[ci]
			if strings.TrimSpace(ck.Character) != character {
				continue
			}
			factID := strings.TrimSpace(ck.Fact)
			best[factID] = pick{
				entry: &Knowledge{Character: ck.Character, Fact: factID, At: ck.Episode, Belief: ck.Belief, Via: ck.Via},
				pos:   [2]int{-1, -1},
				seq:   -1,
			}
		}
	}
	for i := range doc.Knowledge {
		k := &doc.Knowledge[i]
		if strings.TrimSpace(k.Character) != character {
			continue
		}
		anchor, ok := anchorPosition(order, k.At)
		if !ok || posBefore(pos, anchor) {
			continue // unknown anchor, or learned after this point
		}
		factID := strings.TrimSpace(k.Fact)
		cur, exists := best[factID]
		if !exists || posBefore(cur.pos, anchor) || (cur.pos == anchor && i > cur.seq) {
			best[factID] = pick{entry: k, pos: anchor, seq: i}
		}
	}
	facts := doc.effectiveFacts()
	out := make([]POVFact, 0, len(facts))
	for fi := range facts {
		f := &facts[fi]
		if f.Public {
			out = append(out, POVFact{Fact: f.ID, Text: f.Text, Public: true})
			continue
		}
		p, ok := best[f.ID]
		if !ok {
			continue
		}
		out = append(out, POVFact{
			Fact:      f.ID,
			Text:      f.Text,
			Belief:    p.entry.Belief,
			LearnedAt: p.entry.At,
			Via:       p.entry.Via,
		})
	}
	return out
}

// knownFactsAt returns the facts a character knows by the end of the scene
// with the given index (knowledge anchored at any of its beats counts): the
// scene-level view of knownFactsAtPosition.
func knownFactsAt(doc *Document, character string, sceneIndex int) []POVFact {
	return knownFactsAtPosition(doc, character, sceneEndPos(doc, sceneIndex))
}

// knownFactSetAtPosition is the membership view of knownFactsAtPosition.
func knownFactSetAtPosition(doc *Document, order map[string][2]int, character string, pos [2]int) map[string]bool {
	set := map[string]bool{}
	if character == "" {
		return set
	}
	for _, kf := range knownFactsAtPositionWith(doc, order, character, pos) {
		set[kf.Fact] = true
	}
	return set
}

// povArcs returns the character's declared arcs with their effective core.
func povArcs(doc *Document, character string) []POVArc {
	var out []POVArc
	for i := range doc.Arcs {
		a := &doc.Arcs[i]
		if strings.TrimSpace(a.Character) != character {
			continue
		}
		core := effectiveArcCore(doc, a)
		out = append(out, POVArc{
			ID: a.ID, From: a.From, To: a.To,
			Want: core.Want, Need: core.Need, Lie: core.Lie, Truth: core.Truth,
			Turns: append([]string(nil), a.Turns...),
		})
	}
	return out
}

// DefaultPOVSecretsLimit caps the red-line (Secrets) list in CLI / MCP POV
// packets. On a large world nearly every fact is technically unknown to a
// character, so the full list is noise in a per-scene briefing; the cap keeps
// the facts most relevant to this scene instead.
const DefaultPOVSecretsLimit = 30

// POVOptions narrows a POV packet for agent context budgets. The zero value
// returns everything (WebUI and tests).
type POVOptions struct {
	// SecretsLimit caps the Secrets (red-line) list; 0 = unlimited. When the
	// list is cut, Secrets is ordered most-relevant first — facts referenced by
	// this scene's blocks (mentions / reveals), then facts another character
	// present in the scene knows, then the rest in fact order — and
	// SecretsTotal carries the full count.
	SecretsLimit int
}

// BuildPOVContext returns the full POV context packet for a scene and character.
// An empty character uses the scene's pov field; a scene without a pov needs an
// explicit character. Besides the character's sheet, state, arcs, relations and
// memory stream it carries the scene card (heading, goal / conflict / outcome /
// valueShift, beats), the present cast with names, what the character knows by
// the end of the scene (Knows; LearnedAt names the anchor), what they learn in
// this scene (Learns), what they must not know yet (Secrets), and the audience
// ledger at scene start (Audience) with the dramatic irony that follows (Irony).
func BuildPOVContext(doc *Document, sceneID, character string) (*POVContext, error) {
	return BuildPOVContextWithOptions(doc, sceneID, character, POVOptions{})
}

// BuildPOVContextWithOptions is BuildPOVContext with POVOptions.
func BuildPOVContextWithOptions(doc *Document, sceneID, character string, opts POVOptions) (*POVContext, error) {
	if doc == nil {
		return nil, fmt.Errorf("nil document")
	}
	sceneID = strings.TrimSpace(sceneID)
	character = strings.TrimSpace(character)
	sceneIndex := -1
	for si := range doc.Scenes {
		if strings.TrimSpace(doc.Scenes[si].ID) == sceneID {
			sceneIndex = si
			break
		}
	}
	if sceneIndex < 0 {
		// Accept a beat id as well: it resolves to its containing scene.
		for si := range doc.Scenes {
			for bi := range doc.Scenes[si].Beats {
				if strings.TrimSpace(doc.Scenes[si].Beats[bi].ID) == sceneID {
					sceneIndex = si
					break
				}
			}
			if sceneIndex >= 0 {
				break
			}
		}
	}
	if sceneIndex < 0 {
		return nil, fmt.Errorf("scene %q not found", sceneID)
	}
	sc := &doc.Scenes[sceneIndex]
	if character == "" {
		character = strings.TrimSpace(sc.POV)
	}
	if character == "" {
		return nil, fmt.Errorf("scene %q has no pov; pass a character", sceneID)
	}
	order := discourseOrder(doc)
	startPos := [2]int{sceneIndex, -1}
	knows := knownFactsAtPositionWith(doc, order, character, sceneEndPos(doc, sceneIndex))
	var learns []POVFact
	knownSet := map[string]bool{}
	for _, kf := range knows {
		knownSet[kf.Fact] = true
		if kf.Public || kf.LearnedAt == "" {
			continue
		}
		if pos, ok := anchorPosition(order, kf.LearnedAt); ok && pos[0] == sceneIndex {
			learns = append(learns, kf)
		}
	}
	secrets := make([]POVFact, 0)
	for _, f := range doc.effectiveFacts() {
		if f.Public || knownSet[f.ID] {
			continue
		}
		secrets = append(secrets, POVFact{Fact: f.ID, Text: f.Text})
	}
	secretsTotal := 0
	if opts.SecretsLimit > 0 && len(secrets) > opts.SecretsLimit {
		secrets = rankPOVSecrets(doc, order, sceneIndex, character, secrets)
		secretsTotal = len(secrets)
		secrets = secrets[:opts.SecretsLimit]
	}
	card := povSceneCardFor(sc)
	var cast []POVCast
	for _, id := range sc.Characters {
		id = strings.TrimSpace(id)
		if id == "" || id == character {
			continue
		}
		cc := POVCast{ID: id}
		for ci := range doc.Characters {
			if strings.TrimSpace(doc.Characters[ci].ID) == id {
				cc.Name = doc.Characters[ci].Name
				cc.Voice = doc.Characters[ci].Voice
				break
			}
		}
		cast = append(cast, cc)
	}
	ctx := &POVContext{
		Scene:        sc.ID,
		Character:    character,
		Present:      append([]string(nil), sc.Characters...),
		Cast:         cast,
		SceneCard:    card,
		Knows:        knows,
		Learns:       learns,
		Secrets:      secrets,
		SecretsTotal: secretsTotal,
		Audience:     audienceFactsAt(doc, startPos),
		Irony:        audienceIronyAt(doc, order, character, startPos),
		Memories:     memoryStreamAt(doc, character, sceneIndex),
		State:        currentStateAt(doc, character, sceneIndex),
		Arcs:         povArcs(doc, character),
		Relations:    currentRelationsAt(doc, character, sceneIndex),
	}
	if doc.Carry != nil {
		ctx.Series = &POVSeries{Series: doc.Carry.Series, Episode: doc.Carry.Episode, Prior: append([]string(nil), doc.Carry.Prior...)}
	}
	for ci := range doc.Characters {
		c := &doc.Characters[ci]
		if strings.TrimSpace(c.ID) == character {
			ctx.Name = c.Name
			ctx.Goal = c.Goal
			ctx.Voice = c.Voice
			ctx.Want = c.Want
			ctx.Need = c.Need
			ctx.Lie = c.Lie
			ctx.Truth = c.Truth
			ctx.Wound = c.Wound
			break
		}
	}
	return ctx, nil
}

// rankPOVSecrets orders the red-line secrets by relevance to one scene
// (stable, deterministic): facts referenced by the scene's blocks (mentions /
// reveals) first, then facts another character present in the scene knows by
// the end of the scene, then everything else in fact order.
func rankPOVSecrets(doc *Document, order map[string][2]int, sceneIndex int, character string, secrets []POVFact) []POVFact {
	sc := &doc.Scenes[sceneIndex]
	inScene := map[string]bool{}
	for bi := range sc.Beats {
		for ki := range sc.Beats[bi].Blocks {
			blk := &sc.Beats[bi].Blocks[ki]
			for _, f := range blk.Mentions {
				inScene[f] = true
			}
			for _, f := range blk.Reveals {
				inScene[f] = true
			}
		}
	}
	knownByOthers := map[string]bool{}
	endPos := sceneEndPos(doc, sceneIndex)
	for _, c := range sc.Characters {
		c = strings.TrimSpace(c)
		if c == "" || c == character {
			continue
		}
		for f := range knownFactSetAtPosition(doc, order, c, endPos) {
			knownByOthers[f] = true
		}
	}
	ranked := make([]POVFact, 0, len(secrets))
	for _, kf := range secrets {
		if inScene[kf.Fact] {
			ranked = append(ranked, kf)
		}
	}
	for _, kf := range secrets {
		if !inScene[kf.Fact] && knownByOthers[kf.Fact] {
			ranked = append(ranked, kf)
		}
	}
	for _, kf := range secrets {
		if !inScene[kf.Fact] && !knownByOthers[kf.Fact] {
			ranked = append(ranked, kf)
		}
	}
	return ranked
}
