package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestTimelineCreateRejectsPathName(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	parent := filepath.Join(t.TempDir(), "cut")
	var out, errb bytes.Buffer
	code := run([]string{"timeline", "create", filepath.Join(parent, "index.tlml.html")}, &out, &errb)
	if code != ExitUsage {
		t.Fatalf("create path name: code=%d err=%s", code, errb.String())
	}
	if !strings.Contains(errb.String(), "path characters") {
		t.Fatalf("create path name error = %s", errb.String())
	}
	if _, err := os.Stat(parent); err == nil {
		t.Fatal("create must not create arbitrary directories")
	}
}

func TestTimelineCreateAutoProjectAndResolution(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	var out, errb bytes.Buffer
	runJSON := func(args ...string) map[string]any {
		t.Helper()
		out.Reset()
		errb.Reset()
		if code := run(args, &out, &errb); code != ExitOK {
			t.Fatalf("%v: code=%d out=%s err=%s", args, code, out.String(), errb.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
			t.Fatalf("%v: json %v\n%s", args, err, out.String())
		}
		return payload
	}
	// A bare name creates a single-timeline project with a generated opaque timeline id.
	created := runJSON("timeline", "create", "预告", "--width", "1080", "--height", "1920", "--json")
	firstID, _ := created["id"].(string)
	if created["createdProject"] != true || created["project"] != "预告" || len(firstID) != 8 || !strings.HasPrefix(firstID, "t") || created["name"] != "预告" {
		t.Fatalf("create project payload = %v", created)
	}
	// Bare project name resolves to its default timeline; qualified project/timeline resolves by id.
	state := runJSON("timeline", "state", "预告", "--json")
	if state["width"].(float64) != 1080 || state["height"].(float64) != 1920 {
		t.Fatalf("state by project = %v", state)
	}
	added := runJSON("timeline", "create", "--project", "预告", "--name", "第 2 集", "--json")
	epID, _ := added["id"].(string)
	if len(epID) != 8 || epID == firstID || added["name"] != "第 2 集" {
		t.Fatalf("add timeline payload = %v", added)
	}
	ep := runJSON("timeline", "state", "预告/"+epID, "--json")
	if ep["revision"].(float64) != 1 {
		t.Fatalf("state by qualified name = %v", ep)
	}
	// Duplicate titles are allowed across projects; a bare title then becomes ambiguous.
	runJSON("timeline", "create", "另一部", "--json")
	added2 := runJSON("timeline", "create", "--project", "另一部", "--name", "第 2 集", "--json")
	ep2ID, _ := added2["id"].(string)
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "state", "第 2 集", "--json"}, &out, &errb); code == ExitOK {
		t.Fatalf("ambiguous title should fail: %s", out.String())
	}
	if msg := errb.String(); !strings.Contains(msg, "预告/"+epID) || !strings.Contains(msg, "另一部/"+ep2ID) {
		t.Fatalf("ambiguity error should list candidates: %s", msg)
	}
	// Explicit --project + --timeline always disambiguates.
	runJSON("timeline", "state", "--project", "另一部", "--timeline", ep2ID, "--json")
	// Re-creating a project name refuses and points at --project for adding a timeline.
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "create", "预告"}, &out, &errb); code == ExitOK {
		t.Fatal("duplicate project create should fail")
	}
	if msg := errb.String(); !strings.Contains(msg, "already exists") || !strings.Contains(msg, "--project") {
		t.Fatalf("duplicate project error = %s", msg)
	}
}

