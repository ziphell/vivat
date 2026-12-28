package story

import (
	"fmt"
	"os"
	"strings"
)

// SeriesOutlineEpisode is one episode line in `story series outline`: counts
// and estimated screen time without running the checks (series check reports
// issues). Exists is false when the episode's script.xml cannot be read, with
// Error carrying the reason.
type SeriesOutlineEpisode struct {
	Index      int     `json:"index"`
	ID         string  `json:"id"`
	Title      string  `json:"title,omitempty"`
	Path       string  `json:"path"`
	Exists     bool    `json:"exists"`
	Name       string  `json:"name,omitempty"`
	Revision   int     `json:"revision,omitempty"`
	Scenes     int     `json:"scenes,omitempty"`
	Beats      int     `json:"beats,omitempty"`
	Blocks     int     `json:"blocks,omitempty"`
	Characters int     `json:"characters,omitempty"`
	Facts      int     `json:"facts,omitempty"`
	Seconds    float64 `json:"seconds,omitempty"`
	Error      string  `json:"error,omitempty"`
}

// SeriesOutlineResult is the answer of `story series outline`.
type SeriesOutlineResult struct {
	Path         string                 `json:"path"`
	Name         string                 `json:"name,omitempty"`
	Revision     int                    `json:"revision"`
	Episodes     []SeriesOutlineEpisode `json:"episodes"`
	TotalScenes  int                    `json:"totalScenes"`
	TotalBeats   int                    `json:"totalBeats"`
	TotalBlocks  int                    `json:"totalBlocks"`
	TotalSeconds float64                `json:"totalSeconds"`
}

// SeriesOutlineFile loads a series manifest and outlines each episode.
func SeriesOutlineFile(arg string) (*SeriesOutlineResult, error) {
	file, _, err := ResolveSeriesSource(arg)
	if err != nil {
		return nil, err
	}
	series, lerr := LoadSeriesFile(file)
	if lerr != nil {
		return nil, lerr
	}
	if verr := series.Validate(); verr != nil {
		return nil, verr
	}
	return SeriesOutline(series, file), nil
}

// SeriesOutline maps a series to one line per episode (counts + estimated
// seconds), reading each script.xml but not running checks.
func SeriesOutline(series *Series, seriesFile string) *SeriesOutlineResult {
	res := &SeriesOutlineResult{Path: seriesFile, Name: series.Name, Revision: series.Revision, Episodes: []SeriesOutlineEpisode{}}
	for i, ep := range series.Episodes {
		line := SeriesOutlineEpisode{Index: i + 1, ID: ep.ID, Title: ep.Title, Path: SeriesEpisodePath(seriesFile, ep)}
		raw, rerr := os.ReadFile(line.Path)
		if rerr != nil {
			line.Error = rerr.Error()
			res.Episodes = append(res.Episodes, line)
			continue
		}
		doc, perr := ParseDocumentXML(raw)
		if perr != nil {
			line.Error = fmt.Sprintf("parse: %v", perr)
			res.Episodes = append(res.Episodes, line)
			continue
		}
		line.Exists = true
		line.Name = doc.Name
		line.Revision = doc.Revision
		counts := doc.Counts()
		line.Scenes, line.Beats, line.Blocks = counts.Scenes, counts.Beats, counts.Blocks
		line.Characters, line.Facts = counts.Characters, counts.Facts
		var sec float64
		for si := range doc.Scenes {
			sec += sceneEstimateSeconds(doc, &doc.Scenes[si])
		}
		line.Seconds = roundSec(sec)
		res.TotalScenes += line.Scenes
		res.TotalBeats += line.Beats
		res.TotalBlocks += line.Blocks
		res.TotalSeconds += line.Seconds
		res.Episodes = append(res.Episodes, line)
	}
	res.TotalSeconds = roundSec(res.TotalSeconds)
	return res
}

// SeriesGrepMatch is one text match inside an episode of a series.
type SeriesGrepMatch struct {
	Episode string `json:"episode"`
	Title   string `json:"title,omitempty"`
	GrepMatch
}

// SeriesGrepResult is the answer of `story series grep` across all episodes.
type SeriesGrepResult struct {
	Pattern   string            `json:"pattern"`
	Total     int               `json:"total"`
	Returned  int               `json:"returned"`
	Truncated bool              `json:"truncated,omitempty"`
	Matches   []SeriesGrepMatch `json:"matches"`
	// Skipped lists episodes whose script.xml could not be read or parsed.
	Skipped []string `json:"skipped,omitempty"`
}

// SeriesGrep runs Grep over every episode of a series in episode order and
// tags each match with its episode id.
func SeriesGrep(series *Series, seriesFile string, opts GrepOptions) (*SeriesGrepResult, error) {
	if series == nil {
		return nil, fmt.Errorf("nil series")
	}
	if strings.TrimSpace(opts.Pattern) == "" {
		return nil, fmt.Errorf("pattern is required")
	}
	if err := validateGrepWhat(opts.What); err != nil {
		return nil, err
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = defaultGrepLimit
	}
	if limit > maxGrepLimit {
		limit = maxGrepLimit
	}
	res := &SeriesGrepResult{Pattern: opts.Pattern, Matches: []SeriesGrepMatch{}}
	for _, ep := range series.Episodes {
		raw, rerr := os.ReadFile(SeriesEpisodePath(seriesFile, ep))
		if rerr != nil {
			res.Skipped = append(res.Skipped, ep.ID)
			continue
		}
		doc, perr := ParseDocumentXML(raw)
		if perr != nil {
			res.Skipped = append(res.Skipped, ep.ID)
			continue
		}
		epOpts := opts
		epOpts.Limit = limit
		epRes, gerr := Grep(doc, epOpts)
		if gerr != nil {
			if opts.Scene != "" && strings.Contains(gerr.Error(), "not found") {
				continue // this episode has no such scene
			}
			return nil, gerr
		}
		res.Total += epRes.Total
		for _, m := range epRes.Matches {
			if len(res.Matches) >= limit {
				break
			}
			res.Matches = append(res.Matches, SeriesGrepMatch{Episode: ep.ID, Title: ep.Title, GrepMatch: m})
		}
	}
	res.Returned = len(res.Matches)
	res.Truncated = res.Total > res.Returned
	return res, nil
}
