package timeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gradientCueTLML = `<!doctype html>
<meta charset="utf-8">
<script type="text/tlml" id="timeline-source">
<timeline width="1080" height="1920" fps="30">
  <track kind="caption" id="caption-1">
    <cue id="ov-1" at="0.5s" for="3.5s" x="0.08" y="0.78" w="0.84" h="0.14" preset="subtitle"
         background-gradient="linear-gradient(180deg, rgba(30,41,59,0.92), rgba(15,23,42,0.78))"
         background-radius="16">测试字幕</cue>
  </track>
  <track kind="text" id="text-1">
    <title id="ov-2" at="0s" for="2s" x="0.1" y="0.1" w="0.8" h="0.2"
           gradient="linear-gradient(90deg, #ff3b30, #ff9500)">标题</title>
  </track>
</timeline>
</script>`

func gradientOf(t *testing.T, style map[string]any, key string) map[string]any {
	t.Helper()
	if style == nil {
		t.Fatalf("style is nil, expected %s gradient", key)
	}
	g, ok := style[key].(map[string]any)
	if !ok {
		t.Fatalf("style[%q] = %T (%v), want gradient object", key, style[key], style[key])
	}
	colors, ok := g["colors"].([]string)
	if !ok || len(colors) != 2 {
		t.Fatalf("style[%q].colors = %#v, want two colours", key, g["colors"])
	}
	return g
}

// A TLML style gradient must arrive as {angle, colors} for the painters
// (snapshot / export / WebUI preview), which index gradient.colors.
func TestTLMLStyleGradientsParsedAsObjects(t *testing.T) {
	doc, _, err := ParseTLML(gradientCueTLML)
	if err != nil {
		t.Fatalf("ParseTLML: %v", err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	cue := doc.Tracks[0].Overlays[0]
	bg := gradientOf(t, cue.Style, "backgroundGradient")
	if got := toFloat(bg["angle"]); got != 180 {
		t.Fatalf("backgroundGradient angle = %v, want 180", bg["angle"])
	}
	if cols := bg["colors"].([]string); cols[0] != "rgba(30,41,59,0.92)" || cols[1] != "rgba(15,23,42,0.78)" {
		t.Fatalf("backgroundGradient colours = %v", cols)
	}
	title := doc.Tracks[1].Overlays[0]
	fg := gradientOf(t, title.Style, "gradient")
	if got := toFloat(fg["angle"]); got != 90 {
		t.Fatalf("text gradient angle = %v, want 90", fg["angle"])
	}

	// The renderer payload (what snapshot/export hand to the page JS) must carry objects too.
	for _, ov := range doc.RenderOverlays("") {
		style, _ := ov["style"].(map[string]any)
		if style == nil {
			continue
		}
		for _, key := range []string{"gradient", "backgroundGradient"} {
			if v, ok := style[key]; ok {
				if _, isObj := v.(map[string]any); !isObj {
					t.Fatalf("overlay %v: style[%s] in render payload is %T, want object", ov["id"], key, v)
				}
			}
		}
	}
}

// Printing a timeline back to TLML must emit CSS linear-gradient(...) text, not a Go map.
func TestTLMLStyleGradientRoundTrip(t *testing.T) {
	doc, _, err := ParseTLML(gradientCueTLML)
	if err != nil {
		t.Fatalf("ParseTLML: %v", err)
	}
	out := PrintTLML(doc)
	if !strings.Contains(out, `background-gradient="linear-gradient(180deg, rgba(30,41,59,0.92), rgba(15,23,42,0.78))"`) {
		t.Fatalf("printed TLML lost the background gradient:\n%s", out)
	}
	if !strings.Contains(out, `gradient="linear-gradient(90deg, #ff3b30, #ff9500)"`) {
		t.Fatalf("printed TLML lost the text gradient:\n%s", out)
	}
	if strings.Contains(out, "map[") {
		t.Fatalf("printed TLML leaked a Go map:\n%s", out)
	}
	again, _, err := ParseTLML(out)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	bg := gradientOf(t, again.Tracks[0].Overlays[0].Style, "backgroundGradient")
	if len(bg["colors"].([]string)) != 2 {
		t.Fatalf("reparsed gradient colours = %v", bg["colors"])
	}
}

// Ops that pass a CSS gradient string (e.g. add_overlay / update_overlay style)
// get the same normalisation; an invalid gradient is an error, not a crash later.
func TestValidateTextStyleNormalizesGradients(t *testing.T) {
	style := map[string]any{"gradient": "linear-gradient(90deg, #ff3b30, #ff9500)"}
	if err := ValidateTextStyle(style, "test"); err != nil {
		t.Fatalf("ValidateTextStyle: %v", err)
	}
	gradientOf(t, style, "gradient")

	style2 := map[string]any{
		"backgroundGradient": map[string]any{"angle": 180, "colors": []any{"#111827", "#1f2937"}},
	}
	if err := ValidateTextStyle(style2, "test"); err != nil {
		t.Fatalf("ValidateTextStyle(object): %v", err)
	}

	if err := ValidateTextStyle(map[string]any{"backgroundGradient": "not-a-gradient"}, "test"); err == nil {
		t.Fatalf("invalid gradient string should fail validation")
	}
	if err := ValidateTextStyle(map[string]any{"backgroundGradient": map[string]any{"colors": []string{"#fff"}}}, "test"); err == nil {
		t.Fatalf("single-colour gradient should fail validation")
	}
}

// timeline check reports a bad style gradient as an error (the painters would
// otherwise fail or silently drop it).
func TestCheckFileReportsBadStyleGradient(t *testing.T) {
	dir := t.TempDir()
	bad := strings.Replace(gradientCueTLML, "linear-gradient(180deg, rgba(30,41,59,0.92), rgba(15,23,42,0.78))", "not-a-gradient", 1)
	writeTimelineFile(t, dir, bad)
	report := CheckFile(dir)
	if report.OK {
		t.Fatalf("CheckFile should fail on a bad background-gradient")
	}
	found := false
	for _, issue := range report.Issues {
		if issue.Code == "bad-gradient" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a bad-gradient issue, got %+v", report.Issues)
	}
}

func writeTimelineFile(t *testing.T, dir, tlml string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, DefaultSourceFile), []byte(tlml), 0o644); err != nil {
		t.Fatalf("write %s: %v", DefaultSourceFile, err)
	}
}
