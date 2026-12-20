package timeline

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// CheckIssue is one problem found by CheckFile.
type CheckIssue struct {
	Severity string `json:"severity"` // error | warning
	Code     string `json:"code"`
	Message  string `json:"message"`
}

// CheckReport is the answer of `vivat timeline check`.
type CheckReport struct {
	OK       bool         `json:"ok"`
	Path     string       `json:"path"`
	Name     string       `json:"name,omitempty"`
	Revision int          `json:"revision"`
	Width    int          `json:"width"`
	Height   int          `json:"height"`
	FPS      float64      `json:"fps"`
	Duration float64      `json:"duration"`
	Tracks   int          `json:"tracks"`
	Clips    int          `json:"clips"`
	Items    int          `json:"items"`
	Markers  int          `json:"markers"`
	Masks    int          `json:"masks"`
	Issues   []CheckIssue `json:"issues"`
}

// CheckFile validates a timeline source file: TLML parse issues, overlapping
// items or clips on one track, and masks that point at a missing clip.
func CheckFile(arg string) *CheckReport {
	file, _, err := ResolveSource(arg)
	if err != nil {
		return &CheckReport{OK: false, Path: arg, Issues: []CheckIssue{{Severity: "error", Code: "path", Message: err.Error()}}}
	}
	report := &CheckReport{Path: file, OK: true, Issues: []CheckIssue{}}
	addIssue := func(severity, code, message string) {
		report.Issues = append(report.Issues, CheckIssue{Severity: severity, Code: code, Message: message})
		if severity == "error" {
			report.OK = false
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		addIssue("error", "read", err.Error())
		return report
	}
	doc, warnings, err := ParseTLML(string(data))
	if err != nil {
		addIssue("error", "parse", err.Error())
		return report
	}
	for _, w := range warnings {
		addIssue("warning", "parse-warning", w)
	}
	report.Name = doc.Name
	report.Revision = doc.Revision
	report.Width = doc.Width
	report.Height = doc.Height
	report.FPS = doc.FPS
	report.Duration = doc.Duration()
	report.Tracks = len(doc.Tracks)
	report.Markers = len(doc.Markers)
	report.Masks = len(doc.Masks)
	clipIDs := map[string]bool{}
	for ti, track := range doc.Tracks {
		report.Clips += len(track.Clips)
		report.Items += len(track.Overlays)
		for _, c := range track.Clips {
			clipIDs[c.ID] = true
		}
		// clips on one track must not overlap
		clips := append([]Clip(nil), track.Clips...)
		sort.SliceStable(clips, func(i, j int) bool { return clips[i].At < clips[j].At })
		for i := 1; i < len(clips); i++ {
			if clips[i].At < clips[i-1].At+clips[i-1].For-1e-6 {
				addIssue("error", "clip-overlap", fmt.Sprintf("track %d (%s): clip %s overlaps %s", ti, track.ID, clips[i].ID, clips[i-1].ID))
			}
		}
		// items on one item track must not overlap
		if itemTrackKind(track.Kind) == "caption" || track.Kind == "caption" || track.Kind == "text" || track.Kind == "graphics" {
			items := append([]Overlay(nil), track.Overlays...)
			sort.SliceStable(items, func(i, j int) bool { return items[i].At < items[j].At })
			for i := 1; i < len(items); i++ {
				if items[i].At < items[i-1].At+items[i-1].For-1e-6 {
					addIssue("error", "item-overlap", fmt.Sprintf("%s already has %s at %.2f–%.2fs; items on one track cannot overlap (this one: %s at %.2f–%.2fs)",
						track.ID, items[i-1].ID, items[i-1].At, items[i-1].At+items[i-1].For, items[i].ID, items[i].At, items[i].At+items[i].For))
				}
			}
		}
	}
	for _, m := range doc.Masks {
		if !clipIDs[m.ClipID] {
			addIssue("error", "mask-clip-missing", fmt.Sprintf("mask %s points at clip %s, which does not exist", m.ID, m.ClipID))
		}
	}
	checkFont := func(where string, style map[string]any) {
		raw, _ := style["fontFamily"].(string)
		if strings.TrimSpace(raw) == "" {
			return
		}
		if IsRestrictedFontFamily(raw) {
			addIssue("error", "restricted-font", where+": "+RestrictedFontError(raw))
			return
		}
		if ProjectFontIDOf(raw) == "" {
			addIssue("error", "bad-font-family", where+": "+ProjectFontError(raw))
		}
	}
	for ti, track := range doc.Tracks {
		checkFont(fmt.Sprintf("track %d (%s)", ti, track.ID), track.Style)
		for oi, ov := range track.Overlays {
			checkFont(fmt.Sprintf("overlay %s", ov.ID), ov.Style)
			_ = oi
		}
	}
	return report
}
