package story

import (
	"sort"
	"strings"
)

// POVMemory is one memory in a POV packet: authored (a Memory entry) or
// derived from a beat where the character was present in an earlier scene.
type POVMemory struct {
	At         string  `json:"at"`
	Scene      string  `json:"scene,omitempty"`
	Text       string  `json:"text"`
	Feeling    string  `json:"feeling,omitempty"`
	Salience   float64 `json:"salience,omitempty"`
	Distortion string  `json:"distortion,omitempty"`
	Event      string  `json:"event,omitempty"`
	Via        string  `json:"via,omitempty"`
	Derived    bool    `json:"derived,omitempty"`
}

const memoryStreamCap = 24

// memoryStreamAt returns the memories a character carries into the scene with
// the given index: authored Memory entries and derived memories (beats of
// earlier scenes where the character is present at the beat level — listed in
// beat.characters, or else speaking, the scene POV, or a witness of a beat
// that reveals a fact; an authored entry at the same beat replaces the derived
// one). Memories formed in the current scene or later are not included. The
// stream is chronological; when it exceeds 24 entries the most salient (then
// most recent) are kept.
func memoryStreamAt(doc *Document, character string, sceneIndex int) []POVMemory {
	type item struct {
		mem   POVMemory
		ep    int // 0 = this episode; negative = carried from an earlier one (earlier = smaller)
		scene int
		beat  int
	}
	order := map[string][2]int{}
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		order[sc.ID] = [2]int{si, -1}
		for bi := range sc.Beats {
			order[sc.Beats[bi].ID] = [2]int{si, bi}
		}
	}
	var items []item
	if doc.Carry != nil {
		// Series carry: memories from earlier episodes come before this episode's own.
		for ci := range doc.Carry.Memories {
			cm := &doc.Carry.Memories[ci]
			if strings.TrimSpace(cm.Character) != character {
				continue
			}
			mem := cm.Memory
			if mem.At != "" && cm.Episode != "" {
				mem.At = cm.Episode + "/" + mem.At
			}
			if mem.Salience == 0 {
				mem.Salience = 0.5
			}
			items = append(items, item{mem: mem, ep: -1000000 + ci, scene: 0, beat: 0})
		}
	}
	authored := map[string]bool{}
	for i := range doc.Memory {
		m := &doc.Memory[i]
		if strings.TrimSpace(m.Character) != character {
			continue
		}
		pos, ok := order[m.At]
		if !ok || pos[0] >= sceneIndex {
			continue
		}
		sal := m.Salience
		if sal == 0 {
			sal = 0.5
		}
		items = append(items, item{
			mem: POVMemory{
				At: m.At, Scene: doc.Scenes[pos[0]].ID, Text: m.Text, Feeling: m.Feeling,
				Salience: sal, Distortion: m.Distortion, Event: m.Event, Via: m.Via,
			},
			ep: 0, scene: pos[0], beat: pos[1],
		})
		authored[m.At] = true
	}
	for si := 0; si < sceneIndex && si < len(doc.Scenes); si++ {
		sc := &doc.Scenes[si]
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			if authored[beat.ID] {
				continue
			}
			if !beatHasCharacter(sc, beat, character) {
				continue
			}
			text := strings.TrimSpace(beat.Summary)
			if text == "" {
				for ki := range beat.Blocks {
					if t := strings.TrimSpace(beat.Blocks[ki].Text); t != "" {
						text = truncateRunes(t, 80)
						break
					}
				}
			}
			if text == "" {
				continue
			}
			items = append(items, item{
				mem: POVMemory{At: beat.ID, Scene: sc.ID, Text: text, Salience: 0.5, Derived: true},
				ep:  0, scene: si, beat: bi,
			})
		}
	}
	chrono := func(list []item) {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].ep != list[j].ep {
				return list[i].ep < list[j].ep
			}
			if list[i].scene != list[j].scene {
				return list[i].scene < list[j].scene
			}
			return list[i].beat < list[j].beat
		})
	}
	chrono(items)
	if len(items) > memoryStreamCap {
		ranked := make([]item, len(items))
		copy(ranked, items)
		sort.SliceStable(ranked, func(i, j int) bool {
			if ranked[i].mem.Salience != ranked[j].mem.Salience {
				return ranked[i].mem.Salience > ranked[j].mem.Salience
			}
			if ranked[i].ep != ranked[j].ep {
				return ranked[i].ep > ranked[j].ep
			}
			if ranked[i].scene != ranked[j].scene {
				return ranked[i].scene > ranked[j].scene
			}
			return ranked[i].beat > ranked[j].beat
		})
		ranked = ranked[:memoryStreamCap]
		chrono(ranked)
		items = ranked
	}
	out := make([]POVMemory, len(items))
	for i := range items {
		out[i] = items[i].mem
	}
	return out
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
