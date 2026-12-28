package story

import (
	"os"
)

// SeriesScope is the series-wide view attached to a document that belongs to a
// series (json:"-"): which kernel events every episode of the series covers or
// omits. Kernel coverage (kernel_uncovered) is then graded for the series as a
// whole instead of one episode at a time — an event episode 2 adapts is not an
// omission of episode 1.
type SeriesScope struct {
	Series  string              `json:"series,omitempty"`
	Episode string              `json:"episode,omitempty"`
	Index   int                 `json:"index"`
	Total   int                 `json:"total"`
	Covered map[string][]string `json:"covered,omitempty"` // kernel event id → episode ids covering it
	Omitted map[string][]string `json:"omitted,omitempty"` // kernel event id → episode ids omitting it
}

func appendUniqueID(list []string, id string) []string {
	for _, v := range list {
		if v == id {
			return list
		}
	}
	return append(list, id)
}

// seriesScopeFromDocs builds the scope for episode index from the parsed
// episode documents (nil entries are skipped).
func seriesScopeFromDocs(series *Series, index int, docs []*Document) *SeriesScope {
	if series == nil || index < 0 || index >= len(series.Episodes) {
		return nil
	}
	scope := &SeriesScope{
		Series:  series.Name,
		Episode: series.Episodes[index].ID,
		Index:   index,
		Total:   len(series.Episodes),
		Covered: map[string][]string{},
		Omitted: map[string][]string{},
	}
	for i, doc := range docs {
		if doc == nil || i >= len(series.Episodes) {
			continue
		}
		epID := series.Episodes[i].ID
		for si := range doc.Scenes {
			sc := &doc.Scenes[si]
			for bi := range sc.Beats {
				for _, ev := range sc.Beats[bi].Covers {
					scope.Covered[ev] = appendUniqueID(scope.Covered[ev], epID)
				}
			}
		}
		for _, ev := range doc.Omits {
			scope.Omitted[ev] = appendUniqueID(scope.Omitted[ev], epID)
		}
	}
	return scope
}

// SeriesScopeForFile builds the series-wide coverage view for a script listed
// in a series.xml, or returns nil when the script does not belong to a series.
func SeriesScopeForFile(scriptFile string) *SeriesScope {
	series, seriesFile, idx, err := FindSeriesForFile(scriptFile)
	if err != nil || series == nil {
		return nil
	}
	docs := make([]*Document, len(series.Episodes))
	for i, ep := range series.Episodes {
		raw, rerr := os.ReadFile(SeriesEpisodePath(seriesFile, ep))
		if rerr != nil {
			continue
		}
		if d, perr := ParseDocumentXML(raw); perr == nil {
			docs[i] = d
		}
	}
	return seriesScopeFromDocs(series, idx, docs)
}
