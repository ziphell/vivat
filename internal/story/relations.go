package story

import (
	"sort"
	"strings"
)

// POVRelation is one relationship stance in a POV packet: the character's
// effective relation toward To at the scene (kind + stance text).
type POVRelation struct {
	To     string `json:"to"`
	Name   string `json:"name,omitempty"`
	At     string `json:"at,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Stance string `json:"stance,omitempty"`
}

// currentRelationsAt returns the character's effective relations at the scene
// with the given index: for each counterpart the latest Relation with From ==
// character anchored at or before the scene (empty At = from the start; a
// later position wins). Sorted by counterpart id.
func currentRelationsAt(doc *Document, character string, sceneIndex int) []POVRelation {
	order := discourseOrder(doc)
	names := map[string]string{}
	for i := range doc.Characters {
		names[strings.TrimSpace(doc.Characters[i].ID)] = doc.Characters[i].Name
	}
	type pick struct {
		rel *Relation
		pos [2]int
		ok  bool
	}
	best := map[string]pick{}
	for i := range doc.Relations {
		r := &doc.Relations[i]
		if strings.TrimSpace(r.From) != character {
			continue
		}
		pos := [2]int{-1, -1}
		if at := strings.TrimSpace(r.At); at != "" {
			p, ok := order[at]
			if !ok || p[0] > sceneIndex {
				continue
			}
			pos = p
		}
		to := strings.TrimSpace(r.To)
		cur, exists := best[to]
		if !exists || !cur.ok || pos[0] > cur.pos[0] || (pos[0] == cur.pos[0] && pos[1] >= cur.pos[1]) {
			best[to] = pick{rel: r, pos: pos, ok: true}
		}
	}
	// Series carry: relations from earlier episodes apply where this episode has
	// no entry at or before the scene yet.
	if doc.Carry != nil {
		for i := range doc.Carry.Relations {
			r := &doc.Carry.Relations[i]
			if strings.TrimSpace(r.From) != character {
				continue
			}
			to := strings.TrimSpace(r.To)
			if _, exists := best[to]; exists {
				continue
			}
			best[to] = pick{rel: r, pos: [2]int{-1, -1}, ok: true}
		}
	}
	out := make([]POVRelation, 0, len(best))
	for to, p := range best {
		out = append(out, POVRelation{
			To: to, Name: names[to], At: strings.TrimSpace(p.rel.At), Kind: p.rel.Kind, Stance: p.rel.Stance,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].To < out[j].To })
	return out
}

func findRelation(doc *Document, from, to, at string) (*Relation, int, error) {
	for i := range doc.Relations {
		r := &doc.Relations[i]
		if strings.TrimSpace(r.From) == from && strings.TrimSpace(r.To) == to && strings.TrimSpace(r.At) == at {
			return r, i, nil
		}
	}
	return nil, -1, fmtRelationNotFound(from, to, at)
}

func fmtRelationNotFound(from, to, at string) error {
	where := "from the start"
	if at != "" {
		where = "at " + at
	}
	return &relationNotFound{from: from, to: to, where: where}
}

type relationNotFound struct{ from, to, where string }

func (e *relationNotFound) Error() string {
	return "relation " + e.from + " → " + e.to + " (" + e.where + ") not found"
}
