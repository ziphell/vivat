package story

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Op is one edit operation decoded from JSON.
type Op map[string]any

// CreatedIDs lists the ids a batch added, by entity kind.
type CreatedIDs struct {
	Scenes []string `json:"scenes"`
	Beats  []string `json:"beats"`
	Blocks []string `json:"blocks"`
}

func (ids CreatedIDs) HasAny() bool {
	return len(ids.Scenes)+len(ids.Beats)+len(ids.Blocks) > 0
}

// Apply applies one atomic ops batch to a copy of doc, validates the result
// and returns it with Revision incremented. The input document is untouched.
func Apply(doc *Document, ops []Op) (*Document, []string, error) {
	if doc == nil {
		return nil, nil, errors.New("no document given")
	}
	if len(ops) == 0 {
		return nil, nil, errors.New("no operations given")
	}
	if len(ops) > MaxOpsPerApply {
		return nil, nil, fmt.Errorf("too many operations in one batch (%d > %d)", len(ops), MaxOpsPerApply)
	}
	next := doc.clone()
	next.normalize()
	notes := make([]string, 0, len(ops))
	for i, op := range ops {
		name := opName(op)
		if name == "" {
			return nil, nil, fmt.Errorf("operation %d: missing op name", i+1)
		}
		if err := applyOne(next, name, op, &notes); err != nil {
			return nil, nil, fmt.Errorf("operation %d (%s): %w", i+1, name, err)
		}
	}
	if err := next.Validate(); err != nil {
		return nil, nil, fmt.Errorf("result is invalid: %w", err)
	}
	next.Revision++
	return next, notes, nil
}

// CreatedIDsBetween diffs the ids present before and after one apply batch.
func CreatedIDsBetween(before, after *Document) CreatedIDs {
	out := CreatedIDs{Scenes: []string{}, Beats: []string{}, Blocks: []string{}}
	if after == nil {
		return out
	}
	sceneSet, beatSet, blockSet := map[string]bool{}, map[string]bool{}, map[string]bool{}
	if before != nil {
		for si := range before.Scenes {
			sc := &before.Scenes[si]
			sceneSet[sc.ID] = true
			for bi := range sc.Beats {
				beatSet[sc.Beats[bi].ID] = true
				for ki := range sc.Beats[bi].Blocks {
					blockSet[sc.Beats[bi].Blocks[ki].ID] = true
				}
			}
		}
	}
	for si := range after.Scenes {
		sc := &after.Scenes[si]
		if !sceneSet[sc.ID] {
			out.Scenes = append(out.Scenes, sc.ID)
		}
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			if !beatSet[beat.ID] {
				out.Beats = append(out.Beats, beat.ID)
			}
			for ki := range beat.Blocks {
				blk := &beat.Blocks[ki]
				if !blockSet[blk.ID] {
					out.Blocks = append(out.Blocks, blk.ID)
				}
			}
		}
	}
	return out
}

// ---- op decoding helpers ----

func opName(op Op) string {
	s, _ := op["op"].(string)
	return strings.TrimSpace(s)
}

// opString returns a trimmed non-empty string value.
func opString(op Op, key string) (string, bool) {
	v, ok := op[key]
	if !ok || v == nil {
		return "", false
	}
	if s, ok := v.(string); ok {
		if s = strings.TrimSpace(s); s != "" {
			return s, true
		}
	}
	return "", false
}

// opStrVal distinguishes "absent" from "present, possibly empty": update ops
// use it so an explicit "" clears a field.
func opStrVal(op Op, key string) (val string, present bool, err error) {
	v, ok := op[key]
	if !ok || v == nil {
		return "", false, nil
	}
	s, ok := v.(string)
	if !ok {
		return "", false, fmt.Errorf("%s must be a string", key)
	}
	return strings.TrimSpace(s), true, nil
}

