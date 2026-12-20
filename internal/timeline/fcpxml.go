package timeline

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// FcpxmlOptions configures ToFcpxml.
type FcpxmlOptions struct {
	// FileFor maps a clip source (relative, absolute, asset:) to the path/URL
	// written into the media-rep. Defaults to ResolveSrc("", src) / file path.
	FileFor   func(src string) string
	EventName string
}

type fcpxmlRate struct{ num, den int }

func fcpxmlFrameRate(fps float64) fcpxmlRate {
	switch {
	case math.Abs(fps-23.976) < 0.01:
		return fcpxmlRate{1001, 24000}
	case math.Abs(fps-29.97) < 0.01:
		return fcpxmlRate{1001, 30000}
	case math.Abs(fps-59.94) < 0.01:
		return fcpxmlRate{1001, 60000}
	default:
		return fcpxmlRate{1, int(math.Max(1, math.Round(fps)))}
	}
}

func gcdInt(a, b int) int {
	if b == 0 {
		if a < 0 {
			return -a
		}
		return a
	}
	return gcdInt(b, a%b)
}

// fcpxmlClock renders a moment as FCPXML time, rounded to the timeline frame.
func fcpxmlClock(seconds float64, rate fcpxmlRate) string {
	frames := int(math.Max(0, math.Round(seconds*float64(rate.den)/float64(rate.num))))
	if frames == 0 {
		return "0s"
	}
	divisor := gcdInt(frames*rate.num, rate.den)
	num := frames * rate.num / divisor
	den := rate.den / divisor
	if den == 1 {
		return fmt.Sprintf("%ds", num)
	}
	return fmt.Sprintf("%d/%ds", num, den)
}

var fcpxmlScheme = regexp.MustCompile(`^[a-zA-Z]+://`)

