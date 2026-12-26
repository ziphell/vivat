package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func timelineNavFixture(t *testing.T) string {
	t.Helper()
	t.Setenv("VIVAT_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "create", "cut", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("create: %d %s", code, errb.String())
	}
	var created struct {
		Dir string `json:"dir"`
	}
	if err := json.Unmarshal(out.Bytes(), &created); err != nil || created.Dir == "" {
		t.Fatalf("create json = %s (%v)", out.String(), err)
	}
	dir := created.Dir
	ops := `[
	  {"op":"add_track","kind":"video","id":"v1"},
	  {"op":"add_track","kind":"caption","id":"c1"},
	  {"op":"add_track","kind":"text","id":"t1"},
	  {"op":"add_clip","src":"asset:asset_a1","at":0,"for":4,"trackId":"v1","id":"clip-1"},
	  {"op":"add_clip","src":"intro.mp4","at":4,"for":5,"trackId":"v1","id":"clip-2"},
	  {"op":"add_overlay","kind":"caption","id":"cap-1","text":"第一句：倒计时开始了","at":0,"for":2,"trackId":"c1"},
	  {"op":"add_overlay","kind":"text","id":"txt-1","text":"花字：警告","at":4,"for":3,"trackId":"t1"},
	  {"op":"add_marker","id":"mk-1","time":5,"name":"广告点"}
	]`
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "apply", dir, "--ops", ops, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("apply: %d %s", code, errb.String())
	}
	return dir
}

func TestTimelineNavCLI(t *testing.T) {
	dir := timelineNavFixture(t)

	// state with filters: parse JSON payload
	stateFn := func(flags ...string) (int, map[string]any, string, string) {
		args := append([]string{"timeline", "state", dir, "--json"}, flags...)
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		var payload map[string]any
		_ = json.Unmarshal(out.Bytes(), &payload)
		return code, payload, out.String(), errb.String()
	}
	code, all, _, errb := stateFn()
	if code != ExitOK || all == nil {
		t.Fatalf("state: %d %s", code, errb)
	}
	if clips, _ := all["clips"].([]any); len(clips) != 2 {
		t.Fatalf("state clips = %v", all["clips"])
	}
	code, byTrack, _, _ := stateFn("--track", "v1")
	if code != ExitOK {
		t.Fatalf("state --track exit %d", code)
	}
	if clips, _ := byTrack["clips"].([]any); len(clips) != 2 {
		t.Fatalf("track filter clips = %v", byTrack["clips"])
	}
	if overlays, _ := byTrack["overlays"].([]any); len(overlays) != 0 {
		t.Fatalf("track filter overlays = %v", byTrack["overlays"])
	}
	if f, _ := byTrack["filter"].(map[string]any); f == nil || f["track"] != "v1" {
		t.Fatalf("filter echo = %v", byTrack["filter"])
	}
	_, byKind, _, _ := stateFn("--kind", "caption")
	if overlays, _ := byKind["overlays"].([]any); len(overlays) != 1 {
		t.Fatalf("kind filter overlays = %v", byKind["overlays"])
	}
	if clips, _ := byKind["clips"].([]any); len(clips) != 0 {
		t.Fatalf("kind filter clips = %v", byKind["clips"])
	}
	_, byWin, _, _ := stateFn("--from", "4", "--to", "5")
	if clips, _ := byWin["clips"].([]any); len(clips) != 1 {
		t.Fatalf("window clips = %v", byWin["clips"])
	}
	if overlays, _ := byWin["overlays"].([]any); len(overlays) != 1 {
		t.Fatalf("window overlays = %v", byWin["overlays"])
	}
	_, limited, _, _ := stateFn("--limit", "1")
	if clips, _ := limited["clips"].([]any); len(clips) != 1 || limited["clipsTruncated"] != true {
		t.Fatalf("limit = %v", limited)
	}
	_, noText, _, _ := stateFn("--no-text")
	for _, o := range noText["overlays"].([]any) {
		if m := o.(map[string]any); m["text"] != nil {
			t.Fatalf("no-text kept text: %v", m)
		}
	}
	if code, _, _, _ := stateFn("--track", "nope"); code != ExitUsage {
		t.Fatalf("bad track exit = %d", code)
	}

	// read: clip / overlay / track / marker + unknown
	runFn := func(sub string, args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		full := append([]string{"timeline", sub, dir}, args...)
		code := run(full, &out, &errb)
		return code, out.String(), errb.String()
	}
	code, out, _ := runFn("read", "clip-2")
	if code != ExitOK || !strings.Contains(out, "clip clip-2 · track 1 (v1, video)") || !strings.Contains(out, "src: intro.mp4") || !strings.Contains(out, "prev clip-1") {
		t.Fatalf("read clip = %d %s", code, out)
	}
	code, out, _ = runFn("read", "cap-1")
	if code != ExitOK || !strings.Contains(out, "overlay cap-1 (caption)") || !strings.Contains(out, "第一句：倒计时开始了") {
		t.Fatalf("read overlay = %d %s", code, out)
	}
	code, out, _ = runFn("read", "v1", "--json")
	if code != ExitOK || !strings.Contains(out, `"kind": "track"`) && !strings.Contains(out, `"kind":"track"`) {
		t.Fatalf("read track json = %d %s", code, out)
	}
	code, out, _ = runFn("read", "mk-1")
	if code != ExitOK || !strings.Contains(out, "marker mk-1 · at 5s") || !strings.Contains(out, "广告点") {
		t.Fatalf("read marker = %d %s", code, out)
	}
	if code, _, _ := runFn("read", "nope"); code != ExitError {
		t.Fatalf("read unknown exit = %d", code)
	}

	// grep
	code, out, _ = runFn("grep", "倒计时")
	if code != ExitOK || !strings.Contains(out, "overlay.text") || !strings.Contains(out, "cap-1") {
		t.Fatalf("grep text = %d %s", code, out)
	}
	code, out, _ = runFn("grep", "asset_a1", "--what", "overlay")
	if code != ExitOK || !strings.Contains(out, "no match") {
		t.Fatalf("grep what filter = %d %s", code, out)
	}
	code, out, _ = runFn("grep", "intro")
	if code != ExitOK || !strings.Contains(out, "clip.src") || !strings.Contains(out, "clip-2") {
		t.Fatalf("grep src = %d %s", code, out)
	}

	// at
	code, out, _ = runFn("at", "4")
	if code != ExitOK || !strings.Contains(out, "clip-2") || !strings.Contains(out, "txt-1") || strings.Contains(out, "clip-1") {
		t.Fatalf("at 4 = %d %s", code, out)
	}
	if code, _, _ := runFn("at", "abc"); code != ExitUsage {
		t.Fatalf("at bad time exit = %d", code)
	}

	// refs
	code, out, _ = runFn("refs", "asset_a1")
	if code != ExitOK || !strings.Contains(out, "refs for asset_a1 (src)") || !strings.Contains(out, "clip-1") {
		t.Fatalf("refs asset = %d %s", code, out)
	}
	code, out, _ = runFn("refs", "clip-2")
	if code != ExitOK || !strings.Contains(out, "clip-2 (entity)") {
		t.Fatalf("refs entity = %d %s", code, out)
	}
}