func opStrList(op Op, key string) (val []string, present bool, err error) {
	v, ok := op[key]
	if !ok || v == nil {
		return nil, false, nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, false, fmt.Errorf("%s must be an array of strings", key)
	}
	out := make([]string, 0, len(arr))
	for i, item := range arr {
		s, ok := item.(string)
		if !ok {
			return nil, false, fmt.Errorf("%s[%d] must be a string", key, i)
		}
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out, true, nil
}

func opNumVal(op Op, key string) (val float64, present bool, err error) {
	v, ok := op[key]
	if !ok || v == nil {
		return 0, false, nil
	}
	switch t := v.(type) {
	case float64:
		return t, true, nil
	case int:
		return float64(t), true, nil
	case json.Number:
		f, err := t.Float64()
		return f, err == nil, err
	}
	return 0, false, fmt.Errorf("%s must be a number", key)
}

func opIntVal(op Op, key string) (val int, present bool, err error) {
	f, present, err := opNumVal(op, key)
	if err != nil || !present {
		return 0, present, err
	}
	if f != math.Trunc(f) {
		return 0, false, fmt.Errorf("%s must be an integer", key)
	}
	return int(f), true, nil
}

func opBoolVal(op Op, key string) (val bool, present bool, err error) {
	v, ok := op[key]
	if !ok || v == nil {
		return false, false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, false, fmt.Errorf("%s must be a boolean", key)
	}
	return b, true, nil
}

// ---- lookups ----

// allIDs returns the set of every scene / beat / block id in the document.
// The set is cached on the document for the rest of the Apply batch: the id
// minting ops insert what they add and the remove ops drop the cache, so the
// semantics match a fresh scan without rescanning the whole document per op
// (a 100-op batch on a big script no longer pays 100 full scans).
func allIDs(doc *Document) map[string]bool {
	if doc.idSet != nil {
		return doc.idSet
	}
	used := map[string]bool{}
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		used[sc.ID] = true
		for bi := range sc.Beats {
			used[sc.Beats[bi].ID] = true
			for ki := range sc.Beats[bi].Blocks {
				used[sc.Beats[bi].Blocks[ki].ID] = true
			}
		}
	}
	doc.idSet = used
	return used
}

func pickID(prefix string, used map[string]bool) string {
	for n := 1; ; n++ {
		id := fmt.Sprintf("%s%d", prefix, n)
		if !used[id] {
			return id
		}
	}
}

func blockIDPrefix(kind string) string {
	switch kind {
	case KindProse:
		return "p"
	case KindAction:
		return "a"
	case KindDialogue:
		return "l"
	case KindShot:
		return "s"
	case KindTransition:
		return "t"
	case KindNote:
		return "n"
	}
	return "blk"
}

func findScene(doc *Document, id string) (*Scene, int, error) {
	for si := range doc.Scenes {
		if doc.Scenes[si].ID == id {
			return &doc.Scenes[si], si, nil
		}
	}
	return nil, -1, fmt.Errorf("scene %q not found", id)
}

func findBeat(doc *Document, id string) (*Beat, *Scene, error) {
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		for bi := range sc.Beats {
			if sc.Beats[bi].ID == id {
				return &sc.Beats[bi], sc, nil
			}
		}
	}
	return nil, nil, fmt.Errorf("beat %q not found", id)
}

func findBlock(doc *Document, id string) (*Block, *Beat, *Scene, error) {
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			for ki := range beat.Blocks {
				if beat.Blocks[ki].ID == id {
					return &beat.Blocks[ki], beat, sc, nil
				}
			}
		}
	}
	return nil, nil, nil, fmt.Errorf("block %q not found", id)
}

