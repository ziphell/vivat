package story

import (
	"fmt"
	"os"
)

// SeriesEpisodeReport is one episode's summary inside a series check.
type SeriesEpisodeReport struct {
	ID       string  `json:"id"`
	Path     string  `json:"path"`
	Title    string  `json:"title,omitempty"`
	OK       bool    `json:"ok"`
	Scenes   int     `json:"scenes,omitempty"`
	Beats    int     `json:"beats,omitempty"`
	Blocks   int     `json:"blocks,omitempty"`
	Seconds  float64 `json:"seconds,omitempty"`
	Errors   int     `json:"errors,omitempty"`
	Warnings int     `json:"warnings,omitempty"`
}

// SeriesCheckReport is the answer of `vivat story series check`: every episode
// checked in order with the carry of the episodes before it (the same carry a
// writer gets when loading that episode), aggregated.
type SeriesCheckReport struct {
	OK           bool                  `json:"ok"`
	Path         string                `json:"path"`
	Name         string                `json:"name,omitempty"`
	Revision     int                   `json:"revision"`
	Episodes     []SeriesEpisodeReport `json:"episodes"`
	TotalSeconds float64               `json:"totalSeconds"`
	Errors       int                   `json:"errors"`
	Warnings     int                   `json:"warnings"`
	Issues       []CheckIssue          `json:"issues"`
}

// CheckSeriesFile loads a series manifest and checks each episode in order.
// Earlier episodes' ending ledgers carry into later ones (SeriesCarry), so a
// leak check in episode N knows what episode 1..N-1 established.
func CheckSeriesFile(arg string) *SeriesCheckReport {
	report := &SeriesCheckReport{Path: arg, Episodes: []SeriesEpisodeReport{}, Issues: []CheckIssue{}}
	addIssue := func(severity, code, message, episode string) {
		report.Issues = append(report.Issues, CheckIssue{Severity: severity, Code: code, Message: message, Episode: episode})
		if severity == "error" {
			report.OK = false
		}
	}
	file, _, err := ResolveSeriesSource(arg)
	if err != nil {
		addIssue("error", "path", err.Error(), "")
		return report
	}
	report.Path = file
	raw, rerr := os.ReadFile(file)
	if rerr != nil {
		addIssue("error", "read", rerr.Error(), "")
		return report
	}
	series, perr := ParseSeriesXML(raw)
	if perr != nil {
		addIssue("error", "parse", fmt.Sprintf("parse %s: %v", file, perr), "")
		return report
	}
	report.Name = series.Name
	report.Revision = series.Revision
	if verr := series.Validate(); verr != nil {
		addIssue("error", "invalid", verr.Error(), "")
		return report
	}
	report.OK = true
	if len(series.Episodes) == 0 {
		addIssue("error", "series_empty",
			"series has no episodes (empty document); add one with add_episode before checking", "")
	}

	// Parse every episode first: the series-wide scope (kernel coverage across
	// all episodes) is built from them.
	docs := make([]*Document, len(series.Episodes))
	loadErrs := make([]error, len(series.Episodes))
	parseErrs := make([]error, len(series.Episodes))
	for i, ep := range series.Episodes {
		raw, rerr := os.ReadFile(SeriesEpisodePath(file, ep))
		if rerr != nil {
			loadErrs[i] = rerr
			continue
		}
		d, perr := ParseDocumentXML(raw)
		if perr != nil {
			parseErrs[i] = perr
			continue
		}
		docs[i] = d
	}
	scope := seriesScopeFromDocs(series, 0, docs)
	b := newCarryBuilder(series.Name)
	for i, ep := range series.Episodes {
		epRep := SeriesEpisodeReport{ID: ep.ID, Path: SeriesEpisodePath(file, ep), Title: ep.Title}
		if err := loadErrs[i]; err != nil {
			addIssue("error", "series_episode_missing", fmt.Sprintf("episode %s: %v", ep.ID, err), ep.ID)
			epRep.Errors = 1
			report.Episodes = append(report.Episodes, epRep)
			continue
		}
		if err := parseErrs[i]; err != nil {
			addIssue("error", "series_episode_invalid", fmt.Sprintf("episode %s: parse %s: %v", ep.ID, epRep.Path, err), ep.ID)
			epRep.Errors = 1
			report.Episodes = append(report.Episodes, epRep)
			continue
		}
		doc := docs[i]
		attachKernelFacts(doc, epRep.Path)
		doc.Carry = b.snapshot(ep.ID)
		if scope != nil {
			epScope := *scope
			epScope.Episode = ep.ID
			epScope.Index = i
			doc.SeriesScope = &epScope
		}
		cr := Check(doc, epRep.Path)
		epRep.OK = cr.OK
		epRep.Scenes, epRep.Beats, epRep.Blocks = cr.Scenes, cr.Beats, cr.Blocks
		if cr.Runtime != nil {
			epRep.Seconds = cr.Runtime.TotalSeconds
		}
		report.TotalSeconds += epRep.Seconds
		for _, is := range cr.Issues {
			is.Episode = ep.ID
			report.Issues = append(report.Issues, is)
			if is.Severity == "error" {
				report.OK = false
				epRep.Errors++
			} else {
				epRep.Warnings++
			}
		}
		report.Episodes = append(report.Episodes, epRep)
		b.addEpisode(ep.ID, doc)
	}
	report.TotalSeconds = roundSec(report.TotalSeconds)
	for _, is := range report.Issues {
		if is.Severity == "error" {
			report.Errors++
		} else {
			report.Warnings++
		}
	}
	return report
}
