package story

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// SeriesCarry is the continuity an episode inherits from the episodes before
// it in a series: what each character knows, their last dynamic state,
// relations, memory stream, and what the audience has already been told.
// LoadFile attaches it to Document.Carry when the script belongs to a series
// (series.xml beside it or in its parent directory listing it); ledger lookups
// then treat carried entries as effective from the start of the episode.
type SeriesCarry struct {
	Series    string             `json:"series,omitempty"`
	Episode   string             `json:"episode,omitempty"`
	Prior     []string           `json:"prior,omitempty"`
	Facts     []Fact             `json:"facts,omitempty"`
	Knowledge []CarriedKnowledge `json:"knowledge,omitempty"`
	States    []State            `json:"states,omitempty"`
	Relations []Relation         `json:"relations,omitempty"`
	Memories  []CarriedMemory    `json:"memories,omitempty"`
	Audience  []AudienceFact     `json:"audience,omitempty"`
}

// CarriedKnowledge is one non-public fact a character knows at the end of a
// prior episode.
type CarriedKnowledge struct {
	Character string `json:"character"`
	Fact      string `json:"fact"`
	FactText  string `json:"factText,omitempty"`
	Belief    string `json:"belief,omitempty"`
	Via       string `json:"via,omitempty"`
	Episode   string `json:"episode"`
}

// CarriedMemory is one memory (authored or derived) from a prior episode.
type CarriedMemory struct {
	Character string    `json:"character"`
	Episode   string    `json:"episode"`
	Memory    POVMemory `json:"memory"`
}

type carryBuilder struct {
	series    string
	prior     []string
	facts     map[string]Fact
	knowledge map[string]CarriedKnowledge
	states    map[string]State
	relations map[string]Relation
	memories  map[string][]CarriedMemory
	audience  map[string]AudienceFact
}

func newCarryBuilder(series string) *carryBuilder {
	return &carryBuilder{
		series:    series,
		facts:     map[string]Fact{},
		knowledge: map[string]CarriedKnowledge{},
		states:    map[string]State{},
		relations: map[string]Relation{},
		memories:  map[string][]CarriedMemory{},
		audience:  map[string]AudienceFact{},
	}
}

// addEpisode folds one finished episode's ending ledgers into the carry. The
// document's own carry (if any) is ignored: only what this episode itself
// resolves counts.
func (b *carryBuilder) addEpisode(id string, doc *Document) {
	if doc == nil {
		return
	}
	if doc.Carry != nil {
		d := *doc
		d.Carry = nil
		doc = &d
	}
	order := discourseOrder(doc)
	endPos := [2]int{len(doc.Scenes), -1}

	// Knowledge: non-public facts each character knows by the end of the episode.
	chars := map[string]bool{}
	for i := range doc.Knowledge {
		if c := strings.TrimSpace(doc.Knowledge[i].Character); c != "" {
			chars[c] = true
		}
	}
	for i := range doc.Characters {
		chars[strings.TrimSpace(doc.Characters[i].ID)] = true
	}
	// Facts the episode declares travel with the carry too, so a later episode
	// resolves facts it did not re-declare itself.
	for i := range doc.Facts {
		f := &doc.Facts[i]
		if fid := strings.TrimSpace(f.ID); fid != "" {
			b.facts[fid] = Fact{ID: fid, Text: f.Text, Public: f.Public}
		}
	}
	for c := range chars {
		for _, kf := range knownFactsAtPositionWith(doc, order, c, endPos) {
			if kf.Public {
				continue
			}
			b.knowledge[c+"\x00"+kf.Fact] = CarriedKnowledge{
				Character: c, Fact: kf.Fact, FactText: kf.Text, Belief: kf.Belief, Via: kf.Via, Episode: id,
			}
		}
	}

	// State: the last effective state entry per character.
	stateChars := map[string]bool{}
	for i := range doc.States {
		stateChars[strings.TrimSpace(doc.States[i].Character)] = true
	}
	for c := range stateChars {
		if st := currentStateAt(doc, c, len(doc.Scenes)-1); st != nil {
			cp := *st
			cp.At = id
			b.states[c] = cp
		}
	}

	// Relations: the latest effective stance per (from, to) pair.
	seenFrom := map[string]bool{}
	for i := range doc.Relations {
		seenFrom[strings.TrimSpace(doc.Relations[i].From)] = true
	}
	for from := range seenFrom {
		for _, rel := range currentRelationsAt(doc, from, len(doc.Scenes)-1) {
			b.relations[from+"\x00"+rel.To] = Relation{
				From: from, To: rel.To, At: id, Kind: rel.Kind, Stance: rel.Stance,
			}
		}
	}

	// Memories: the stream each character carries out of the episode.
	memChars := map[string]bool{}
	for i := range doc.Characters {
		if c := strings.TrimSpace(doc.Characters[i].ID); c != "" {
			memChars[c] = true
		}
	}
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		if p := strings.TrimSpace(sc.POV); p != "" {
			memChars[p] = true
		}
		for _, c := range sc.Characters {
			if c = strings.TrimSpace(c); c != "" {
				memChars[c] = true
			}
		}
	}
	for i := range doc.Memory {
		if c := strings.TrimSpace(doc.Memory[i].Character); c != "" {
			memChars[c] = true
		}
	}
	for c := range memChars {
		for _, m := range memoryStreamAt(doc, c, len(doc.Scenes)) {
			b.memories[c] = append(b.memories[c], CarriedMemory{Character: c, Episode: id, Memory: m})
		}
	}

	// Audience: non-public facts disclosed on the page in this episode.
	for _, af := range audienceFactsAt(doc, endPos) {
		if af.At == "" {
			continue // public
		}
		if _, ok := b.audience[af.Fact]; !ok {
			b.audience[af.Fact] = AudienceFact{Fact: af.Fact, Text: af.Text, At: id}
		}
	}
	b.prior = append(b.prior, id)
}