// insertIndex computes the insertion index from optional after/index fields.
// afterName must be the id of a sibling in the same list.
func insertIndex(op Op, siblingIDs []string, what string) (int, bool, error) {
	var after string
	if afterID, ok := opString(op, "after"); ok {
		after = afterID
	}
	idx, hasIndex, err := opIntVal(op, "index")
	if err != nil {
		return 0, false, err
	}
	if after != "" && hasIndex {
		return 0, false, errors.New("give either after or index, not both")
	}
	if after != "" {
		for i, id := range siblingIDs {
			if id == after {
				return i + 1, true, nil
			}
		}
		return 0, false, fmt.Errorf("after: %s %q not found", what, after)
	}
	if hasIndex {
		if idx < 0 || idx > len(siblingIDs) {
			return 0, false, fmt.Errorf("index %d out of range (0..%d)", idx, len(siblingIDs))
		}
		return idx, true, nil
	}
	return len(siblingIDs), false, nil
}

func insertAt[T any](list []T, index int, item T) []T {
	if index >= len(list) {
		return append(list, item)
	}
	var zero T
	list = append(list, zero)
	copy(list[index+1:], list[index:])
	list[index] = item
	return list
}

func sceneIDs(doc *Document) []string {
	ids := make([]string, len(doc.Scenes))
	for i := range doc.Scenes {
		ids[i] = doc.Scenes[i].ID
	}
	return ids
}

func beatIDs(sc *Scene) []string {
	ids := make([]string, len(sc.Beats))
	for i := range sc.Beats {
		ids[i] = sc.Beats[i].ID
	}
	return ids
}

func blockIDs(beat *Beat) []string {
	ids := make([]string, len(beat.Blocks))
	for i := range beat.Blocks {
		ids[i] = beat.Blocks[i].ID
	}
	return ids
}

// ---- dispatch ----

func applyOne(doc *Document, name string, op Op, notes *[]string) error {
	switch name {
	case "set_meta":
		return opSetMeta(doc, op, notes)
	case "add_scene":
		return opAddScene(doc, op, notes)
	case "update_scene":
		return opUpdateScene(doc, op, notes)
	case "move_scene":
		return opMoveScene(doc, op, notes)
	case "remove_scene":
		return opRemoveScene(doc, op, notes)
	case "add_beat":
		return opAddBeat(doc, op, notes)
	case "update_beat":
		return opUpdateBeat(doc, op, notes)
	case "move_beat":
		return opMoveBeat(doc, op, notes)
	case "remove_beat":
		return opRemoveBeat(doc, op, notes)
	case "add_block":
		return opAddBlock(doc, op, notes)
	case "update_block":
		return opUpdateBlock(doc, op, notes)
	case "move_block":
		return opMoveBlock(doc, op, notes)
	case "remove_block":
		return opRemoveBlock(doc, op, notes)
	case "add_character":
		return opAddCharacter(doc, op, notes)
	case "update_character":
		return opUpdateCharacter(doc, op, notes)
	case "remove_character":
		return opRemoveCharacter(doc, op, notes)
	case "add_fact":
		return opAddFact(doc, op, notes)
	case "update_fact":
		return opUpdateFact(doc, op, notes)
	case "remove_fact":
		return opRemoveFact(doc, op, notes)
	case "add_knowledge":
		return opAddKnowledge(doc, op, notes)
	case "update_knowledge":
		return opUpdateKnowledge(doc, op, notes)
	case "remove_knowledge":
		return opRemoveKnowledge(doc, op, notes)
	case "add_flag":
		return opAddFlag(doc, op, notes)
	case "update_flag":
		return opUpdateFlag(doc, op, notes)
	case "remove_flag":
		return opRemoveFlag(doc, op, notes)
	case "add_memory":
		return opAddMemory(doc, op, notes)
	case "update_memory":
		return opUpdateMemory(doc, op, notes)
	case "remove_memory":
		return opRemoveMemory(doc, op, notes)
	case "add_state":
		return opAddState(doc, op, notes)
	case "update_state":
		return opUpdateState(doc, op, notes)
	case "remove_state":
		return opRemoveState(doc, op, notes)
	case "add_arc":
		return opAddArc(doc, op, notes)
	case "update_arc":
		return opUpdateArc(doc, op, notes)
	case "remove_arc":
		return opRemoveArc(doc, op, notes)
	case "add_relation":
		return opAddRelation(doc, op, notes)
	case "update_relation":
		return opUpdateRelation(doc, op, notes)
	case "remove_relation":
		return opRemoveRelation(doc, op, notes)
	}
	return UnknownOpError("script", name)
}