func fcpxmlFileURL(path string) string {
	if fcpxmlScheme.MatchString(path) {
		return path
	}
	p := strings.ReplaceAll(path, `\`, "/")
	p = strings.TrimLeft(p, "/")
	parts := strings.Split(p, "/")
	out := make([]string, len(parts))
	for i, part := range parts {
		if i == 0 && len(part) == 2 && part[1] == ':' {
			out[i] = part
			continue
		}
		out[i] = url.PathEscape(part)
	}
	return "file:///" + strings.Join(out, "/")
}

type fcpxmlAsset struct {
	ID       string
	Src      string
	Name     string
	Duration float64
	HasVideo bool
	HasAudio bool
}

type fcpxmlSegment struct {
	Start    float64
	Duration float64
	Clip     *Clip
}

var fcpxmlImageRe = regexp.MustCompile(`(?i)\.(png|jpe?g|webp|gif|avif|bmp|tiff?)$`)
var fcpxmlVideoRe = regexp.MustCompile(`(?i)\.(mp4|mov|m4v|webm|mkv)$`)

func fcpxmlNameOf(path string) string {
	base := path
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		base = path[i+1:]
	}
	return base
}

func fcpxmlEscape(value string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(value)
}

func fcpxmlSpine(doc *Document, total float64) []fcpxmlSegment {
	segments := make([]fcpxmlSegment, 0)
	cursor := 0.0
	var base *Track
	for ti := range doc.Tracks {
		if doc.Tracks[ti].Kind == "video" {
			base = &doc.Tracks[ti]
			break
		}
	}
	clips := []Clip{}
	if base != nil {
		clips = append(clips, base.Clips...)
		sort.SliceStable(clips, func(i, j int) bool { return clips[i].At < clips[j].At })
	}
	for i := range clips {
		clip := clips[i]
		start := math.Max(cursor, clip.At)
		end := clip.At + clip.For
		if end-start <= 1e-6 {
			continue
		}
		if start > cursor+1e-6 {
			segments = append(segments, fcpxmlSegment{Start: cursor, Duration: start - cursor})
		}
		c := clip
		segments = append(segments, fcpxmlSegment{Start: start, Duration: end - start, Clip: &c})
		cursor = end
	}
	if cursor < total-1e-6 {
		segments = append(segments, fcpxmlSegment{Start: cursor, Duration: total - cursor})
	}
	if len(segments) == 0 {
		segments = append(segments, fcpxmlSegment{Start: 0, Duration: math.Max(total, 0.1)})
	}
	return segments
}

// ToFcpxml renders the document as an FCPXML 1.9 interchange file (first video
// track = spine; other video tracks and audio tracks = connected clips; holes =
// gap elements; speed/freeze clips get a timeMap). Transitions, overlays,
// effects, fades and volume stay in the vivat document.
func ToFcpxml(doc *Document, options FcpxmlOptions) string {
	fps := doc.FPS
	if fps <= 0 {
		fps = 30
	}
	rate := fcpxmlFrameRate(fps)
	total := math.Max(0.1, doc.Duration())
	fileFor := options.FileFor
	if fileFor == nil {
		fileFor = func(src string) string { return ResolveSrc("", src) }
	}

	assets := map[string]*fcpxmlAsset{}
	assetOrder := make([]string, 0)
	nextID := 2
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		for ci := range track.Clips {
			clip := &track.Clips[ci]
			needed := clip.In + clip.For
			if clip.Freeze {
				needed = clip.In + 1/math.Max(1, fps)
			}
			if existing, ok := assets[clip.Src]; ok {
				if needed > existing.Duration {
					existing.Duration = needed
				}
				if track.Kind == "video" {
					existing.HasVideo = true
					if !fcpxmlImageRe.MatchString(clip.Src) {
						existing.HasAudio = true
					}
				} else {
					existing.HasAudio = true
				}
				continue
			}
			asset := &fcpxmlAsset{
				ID: fmt.Sprintf("r%d", nextID), Src: clip.Src, Name: fcpxmlNameOf(clip.Src), Duration: needed,
				HasVideo: track.Kind == "video",
				HasAudio: track.Kind != "video" || !fcpxmlImageRe.MatchString(clip.Src),
			}
			assets[clip.Src] = asset
			assetOrder = append(assetOrder, clip.Src)
			nextID++
		}
	}
	segments := fcpxmlSpine(doc, total)

	type connectedClip struct {
		clip *Clip
		lane int
	}
	connected := map[int][]connectedClip{}
	attach := func(clip *Clip, lane int) {
		for i := range segments {
			seg := &segments[i]
			if clip.At >= seg.Start-1e-6 && clip.At < seg.Start+seg.Duration-1e-6 {
				connected[i] = append(connected[i], connectedClip{clip: clip, lane: lane})
				return
			}
		}
	}
	videoTracks := make([]*Track, 0)
	for ti := range doc.Tracks {
		if doc.Tracks[ti].Kind == "video" {
			videoTracks = append(videoTracks, &doc.Tracks[ti])
		}
	}
	for index, track := range videoTracks {
		if index == 0 || track.Hidden {
			continue
		}
		for ci := range track.Clips {
			attach(&track.Clips[ci], (index-1)+1)
		}
	}
	audioIndex := 0
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		if track.Kind != "audio" {
			continue
		}
		for ci := range track.Clips {
			attach(&track.Clips[ci], -(audioIndex + 1))
		}
		audioIndex++
	}

	clipElement := func(clip *Clip, attributes []string, indent string, children []string) string {
		hasChildren := len(children) > 0
		speed := ClipSpeed(clip)
		if !clip.Freeze && speed == 1 {
			if !hasChildren {
				return fmt.Sprintf("%s<asset-clip %s/>", indent, strings.Join(attributes, " "))
			}
			lines := []string{fmt.Sprintf("%s<asset-clip %s>", indent, strings.Join(attributes, " "))}
			lines = append(lines, children...)
			lines = append(lines, indent+"</asset-clip>")
			return strings.Join(lines, "\n")
		}
		lines := []string{
			fmt.Sprintf("%s<asset-clip %s>", indent, strings.Join(attributes, " ")),
			indent + "  <timeMap>",
			indent + `    <timept time="0s" value="0s" interp="linear"/>`,
		}
		if clip.Freeze {
			lines = append(lines, fmt.Sprintf(`%s    <timept time="%s" value="0s" interp="linear"/>`, indent, fcpxmlClock(clip.For, rate)))
		} else {
			lines = append(lines, fmt.Sprintf(`%s    <timept time="%s" value="%s" interp="linear"/>`, indent, fcpxmlClock(clip.For, rate), fcpxmlClock(clip.For*speed, rate)))
		}
		lines = append(lines, indent+"  </timeMap>")
		lines = append(lines, children...)
		lines = append(lines, indent+"</asset-clip>")
		return strings.Join(lines, "\n")
	}
	assetName := func(src string) string {
		if a, ok := assets[src]; ok && a.Name != "" {
			return a.Name
		}
		return fcpxmlNameOf(src)
	}
	assetRef := func(src string) string {
		if a, ok := assets[src]; ok {
			return a.ID
		}
		return ""
	}
	connectedTag := func(cc connectedClip, seg fcpxmlSegment, indent string) string {
		a := assets[cc.clip.Src]
		inner := []string{
			fmt.Sprintf(`ref="%s"`, assetRef(cc.clip.Src)),
			fmt.Sprintf(`lane="%d"`, cc.lane),
			fmt.Sprintf(`offset="%s"`, fcpxmlClock(cc.clip.At-seg.Start, rate)),
			fmt.Sprintf(`start="%s"`, fcpxmlClock(cc.clip.In, rate)),
			fmt.Sprintf(`duration="%s"`, fcpxmlClock(cc.clip.For, rate)),
			fmt.Sprintf(`name="%s"`, fcpxmlEscape(assetName(cc.clip.Src))),
		}
		if a == nil || !a.HasVideo {
			inner = append(inner, `audioRole="dialogue"`)
		}
		return clipElement(cc.clip, inner, indent, nil)
	}

	spineParts := make([]string, 0, len(segments))
	for i, seg := range segments {
		children := append([]connectedClip(nil), connected[i]...)
		sort.SliceStable(children, func(a, b int) bool { return children[a].lane > children[b].lane })
		if seg.Clip == nil {
			gap := []string{
				fmt.Sprintf(`offset="%s"`, fcpxmlClock(seg.Start, rate)),
				`start="0s"`,
				fmt.Sprintf(`duration="%s"`, fcpxmlClock(seg.Duration, rate)),
			}
			if len(children) == 0 {
				spineParts = append(spineParts, fmt.Sprintf("            <gap %s/>", strings.Join(gap, " ")))
				continue
			}
			lines := []string{fmt.Sprintf("            <gap %s>", strings.Join(gap, " "))}
			for _, cc := range children {
				lines = append(lines, connectedTag(cc, seg, "              "))
			}
			lines = append(lines, "            </gap>")
			spineParts = append(spineParts, strings.Join(lines, "\n"))
			continue
		}
		attributes := []string{
			fmt.Sprintf(`ref="%s"`, assetRef(seg.Clip.Src)),
			fmt.Sprintf(`offset="%s"`, fcpxmlClock(seg.Start, rate)),
			fmt.Sprintf(`start="%s"`, fcpxmlClock(seg.Clip.In, rate)),
			fmt.Sprintf(`duration="%s"`, fcpxmlClock(seg.Duration, rate)),
			fmt.Sprintf(`name="%s"`, fcpxmlEscape(assetName(seg.Clip.Src))),
		}
		childLines := make([]string, 0, len(children))
		for _, cc := range children {
			childLines = append(childLines, connectedTag(cc, seg, "              "))
		}
		spineParts = append(spineParts, clipElement(seg.Clip, attributes, "            ", childLines))
	}

	assetParts := make([]string, 0, len(assetOrder))
	for _, src := range assetOrder {
		a := assets[src]
		attrs := []string{
			fmt.Sprintf(`id="%s"`, a.ID),
			fmt.Sprintf(`name="%s"`, fcpxmlEscape(a.Name)),
			`start="0s"`,
			fmt.Sprintf(`duration="%s"`, fcpxmlClock(a.Duration, rate)),
		}
		if a.HasVideo {
			attrs = append(attrs, `hasVideo="1"`)
		} else {
			attrs = append(attrs, `hasVideo="0"`)
		}
		if a.HasAudio {
			attrs = append(attrs, `hasAudio="1"`)
		} else {
			attrs = append(attrs, `hasAudio="0"`)
		}
		if a.HasVideo || fcpxmlImageRe.MatchString(a.Src) {
			attrs = append(attrs, `format="r1"`)
		}
		assetParts = append(assetParts, strings.Join([]string{
			fmt.Sprintf("    <asset %s>", strings.Join(attrs, " ")),
			fmt.Sprintf(`      <media-rep kind="original-media" src="%s"/>`, fcpxmlEscape(fcpxmlFileURL(fileFor(a.Src)))),
			"    </asset>",
		}, "\n"))
	}

	label := options.EventName
	if label == "" {
		label = doc.Name
	}
	if strings.TrimSpace(label) == "" {
		label = "Vivat Timeline"
	}
	projectName := doc.Name
	if strings.TrimSpace(projectName) == "" {
		projectName = label
	}
	formatName := fmt.Sprintf("FFVideoFormat%dp%d", doc.Height, int(math.Round(fps)))
	lines := []string{
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<!DOCTYPE fcpxml>`,
		`<fcpxml version="1.9">`,
		`  <resources>`,
		fmt.Sprintf(`    <format id="r1" name="%s" frameDuration="%d/%ds" width="%d" height="%d"/>`, formatName, rate.num, rate.den, doc.Width, doc.Height),
	}
	for _, part := range assetParts {
		lines = append(lines, part)
	}
	lines = append(lines,
		`  </resources>`,
		`  <library>`,
		fmt.Sprintf(`    <event name="%s">`, fcpxmlEscape(label)),
		fmt.Sprintf(`      <project name="%s">`, fcpxmlEscape(projectName)),
		fmt.Sprintf(`        <sequence format="r1" duration="%s" tcStart="0s" tcFormat="NDF" audioLayout="stereo" audioRate="48k">`, fcpxmlClock(total, rate)),
		`          <spine>`,
	)
	for _, part := range spineParts {
		lines = append(lines, part)
	}
	lines = append(lines,
		`          </spine>`,
		`        </sequence>`,
		`      </project>`,
		`    </event>`,
		`  </library>`,
		`</fcpxml>`,
		``,
	)
	return strings.Join(lines, "\n")
}