// snapshot materializes the accumulated carry for the given episode id.
func (b *carryBuilder) snapshot(episodeID string) *SeriesCarry {
	c := &SeriesCarry{Series: b.series, Episode: episodeID, Prior: append([]string(nil), b.prior...)}
	if len(c.Prior) == 0 {
		c.Prior = nil
	}
	keys := make([]string, 0, len(b.knowledge))
	for k := range b.knowledge {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c.Knowledge = append(c.Knowledge, b.knowledge[k])
	}
	factKeys := make([]string, 0, len(b.facts))
	for k := range b.facts {
		factKeys = append(factKeys, k)
	}
	sort.Strings(factKeys)
	for _, k := range factKeys {
		c.Facts = append(c.Facts, b.facts[k])
	}
	chars := make([]string, 0, len(b.states))
	for k := range b.states {
		chars = append(chars, k)
	}
	sort.Strings(chars)
	for _, k := range chars {
		c.States = append(c.States, b.states[k])
	}
	keys = keys[:0]
	for k := range b.relations {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c.Relations = append(c.Relations, b.relations[k])
	}
	chars = chars[:0]
	for k := range b.memories {
		chars = append(chars, k)
	}
	sort.Strings(chars)
	for _, k := range chars {
		c.Memories = append(c.Memories, b.memories[k]...)
	}
	keys = keys[:0]
	for k := range b.audience {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c.Audience = append(c.Audience, b.audience[k])
	}
	return c
}

// samePath reports whether two paths point at the same file (cleaned absolute
// comparison, case-insensitive as a fallback for Windows).
func samePath(a, b string) bool {
	aa, err := filepath.Abs(a)
	if err != nil {
		return false
	}
	bb, err := filepath.Abs(b)
	if err != nil {
		return false
	}
	aa, bb = filepath.Clean(aa), filepath.Clean(bb)
	return aa == bb || strings.EqualFold(aa, bb)
}

// FindSeriesForFile looks for the series manifest that lists scriptFile:
// series.xml next to the script or in its parent directory. It returns the
// series, the manifest file and the episode index, or nil when the script is
// not part of a series.
func FindSeriesForFile(scriptFile string) (*Series, string, int, error) {
	abs, err := filepath.Abs(scriptFile)
	if err != nil {
		return nil, "", -1, err
	}
	dir := filepath.Dir(abs)
	candidates := []string{
		filepath.Join(dir, DefaultSeriesFile),
		filepath.Join(filepath.Dir(dir), DefaultSeriesFile),
	}
	for i, cand := range candidates {
		if i == 1 && filepath.Clean(candidates[0]) == filepath.Clean(cand) {
			continue
		}
		if _, serr := os.Stat(cand); serr != nil {
			continue
		}
		s, lerr := LoadSeriesFile(cand)
		if lerr != nil {
			continue
		}
		for idx, ep := range s.Episodes {
			if samePath(SeriesEpisodePath(cand, ep), abs) {
				return s, cand, idx, nil
			}
		}
	}
	return nil, "", -1, nil
}

// SeriesCarryForFile builds the carry for a script file that belongs to a
// series, or returns nil when the script is not part of a series.
func SeriesCarryForFile(scriptFile string) (*SeriesCarry, error) {
	series, seriesFile, idx, err := FindSeriesForFile(scriptFile)
	if err != nil || series == nil {
		return nil, err
	}
	b := newCarryBuilder(series.Name)
	for _, ep := range series.Episodes[:idx] {
		epFile := SeriesEpisodePath(seriesFile, ep)
		raw, rerr := os.ReadFile(epFile)
		if rerr != nil {
			return nil, fmt.Errorf("series carry: episode %s: %w", ep.ID, rerr)
		}
		doc, perr := ParseDocumentXML(raw)
		if perr != nil {
			return nil, fmt.Errorf("series carry: episode %s: %w", ep.ID, perr)
		}
		b.addEpisode(ep.ID, doc)
	}
	return b.snapshot(series.Episodes[idx].ID), nil
}