func opSetMeta(doc *Document, op Op, notes *[]string) error {
	if v, present, err := opStrVal(op, "name"); err != nil {
		return err
	} else if present {
		doc.Name = v
	}
	if v, present, err := opStrVal(op, "form"); err != nil {
		return err
	} else if present {
		v = strings.ToLower(v)
		if !FormValid(v) {
			return fmt.Errorf("unknown form %q (want script|novel|storyboard)", v)
		}
		doc.Form = v
	}
	if v, present, err := opStrVal(op, "expression"); err != nil {
		return err
	} else if present {
		doc.Expression = v
	}
	if v, present, err := opStrVal(op, "ip"); err != nil {
		return err
	} else if present {
		doc.IP = v
	}
	if list, present, err := opStrList(op, "omits"); err != nil {
		return err
	} else if present {
		doc.Omits = list
	}
	if list, present, err := opStrList(op, "adds"); err != nil {
		return err
	} else if present {
		doc.Adds = list
	}
	if v, present, err := opNumVal(op, "targetSeconds"); err != nil {
		return err
	} else if present {
		if v < 0 {
			return errors.New("targetSeconds must be >= 0")
		}
		doc.TargetSeconds = v
	}
	for key, dest := range map[string]*float64{
		"dialogueCps": &doc.DialogueCPS, "actionCps": &doc.ActionCPS,
		"sceneBaseSeconds": &doc.SceneBaseSeconds, "shotSeconds": &doc.ShotSeconds,
	} {
		v, present, err := opNumVal(op, key)
		if err != nil {
			return err
		}
		if present {
			if v < 0 {
				return fmt.Errorf("%s must be >= 0", key)
			}
			*dest = v
		}
	}
	*notes = append(*notes, "meta updated")
	return nil
}

func opAddScene(doc *Document, op Op, notes *[]string) error {
	used := allIDs(doc)
	sc := Scene{Beats: []Beat{}}
	if id, ok := opString(op, "id"); ok {
		if used[id] {
			return fmt.Errorf("scene id %q is already in use", id)
		}
		sc.ID = id
	} else {
		sc.ID = pickID("sc", used)
	}
	used[sc.ID] = true
	for key, dest := range map[string]*string{
		"intExt": &sc.IntExt, "location": &sc.Location, "timeOfDay": &sc.TimeOfDay,
		"pov": &sc.POV, "storyTime": &sc.StoryTime, "notes": &sc.Notes,
		"goal": &sc.Goal, "conflict": &sc.Conflict, "outcome": &sc.Outcome, "valueShift": &sc.ValueShift,
	} {
		v, _, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		*dest = v
	}
	if ts, present, err := opNumVal(op, "targetSeconds"); err != nil {
		return err
	} else if present {
		if ts < 0 {
			return errors.New("targetSeconds must be >= 0")
		}
		sc.TargetSeconds = ts
	}
	if chars, _, err := opStrList(op, "characters"); err != nil {
		return err
	} else {
		sc.Characters = chars
	}
	idx, _, err := insertIndex(op, sceneIDs(doc), "scene")
	if err != nil {
		return err
	}
	doc.Scenes = insertAt(doc.Scenes, idx, sc)
	*notes = append(*notes, fmt.Sprintf("added scene %s", sc.ID))
	return nil
}