func TestTimelineToolsCLI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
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
	// created source references the preview runtime now
	src, err := os.ReadFile(filepath.Join(dir, "index.tlml.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `src="timeline-runtime.js"`) {
		t.Fatalf("created timeline lacks runtime script tag:\n%s", src)
	}
	// create copies the runtime beside the source so index.tlml.html opens directly from disk
	runtimeFile := filepath.Join(dir, "timeline-runtime.js")
	if st, serr := os.Stat(runtimeFile); serr != nil || st.Size() < 1000 {
		t.Fatalf("created timeline lacks timeline-runtime.js: %v", serr)
	}

	// check
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "check", dir, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("check: %d %s", code, errb.String())
	}
	var report struct {
		Format string `json:"format"`
		OK     bool   `json:"ok"`
		Tracks int    `json:"tracks"`
		Clips  int    `json:"clips"`
		Issues []struct {
			Code string `json:"code"`
		} `json:"issues"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("check json: %v\n%s", err, out.String())
	}
	if report.Format != "vivat.cli-timeline-check@1" || !report.OK || report.Tracks < 2 || report.Issues == nil {
		t.Fatalf("report = %+v", report)
	}
	// add an overlapping caption overlay through apply and re-check: item-overlap warning
	out.Reset()
	errb.Reset()
	ops := `[{"op":"add_overlay","kind":"caption","text":"a","at":0,"for":3,"track":1},{"op":"add_overlay","kind":"caption","text":"b","at":1,"for":2,"track":1}]`
	if code := run([]string{"timeline", "apply", dir, "--ops", ops}, &out, &errb); code != ExitOK {
		t.Fatalf("apply overlap: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "check", dir}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), "warning") || !strings.Contains(out.String(), "item-overlap") {
		t.Fatalf("check overlap: code=%d out=%s", code, out.String())
	}

	// vocabulary
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "vocabulary", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("vocabulary: %d %s", code, errb.String())
	}
	if !strings.Contains(out.String(), `"vivat.cli-timeline-vocabulary@1"`) || !strings.Contains(out.String(), "set_mask") || !strings.Contains(out.String(), "add_subtitles") || !strings.Contains(out.String(), `"commandCatalog"`) {
		t.Fatalf("vocabulary = %s", out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "vocabulary"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), "ops:") || !strings.Contains(out.String(), "commandCatalog:") {
		t.Fatalf("vocabulary text: %d %s", code, out.String())
	}

	// preview: HTTP server (background helper in tests so the command returns)
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_TEST_HELPER", "1")
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "preview", dir, "--ephemeral", "--background", "--ttl", "1m", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("preview: %d %s", code, errb.String())
	}
	var prev struct {
		Format string `json:"format"`
		OK     bool   `json:"ok"`
		URL    string `json:"url"`
		PID    int    `json:"pid"`
		Port   int    `json:"port"`
	}
	if err := json.Unmarshal(out.Bytes(), &prev); err != nil {
		t.Fatalf("preview json: %v\n%s", err, out.String())
	}
	if prev.Format != "vivat.cli-timeline-preview@1" || !prev.OK || !strings.HasPrefix(prev.URL, "http://127.0.0.1:") || !strings.HasSuffix(prev.URL, "/index.tlml.html") {
		t.Fatalf("preview = %+v", prev)
	}
	if prev.PID > 0 {
		t.Cleanup(func() {
			if p, err := os.FindProcess(prev.PID); err == nil {
				_ = p.Kill()
			}
		})
	}
	resp, err := http.Get(prev.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "timeline-runtime.js") {
		t.Fatalf("preview page = %d %s", resp.StatusCode, body)
	}
	runtimeResp, ferr := http.Get("http://127.0.0.1:" + strconv.Itoa(prev.Port) + "/timeline-runtime.js")
	if ferr != nil {
		t.Fatal(ferr)
	}
	runtimeBody, _ := io.ReadAll(runtimeResp.Body)
	runtimeResp.Body.Close()
	if runtimeResp.StatusCode != 200 || len(runtimeBody) < 1000 {
		t.Fatalf("runtime endpoint = %d (%d bytes)", runtimeResp.StatusCode, len(runtimeBody))
	}
	if st, err := os.Stat(filepath.Join(dir, "timeline-runtime.js")); err != nil || st.Size() < 1000 {
		t.Fatalf("created timeline runtime missing after preview: %v", err)
	}
}

func writeBeatWAV(t *testing.T, path string) {
	t.Helper()
	const sr = 44100.0
	const seconds = 4.0
	n := int(seconds * sr)
	buf := make([]byte, 0, 44+n*2)
	put32 := func(v uint32) { buf = append(buf, byte(v), byte(v>>8), byte(v>>16), byte(v>>24)) }
	put16 := func(v uint16) { buf = append(buf, byte(v), byte(v>>8)) }
	buf = append(buf, []byte("RIFF")...)
	put32(uint32(36 + n*2))
	buf = append(buf, []byte("WAVEfmt ")...)
	put32(16)
	put16(1)
	put16(1)
	put32(uint32(sr))
	put32(uint32(sr * 2))
	put16(2)
	put16(16)
	buf = append(buf, []byte("data")...)
	put32(uint32(n * 2))
	for i := 0; i < n; i++ {
		tm := float64(i) / sr
		phase := math.Mod(tm, 0.5)
		amp := 0.0005
		if phase < 0.2 {
			amp = 0.9 * math.Exp(-phase*25)
		}
		v := int16(amp * 32767 * math.Sin(2*math.Pi*880*tm))
		put16(uint16(v))
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTimelineProbeAndBeatsCLI(t *testing.T) {
	wav := filepath.Join(t.TempDir(), "beat.wav")
	writeBeatWAV(t, wav)
	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "probe", wav, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("probe: %d %s", code, errb.String())
	}
	var probe struct {
		Format   string   `json:"format"`
		Duration *float64 `json:"duration"`
		HasAudio bool     `json:"hasAudio"`
	}
	if err := json.Unmarshal(out.Bytes(), &probe); err != nil || probe.Format != "vivat.cli-timeline-probe@1" || probe.Duration == nil || math.Abs(*probe.Duration-4.0) > 0.05 || !probe.HasAudio {
		t.Fatalf("probe payload = %s (%v)", out.String(), err)
	}
	out.Reset()
	errb.Reset()
	code := run([]string{"timeline", "beats", "--src", wav, "--json"}, &out, &errb)
	if code == ExitCapability {
		t.Skip("no Chromium for beats:", errb.String())
	}
	if code != ExitOK {
		t.Fatalf("beats: %d %s", code, errb.String())
	}
	var beats struct {
		Format    string  `json:"format"`
		BPM       float64 `json:"bpm"`
		Onsets    []any   `json:"onsets"`
		Beats     []any   `json:"beats"`
		Downbeats []any   `json:"downbeats"`
	}
	if err := json.Unmarshal(out.Bytes(), &beats); err != nil || beats.Format != "vivat.cli-timeline-beats@1" {
		t.Fatalf("beats payload = %s (%v)", out.String(), err)
	}
	if beats.BPM < 110 || beats.BPM > 130 || len(beats.Beats) < 5 || len(beats.Downbeats) < 1 {
		t.Fatalf("beats = %+v", beats)
	}
}

// TestTimelineAndRecordingLoudnessCLI checks the BS.1770 measurement through both doors that
// expose it (timeline loudness and recording loudness) on the same metronome WAV.
func TestTimelineAndRecordingLoudnessCLI(t *testing.T) {
	wav := filepath.Join(t.TempDir(), "beat.wav")
	writeBeatWAV(t, wav)

	var out, errb bytes.Buffer
	code := run([]string{"timeline", "loudness", "--src", wav, "--json"}, &out, &errb)
	if code == ExitCapability {
		t.Skip("no Chromium for loudness:", errb.String())
	}
	if code != ExitOK {
		t.Fatalf("timeline loudness: %d %s", code, errb.String())
	}
	var loud struct {
		Format          string   `json:"format"`
		Source          string   `json:"source"`
		Duration        float64  `json:"duration"`
		IntegratedLufs  *float64 `json:"integratedLufs"`
		TruePeakDbtp    *float64 `json:"truePeakDbtp"`
		SamplePeakDbfs  *float64 `json:"samplePeakDbfs"`
		LoudnessRangeLu *float64 `json:"loudnessRangeLu"`
	}
	if err := json.Unmarshal(out.Bytes(), &loud); err != nil || loud.Format != "vivat.cli-timeline-loudness@1" {
		t.Fatalf("timeline loudness payload = %s (%v)", out.String(), err)
	}
	if loud.IntegratedLufs == nil || *loud.IntegratedLufs > -5 || *loud.IntegratedLufs < -40 {
		t.Fatalf("integratedLufs = %v (payload %s)", loud.IntegratedLufs, out.String())
	}
	if loud.TruePeakDbtp == nil || *loud.TruePeakDbtp > 1.5 {
		t.Fatalf("truePeakDbtp = %v (payload %s)", loud.TruePeakDbtp, out.String())
	}
	if loud.SamplePeakDbfs == nil || loud.Duration < 3.5 || loud.Duration > 4.5 {
		t.Fatalf("loudness payload = %s", out.String())
	}

	// --target compares the measurement with a delivery target (±0.5 LU) and reports the verdict.
	type targetPayload struct {
		Target          float64  `json:"target"`
		DeviationLu     *float64 `json:"deviationLu"`
		WithinTolerance *bool    `json:"withinTolerance"`
	}
	onTarget := math.Round(*loud.IntegratedLufs*10) / 10
	out.Reset()
	errb.Reset()
	code = run([]string{"timeline", "loudness", "--src", wav, "--target", strconv.FormatFloat(onTarget, 'f', -1, 64), "--json"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("timeline loudness --target: %d %s", code, errb.String())
	}
	var hit struct {
		targetPayload
		Format string `json:"format"`
	}
	if err := json.Unmarshal(out.Bytes(), &hit); err != nil || hit.Format != "vivat.cli-timeline-loudness@1" {
		t.Fatalf("timeline loudness --target payload = %s (%v)", out.String(), err)
	}
	if hit.Target != onTarget || hit.DeviationLu == nil || hit.WithinTolerance == nil || !*hit.WithinTolerance {
		t.Fatalf("on-target verdict = %s", out.String())
	}
	offTarget := -40.0
	if math.Abs(*loud.IntegratedLufs-offTarget) <= 1 {
		offTarget = -5
	}
	out.Reset()
	errb.Reset()
	code = run([]string{"timeline", "loudness", "--src", wav, "--target", strconv.FormatFloat(offTarget, 'f', -1, 64), "--json"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("timeline loudness --target off: %d %s", code, errb.String())
	}
	var miss targetPayload
	if err := json.Unmarshal(out.Bytes(), &miss); err != nil {
		t.Fatalf("off-target payload = %s (%v)", out.String(), err)
	}
	wantDev := math.Round((*loud.IntegratedLufs-offTarget)*100) / 100
	if miss.WithinTolerance == nil || *miss.WithinTolerance || miss.DeviationLu == nil || math.Abs(*miss.DeviationLu-wantDev) > 0.02 {
		t.Fatalf("off-target verdict = %s (want deviation %.2f)", out.String(), wantDev)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "loudness", "--src", wav, "--target", "3"}, &out, &errb); code != ExitUsage {
		t.Fatalf("out-of-range --target = %d %s", code, errb.String())
	}

	out.Reset()
	errb.Reset()
	code = run([]string{"recording", "loudness", wav, "--json"}, &out, &errb)
	if code == ExitCapability {
		t.Skip("no Chromium for recording loudness:", errb.String())
	}
	if code != ExitOK {
		t.Fatalf("recording loudness: %d %s", code, errb.String())
	}
	var rec struct {
		Format   string  `json:"format"`
		Duration float64 `json:"duration"`
		Loudness *struct {
			IntegratedLufs *float64 `json:"integratedLufs"`
			TruePeakDbtp   *float64 `json:"truePeakDbtp"`
		} `json:"loudness"`
	}
	if err := json.Unmarshal(out.Bytes(), &rec); err != nil || rec.Format != "vivat.cli-recording-loudness@1" || rec.Loudness == nil || rec.Loudness.IntegratedLufs == nil {
		t.Fatalf("recording loudness payload = %s (%v)", out.String(), err)
	}
	if rec.Duration < 3.5 || rec.Duration > 4.5 {
		t.Fatalf("recording loudness duration = %v", rec.Duration)
	}

	// A window (--from/--to) measures only the seconds asked for.
	out.Reset()
	errb.Reset()
	if code := run([]string{"recording", "loudness", wav, "--from", "1", "--to", "2", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("recording loudness window: %d %s", code, errb.String())
	}
	var win struct {
		Loudness *struct {
			Duration float64 `json:"duration"`
		} `json:"loudness"`
	}
	if err := json.Unmarshal(out.Bytes(), &win); err != nil || win.Loudness == nil || math.Abs(win.Loudness.Duration-1) > 0.05 {
		t.Fatalf("recording loudness window payload = %s (%v)", out.String(), err)
	}
}
