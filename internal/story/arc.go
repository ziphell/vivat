package story

import (
	"fmt"
	"strings"
)

// ArcCore is the core constants (want / need / lie / truth) an arc sees: the
// arc inherits the character's core and may override single fields to phrase
// the arc's own version. effectiveArcCore resolves the merge; an override that
// differs from a set character-core field is reported as arc_core_conflict.
type ArcCore struct {
	Want  string
	Need  string
	Lie   string
	Truth string
}

// characterCore returns a character's core constants (zero value when the
// character is unknown).
func characterCore(doc *Document, id string) ArcCore {
	id = strings.TrimSpace(id)
	for i := range doc.Characters {
		c := &doc.Characters[i]
		if strings.TrimSpace(c.ID) == id {
			return ArcCore{Want: c.Want, Need: c.Need, Lie: c.Lie, Truth: c.Truth}
		}
	}
	return ArcCore{}
}

// effectiveArcCore merges an arc's fields over the character's core: empty arc
// fields inherit from the character.
func effectiveArcCore(doc *Document, a *Arc) ArcCore {
	core := characterCore(doc, a.Character)
	if v := strings.TrimSpace(a.Want); v != "" {
		core.Want = v
	}
	if v := strings.TrimSpace(a.Need); v != "" {
		core.Need = v
	}
	if v := strings.TrimSpace(a.Lie); v != "" {
		core.Lie = v
	}
	if v := strings.TrimSpace(a.Truth); v != "" {
		core.Truth = v
	}
	return core
}

// arcCoreOverrides lists the core fields the arc overrides with a value that
// differs from a non-empty character-core field (want / need / lie / truth).
func arcCoreOverrides(doc *Document, a *Arc) []string {
	core := characterCore(doc, a.Character)
	var out []string
	for _, f := range []struct{ name, arcVal, charVal string }{
		{"want", a.Want, core.Want},
		{"need", a.Need, core.Need},
		{"lie", a.Lie, core.Lie},
		{"truth", a.Truth, core.Truth},
	} {
		av, cv := strings.TrimSpace(f.arcVal), strings.TrimSpace(f.charVal)
		if av != "" && cv != "" && av != cv {
			out = append(out, fmt.Sprintf("%s %q overrides character core %q", f.name, av, cv))
		}
	}
	return out
}

// currentStateAt returns the character's effective dynamic state at the scene
// with the given index: the State entry anchored at or before that scene with
// the greatest discourse position (a scene anchor ranks before a beat anchor
// in the same scene; later beats win). It returns nil when no entry applies.
func currentStateAt(doc *Document, character string, sceneIndex int) *State {
	order := discourseOrder(doc)
	best := -1
	var bestPos [2]int
	for i := range doc.States {
		st := &doc.States[i]
		if strings.TrimSpace(st.Character) != character {
			continue
		}
		pos, ok := order[strings.TrimSpace(st.At)]
		if !ok || pos[0] > sceneIndex {
			continue
		}
		if best < 0 || pos[0] > bestPos[0] || (pos[0] == bestPos[0] && pos[1] >= bestPos[1]) {
			best = i
			bestPos = pos
		}
	}
	if best < 0 {
		// Series carry: the last state entry of an earlier episode applies until
		// this episode records a state change.
		if doc.Carry != nil {
			for i := range doc.Carry.States {
				st := &doc.Carry.States[i]
				if strings.TrimSpace(st.Character) == character {
					cp := *st
					return &cp
				}
			}
		}
		return nil
	}
	cp := doc.States[best]
	return &cp
}

// discourseOrder maps scene ids to (scene, -1) and beat ids to (scene, beat).
func discourseOrder(doc *Document) map[string][2]int {
	order := map[string][2]int{}
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		order[sc.ID] = [2]int{si, -1}
		for bi := range sc.Beats {
			order[sc.Beats[bi].ID] = [2]int{si, bi}
		}
	}
	return order
}