func opUpdateScene(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "scene")
	if !ok {
		return errors.New("scene is required")
	}
	sc, _, err := findScene(doc, id)
	if err != nil {
		return err
	}
	for key, dest := range map[string]*string{
		"intExt": &sc.IntExt, "location": &sc.Location, "timeOfDay": &sc.TimeOfDay,
		"pov": &sc.POV, "storyTime": &sc.StoryTime, "notes": &sc.Notes,
		"goal": &sc.Goal, "conflict": &sc.Conflict, "outcome": &sc.Outcome, "valueShift": &sc.ValueShift,
	} {
		v, present, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		if present {
			*dest = v
		}
	}
	if ts, present, err := opNumVal(op, "targetSeconds"); err != nil {
		return err
	} else if present {
		if ts < 0 {
			return errors.New("targetSeconds must be >= 0")
		}
		sc.TargetSeconds = ts
	}
	if chars, present, err := opStrList(op, "characters"); err != nil {
		return err
	} else if present {
		sc.Characters = chars
	}
	*notes = append(*notes, fmt.Sprintf("updated scene %s", sc.ID))
	return nil
}

func opRemoveScene(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "scene")
	if !ok {
		return errors.New("scene is required")
	}
	_, idx, err := findScene(doc, id)
	if err != nil {
		return err
	}
	removed := doc.Scenes[idx]
	// Refuse when a foreshadow payoff elsewhere points into the removed scene.
	inside := map[string]bool{}
	for bi := range removed.Beats {
		inside[removed.Beats[bi].ID] = true
	}
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			b := &doc.Scenes[si].Beats[bi]
			if b.Payoff != "" && inside[b.Payoff] {
				return fmt.Errorf("beat %q pays off beat %q inside scene %q; clear its payoff first", b.ID, b.Payoff, id)
			}
		}
	}
	doc.Scenes = append(doc.Scenes[:idx], doc.Scenes[idx+1:]...)
	doc.idSet = nil
	beats, blocks := 0, 0
	for bi := range removed.Beats {
		beats++
		blocks += len(removed.Beats[bi].Blocks)
	}
	*notes = append(*notes, fmt.Sprintf("removed scene %s (%d beats, %d blocks)", id, beats, blocks))
	return nil
}

func opAddBeat(doc *Document, op Op, notes *[]string) error {
	sceneID, ok := opString(op, "scene")
	if !ok {
		return errors.New("scene is required")
	}
	sc, _, err := findScene(doc, sceneID)
	if err != nil {
		return err
	}
	used := allIDs(doc)
	beat := Beat{Blocks: []Block{}}
	if id, ok := opString(op, "id"); ok {
		if used[id] {
			return fmt.Errorf("beat id %q is already in use", id)
		}
		beat.ID = id
	} else {
		beat.ID = pickID("b", used)
	}
	used[beat.ID] = true
	for key, dest := range map[string]*string{
		"role": &beat.Role, "summary": &beat.Summary, "device": &beat.Device, "payoff": &beat.Payoff,
	} {
		v, _, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		*dest = v
	}
	if tags, _, err := opStrList(op, "tags"); err != nil {
		return err
	} else {
		beat.Tags = tags
	}
	if covers, _, err := opStrList(op, "covers"); err != nil {
		return err
	} else {
		beat.Covers = covers
	}
	if chars, _, err := opStrList(op, "characters"); err != nil {
		return err
	} else {
		beat.Characters = chars
	}
	for key, dest := range map[string]*[]string{"when": &beat.When, "sets": &beat.Sets, "clears": &beat.Clears} {
		list, _, err := opStrList(op, key)
		if err != nil {
			return err
		}
		*dest = list
	}
	idx, _, err := insertIndex(op, beatIDs(sc), "beat")
	if err != nil {
		return err
	}
	sc.Beats = insertAt(sc.Beats, idx, beat)
	*notes = append(*notes, fmt.Sprintf("added beat %s to %s", beat.ID, sc.ID))
	return nil
}

