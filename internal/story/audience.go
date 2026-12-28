package story

import "strings"

// AudienceFact is one fact the audience has been told by a point in the
// discourse: a public fact (At empty) or a fact disclosed on the page
// (block.reveals) at the beat At.
type AudienceFact struct {
	Fact string `json:"fact"`
	Text string `json:"text"`
	At   string `json:"at,omitempty"`
}

// audienceFactsAt returns the facts the audience knows at a discourse position
// [scene index, beat index] (beat -1 = the start of the scene, before any of
// its blocks): public facts plus facts disclosed by block.reveals in scenes /
// beats at or before the position. Ordered like doc.Facts. The audience ledger
// is derived — there is nothing extra to author; block.reveals is the record.
func audienceFactsAt(doc *Document, pos [2]int) []AudienceFact {
	revealed := map[string]string{}
	for si := 0; si < len(doc.Scenes) && si <= pos[0]; si++ {
		sc := &doc.Scenes[si]
		for bi := range sc.Beats {
			if si == pos[0] && (pos[1] < 0 || bi > pos[1]) {
				break
			}
			beat := &sc.Beats[bi]
			for ki := range beat.Blocks {
				for _, fid := range beat.Blocks[ki].Reveals {
					if _, ok := revealed[fid]; !ok {
						revealed[fid] = beat.ID
					}
				}
			}
		}
	}
	carried := map[string]AudienceFact{}
	if doc.Carry != nil {
		for i := range doc.Carry.Audience {
			af := doc.Carry.Audience[i]
			carried[af.Fact] = af
		}
	}
	facts := doc.effectiveFacts()
	out := make([]AudienceFact, 0, len(facts))
	for fi := range facts {
		f := &facts[fi]
		if f.Public {
			out = append(out, AudienceFact{Fact: f.ID, Text: f.Text})
			continue
		}
		if at, ok := revealed[strings.TrimSpace(f.ID)]; ok {
			out = append(out, AudienceFact{Fact: f.ID, Text: f.Text, At: at})
			continue
		}
		// Series carry: the audience learned it in an earlier episode.
		if af, ok := carried[strings.TrimSpace(f.ID)]; ok {
			out = append(out, AudienceFact{Fact: f.ID, Text: f.Text, At: af.At})
		}
	}
	return out
}

// audienceIronyAt returns the audience-known facts (non-public) a character
// does not know at the given position: the dramatic-irony / suspense points
// (the audience knows something the character does not yet).
func audienceIronyAt(doc *Document, order map[string][2]int, character string, pos [2]int) []AudienceFact {
	startKnown := knownFactSetAtPosition(doc, order, character, pos)
	var out []AudienceFact
	for _, af := range audienceFactsAt(doc, pos) {
		if af.At == "" {
			continue // public
		}
		if !startKnown[af.Fact] {
			out = append(out, af)
		}
	}
	return out
}