func opUpdateBeat(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "beat")
	if !ok {
		return errors.New("beat is required")
	}
	beat, _, err := findBeat(doc, id)
	if err != nil {
		return err
	}
	for key, dest := range map[string]*string{
		"role": &beat.Role, "summary": &beat.Summary, "device": &beat.Device, "payoff": &beat.Payoff,
	} {
		v, present, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		if present {
			*dest = v
		}
	}
	if tags, present, err := opStrList(op, "tags"); err != nil {
		return err
	} else if present {
		beat.Tags = tags
	}
	if covers, present, err := opStrList(op, "covers"); err != nil {
		return err
	} else if present {
		beat.Covers = covers
	}
	if chars, present, err := opStrList(op, "characters"); err != nil {
		return err
	} else if present {
		beat.Characters = chars
	}
	for key, dest := range map[string]*[]string{"when": &beat.When, "sets": &beat.Sets, "clears": &beat.Clears} {
		list, present, err := opStrList(op, key)
		if err != nil {
			return err
		}
		if present {
			*dest = list
		}
	}
	*notes = append(*notes, fmt.Sprintf("updated beat %s", beat.ID))
	return nil
}

func opRemoveBeat(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "beat")
	if !ok {
		return errors.New("beat is required")
	}
	_, sc, err := findBeat(doc, id)
	if err != nil {
		return err
	}
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			other := &doc.Scenes[si].Beats[bi]
			if other.ID != id && other.Payoff == id {
				return fmt.Errorf("beat %q is referenced as payoff by beat %q; clear that payoff first", id, other.ID)
			}
		}
	}
	for bi := range sc.Beats {
		if sc.Beats[bi].ID == id {
			blocks := len(sc.Beats[bi].Blocks)
			sc.Beats = append(sc.Beats[:bi], sc.Beats[bi+1:]...)
			doc.idSet = nil
			*notes = append(*notes, fmt.Sprintf("removed beat %s from %s (%d blocks)", id, sc.ID, blocks))
			return nil
		}
	}
	return fmt.Errorf("beat %q not found", id)
}

// locateBeat returns the (scene, beat) indices of a beat id.
func locateBeat(doc *Document, id string) (int, int, bool) {
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			if doc.Scenes[si].Beats[bi].ID == id {
				return si, bi, true
			}
		}
	}
	return 0, 0, false
}

// locateBlock returns the (scene, beat, block) indices of a block id.
func locateBlock(doc *Document, id string) (int, int, int, bool) {
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			for ki := range doc.Scenes[si].Beats[bi].Blocks {
				if doc.Scenes[si].Beats[bi].Blocks[ki].ID == id {
					return si, bi, ki, true
				}
			}
		}
	}
	return 0, 0, 0, false
}

// opMoveScene reorders a scene in place (`after` a sibling scene, or `index`).
// Ids and anchors (payoff, knowledge, arc turns, …) are untouched.
func opMoveScene(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "scene")
	if !ok {
		return errors.New("scene is required")
	}
	_, idx, err := findScene(doc, id)
	if err != nil {
		return err
	}
	sc := doc.Scenes[idx]
	rest := make([]Scene, 0, len(doc.Scenes)-1)
	rest = append(rest, doc.Scenes[:idx]...)
	rest = append(rest, doc.Scenes[idx+1:]...)
	ids := make([]string, len(rest))
	for i := range rest {
		ids[i] = rest[i].ID
	}
	target, used, err := insertIndex(op, ids, "scene")
	if err != nil {
		return err
	}
	if !used {
		return errors.New("after or index is required")
	}
	doc.Scenes = insertAt(rest, target, sc)
	*notes = append(*notes, fmt.Sprintf("moved scene %s to index %d", id, target))
	return nil
}

// opMoveBeat reorders a beat inside its scene or moves it to another scene
// (`scene`, optional) placed `after` a beat there or at `index`.
func opMoveBeat(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "beat")
	if !ok {
		return errors.New("beat is required")
	}
	src, srcIdx, found := locateBeat(doc, id)
	if !found {
		return fmt.Errorf("beat %q not found", id)
	}
	dst := src
	if sid, ok := opString(op, "scene"); ok {
		_, d, err := findScene(doc, sid)
		if err != nil {
			return err
		}
		dst = d
	}
	var ids []string
	for bi := range doc.Scenes[dst].Beats {
		if dst == src && bi == srcIdx {
			continue
		}
		ids = append(ids, doc.Scenes[dst].Beats[bi].ID)
	}
	target, used, err := insertIndex(op, ids, "beat")
	if err != nil {
		return err
	}
	if !used {
		return errors.New("after or index is required")
	}
	beat := doc.Scenes[src].Beats[srcIdx]
	doc.Scenes[src].Beats = append(doc.Scenes[src].Beats[:srcIdx], doc.Scenes[src].Beats[srcIdx+1:]...)
	doc.Scenes[dst].Beats = insertAt(doc.Scenes[dst].Beats, target, beat)
	*notes = append(*notes, fmt.Sprintf("moved beat %s to %s at index %d", id, doc.Scenes[dst].ID, target))
	return nil
}

// opMoveBlock reorders a block inside its beat or moves it to another beat
// (`beat`, optional) placed `after` a block there or at `index`.
func opMoveBlock(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "block")
	if !ok {
		return errors.New("block is required")
	}
	si, bj, ki, found := locateBlock(doc, id)
	if !found {
		return fmt.Errorf("block %q not found", id)
	}
	dstSi, dstBi := si, bj
	if bid, ok := opString(op, "beat"); ok {
		s, b, ok := locateBeat(doc, bid)
		if !ok {
			return fmt.Errorf("beat %q not found", bid)
		}
		dstSi, dstBi = s, b
	}
	var ids []string
	for k := range doc.Scenes[dstSi].Beats[dstBi].Blocks {
		if dstSi == si && dstBi == bj && k == ki {
			continue
		}
		ids = append(ids, doc.Scenes[dstSi].Beats[dstBi].Blocks[k].ID)
	}
	target, used, err := insertIndex(op, ids, "block")
	if err != nil {
		return err
	}
	if !used {
		return errors.New("after or index is required")
	}
	blk := doc.Scenes[si].Beats[bj].Blocks[ki]
	srcBlocks := doc.Scenes[si].Beats[bj].Blocks
	doc.Scenes[si].Beats[bj].Blocks = append(srcBlocks[:ki], srcBlocks[ki+1:]...)
	doc.Scenes[dstSi].Beats[dstBi].Blocks = insertAt(doc.Scenes[dstSi].Beats[dstBi].Blocks, target, blk)
	*notes = append(*notes, fmt.Sprintf("moved block %s to %s at index %d", id, doc.Scenes[dstSi].Beats[dstBi].ID, target))
	return nil
}

// readShotFields reads the shot payload fields from a block op. touched
// reports whether any shot field was present.
func readShotFields(op Op, shot *Shot) (touched bool, err error) {
	for key, dest := range map[string]*string{
		"framing": &shot.Framing, "movement": &shot.Movement, "ref": &shot.Ref,
	} {
		v, present, err := opStrVal(op, key)
		if err != nil {
			return false, err
		}
		if present {
			*dest = v
			touched = true
		}
	}
	if d, present, err := opNumVal(op, "durationSec"); err != nil {
		return false, err
	} else if present {
		if d < 0 {
			return false, errors.New("durationSec must be >= 0")
		}
		shot.Duration = d
		touched = true
	}
	return touched, nil
}

func shotTouched(op Op) bool {
	for _, key := range []string{"framing", "movement", "ref", "durationSec"} {
		if v, ok := op[key]; ok && v != nil {
			return true
		}
	}
	return false
}

func opAddBlock(doc *Document, op Op, notes *[]string) error {
	beatID, ok := opString(op, "beat")
	if !ok {
		return errors.New("beat is required")
	}
	beat, _, err := findBeat(doc, beatID)
	if err != nil {
		return err
	}
	kind, ok := opString(op, "kind")
	if !ok {
		return errors.New("kind is required (prose|action|dialogue|shot|transition|note)")
	}
	if !BlockKindValid(kind) {
		return fmt.Errorf("unknown block kind %q (want prose|action|dialogue|shot|transition|note)", kind)
	}
	used := allIDs(doc)
	blk := Block{Kind: kind}
	if id, ok := opString(op, "id"); ok {
		if used[id] {
			return fmt.Errorf("block id %q is already in use", id)
		}
		blk.ID = id
	} else {
		blk.ID = pickID(blockIDPrefix(kind), used)
	}
	used[blk.ID] = true
	for key, dest := range map[string]*string{
		"character": &blk.Character, "parenthetical": &blk.Parenthetical, "text": &blk.Text,
	} {
		v, _, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		*dest = v
	}
	if intent, present, err := opStrVal(op, "intent"); err != nil {
		return err
	} else if present {
		if kind != KindDialogue {
			return errors.New("intent applies only to kind=dialogue")
		}
		blk.Intent = intent
	}
	if list, _, err := opStrList(op, "mentions"); err != nil {
		return err
	} else {
		blk.Mentions = list
	}
	if list, _, err := opStrList(op, "reveals"); err != nil {
		return err
	} else {
		blk.Reveals = list
	}
	if kind == KindShot {
		blk.Shot = &Shot{}
		if _, err := readShotFields(op, blk.Shot); err != nil {
			return err
		}
	} else if shotTouched(op) {
		return errors.New("framing/movement/durationSec/ref apply only to kind=shot")
	}
	idx, _, err := insertIndex(op, blockIDs(beat), "block")
	if err != nil {
		return err
	}
	beat.Blocks = insertAt(beat.Blocks, idx, blk)
	*notes = append(*notes, fmt.Sprintf("added %s block %s to %s", kind, blk.ID, beat.ID))
	return nil
}

func opUpdateBlock(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "block")
	if !ok {
		return errors.New("block is required")
	}
	blk, _, _, err := findBlock(doc, id)
	if err != nil {
		return err
	}
	if kind, present, err := opStrVal(op, "kind"); err != nil {
		return err
	} else if present {
		if !BlockKindValid(kind) {
			return fmt.Errorf("unknown block kind %q (want prose|action|dialogue|shot|transition|note)", kind)
		}
		blk.Kind = kind
		if kind == KindShot && blk.Shot == nil {
			blk.Shot = &Shot{}
		}
		if kind != KindShot {
			blk.Shot = nil
		}
		if kind != KindDialogue {
			blk.Intent = ""
		}
	}
	for key, dest := range map[string]*string{
		"character": &blk.Character, "parenthetical": &blk.Parenthetical, "text": &blk.Text,
	} {
		v, present, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		if present {
			*dest = v
		}
	}
	if intent, present, err := opStrVal(op, "intent"); err != nil {
		return err
	} else if present {
		if blk.Kind != KindDialogue {
			return errors.New("intent applies only to kind=dialogue")
		}
		blk.Intent = intent
	}
	if list, present, err := opStrList(op, "mentions"); err != nil {
		return err
	} else if present {
		blk.Mentions = list
	}
	if list, present, err := opStrList(op, "reveals"); err != nil {
		return err
	} else if present {
		blk.Reveals = list
	}
	if shotTouched(op) {
		if blk.Kind != KindShot {
			return errors.New("framing/movement/durationSec/ref apply only to kind=shot")
		}
		if blk.Shot == nil {
			blk.Shot = &Shot{}
		}
		if _, err := readShotFields(op, blk.Shot); err != nil {
			return err
		}
	}
	*notes = append(*notes, fmt.Sprintf("updated block %s", blk.ID))
	return nil
}

func opRemoveBlock(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "block")
	if !ok {
		return errors.New("block is required")
	}
	_, beat, _, err := findBlock(doc, id)
	if err != nil {
		return err
	}
	for ki := range beat.Blocks {
		if beat.Blocks[ki].ID == id {
			beat.Blocks = append(beat.Blocks[:ki], beat.Blocks[ki+1:]...)
			doc.idSet = nil
			*notes = append(*notes, fmt.Sprintf("removed block %s from %s", id, beat.ID))
			return nil
		}
	}
	return fmt.Errorf("block %q not found", id)
}
