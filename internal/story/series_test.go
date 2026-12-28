package story

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSeriesOpsAndXML(t *testing.T) {
	s := NewSeries("雨夜")
	if s.Version != SeriesSchemaVersion || s.Revision != 0 || len(s.Episodes) != 0 {
		t.Fatalf("new series = %+v", s)
	}
	next, notes, err := ApplySeries(s, []Op{
		{"op": "add_episode", "id": "ep01", "path": "ep01", "title": "第一集"},
		{"op": "add_episode", "path": "ep02/script.xml"},
		{"op": "add_episode", "id": "ep03", "path": "ep03", "after": "ep01"},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if next.Revision != 1 || len(next.Episodes) != 3 || len(notes) != 3 {
		t.Fatalf("series = %+v notes = %v", next, notes)
	}
	if got := []string{next.Episodes[0].ID, next.Episodes[1].ID, next.Episodes[2].ID}; strings.Join(got, ",") != "ep01,ep03,ep1" {
		t.Fatalf("episode order = %v", got)
	}
	if next.Episodes[2].ID != "ep1" {
		t.Fatalf("auto episode id = %q", next.Episodes[2].ID)
	}
	// Move / update / remove.
	moved, _, err := ApplySeries(next, []Op{
		{"op": "move_episode", "episode": "ep1", "index": 0},
		{"op": "update_episode", "episode": "ep03", "title": "改名"},
		{"op": "set_meta", "name": "雨夜（修订）"},
	})
	if err != nil {
		t.Fatalf("move/update: %v", err)
	}
	if moved.Revision != 2 || moved.Name != "雨夜（修订）" || moved.Episodes[0].ID != "ep1" || moved.Episodes[2].Title != "改名" {
		t.Fatalf("moved series = %+v", moved)
	}
	removed, _, err := ApplySeries(moved, []Op{{"op": "remove_episode", "episode": "ep1"}})
	if err != nil || len(removed.Episodes) != 2 || removed.Episodes[0].ID != "ep01" {
		t.Fatalf("remove = %+v %v", removed.Episodes, err)
	}
	// Rejections.
	if _, _, err := ApplySeries(next, []Op{{"op": "add_episode", "id": "ep01", "path": "x"}}); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("duplicate episode id: %v", err)
	}
	if _, _, err := ApplySeries(next, []Op{{"op": "add_episode", "id": "ep9", "path": "ep03"}}); err == nil || !strings.Contains(err.Error(), "already listed") {
		t.Fatalf("duplicate path: %v", err)
	}
	if _, _, err := ApplySeries(next, []Op{{"op": "add_episode"}}); err == nil || !strings.Contains(err.Error(), "path is required") {
		t.Fatalf("missing path: %v", err)
	}
	if _, _, err := ApplySeries(next, []Op{{"op": "move_episode", "episode": "ep1"}}); err == nil || !strings.Contains(err.Error(), "after or index is required") {
		t.Fatalf("move without destination: %v", err)
	}
	if _, _, err := ApplySeries(next, []Op{{"op": "remove_episode", "episode": "nope"}}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("remove unknown: %v", err)
	}
	// XML round trip.
	src := PrintSeriesXML(next)
	want := `<episode id="ep01" path="ep01" title="第一集"/>`
	if !strings.Contains(src, want) {
		t.Fatalf("series XML missing %q:\n%s", want, src)
	}
	parsed, err := ParseSeriesXML([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if PrintSeriesXML(parsed) != src || parsed.Name != "雨夜" || parsed.Revision != 1 || len(parsed.Episodes) != 3 {
		t.Fatalf("series round trip = %+v", parsed)
	}
	if err := parsed.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	// Save / load.
	file := filepath.Join(t.TempDir(), "series.xml")
	if err := SaveSeriesFile(file, next); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := LoadSeriesFile(file)
	if err != nil || loaded.Name != "雨夜" || len(loaded.Episodes) != 3 {
		t.Fatalf("load = %+v %v", loaded, err)
	}
}

// seriesFixture writes a two-episode series under dir:
//
//	ep01: mo learns fact:letter (revealed on the page); lin has a state, a
//	      relation toward mo and a memory.
//	ep02: lin knows nothing new; it inherits ep01's ledgers.
func seriesFixture(t *testing.T) (dir, seriesFile, ep01, ep02 string) {
	t.Helper()
	dir = t.TempDir()
	ep01 = filepath.Join(dir, "ep01", DefaultSourceFile)
	ep02 = filepath.Join(dir, "ep02", DefaultSourceFile)
	seriesFile = filepath.Join(dir, DefaultSeriesFile)

	s := NewSeries("雨夜")
	s, _, err := ApplySeries(s, []Op{
		{"op": "add_episode", "id": "ep01", "path": "ep01"},
		{"op": "add_episode", "id": "ep02", "path": "ep02"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveSeriesFile(seriesFile, s); err != nil {
		t.Fatal(err)
	}

	d1 := New("第一集", FormScript)
	d1 = mustApply(t, d1,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨", "public": true},
		Op{"op": "add_fact", "id": "fact:letter", "text": "信在莫手里"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "mo", "characters": []any{"lin", "mo"},
			"goal": "莫送信", "conflict": "林起疑", "outcome": "信被看到"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "信落在地上"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "信从袖口滑落。", "reveals": []any{"fact:letter"}},
		Op{"op": "add_knowledge", "character": "mo", "fact": "fact:letter", "at": "b1", "via": "witnessed"},
		Op{"op": "add_state", "character": "lin", "at": "sc1", "goal": "查清真相", "tension": "嘴硬心软"},
		Op{"op": "add_relation", "from": "lin", "to": "mo", "kind": "盟友", "stance": "戒备"},
		Op{"op": "add_memory", "character": "lin", "at": "b1", "text": "林记得那晚滑落的那封信", "feeling": "警觉", "salience": 0.9},
	)
	if err := SaveFile(ep01, d1); err != nil {
		t.Fatal(err)
	}
	d2 := New("第二集", FormScript)
	d2 = mustApply(t, d2,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨", "public": true},
		Op{"op": "add_fact", "id": "fact:letter", "text": "信在莫手里"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "EXT", "location": "雨巷", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"},
			"goal": "林逼问", "conflict": "莫撒谎", "outcome": "林跟踪"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "追问"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "林拦住莫。"},
	)
	if err := SaveFile(ep02, d2); err != nil {
		t.Fatal(err)
	}
	return dir, seriesFile, ep01, ep02
}

func TestSeriesCarryPOVAndCheck(t *testing.T) {
	_, seriesFile, ep01, ep02 := seriesFixture(t)

	// Loading ep02 attaches the carry from ep01.
	doc2, err := LoadFile(ep02)
	if err != nil {
		t.Fatalf("load ep02: %v", err)
	}
	if doc2.Carry == nil || doc2.Carry.Series != "雨夜" || doc2.Carry.Episode != "ep02" || strings.Join(doc2.Carry.Prior, ",") != "ep01" {
		t.Fatalf("carry = %+v", doc2.Carry)
	}
	// ep01 itself has no prior episode.
	doc1, err := LoadFile(ep01)
	if err != nil {
		t.Fatal(err)
	}
	if doc1.Carry == nil || len(doc1.Carry.Prior) != 0 || doc1.Carry.Episode != "ep01" {
		t.Fatalf("ep01 carry = %+v", doc1.Carry)
	}

	// Lin at ep02: knows the public fact only; fact:letter was only known to mo
	// in ep01 → it stays a red line, the audience already knows it (irony).
	lin, err := BuildPOVContext(doc2, "sc1", "lin")
	if err != nil {
		t.Fatal(err)
	}
	if lin.Series == nil || lin.Series.Series != "雨夜" || lin.Series.Episode != "ep02" || strings.Join(lin.Series.Prior, ",") != "ep01" {
		t.Fatalf("pov series = %+v", lin.Series)
	}
	if got := strings.Join(knowsIDs(lin), ","); got != "fact:rain" {
		t.Fatalf("lin knows = %s", got)
	}
	if len(lin.Secrets) != 1 || lin.Secrets[0].Fact != "fact:letter" {
		t.Fatalf("lin secrets = %+v", lin.Secrets)
	}
	if len(lin.Audience) != 2 || lin.Audience[1].Fact != "fact:letter" || lin.Audience[1].At != "ep01" {
		t.Fatalf("lin audience = %+v", lin.Audience)
	}
	if len(lin.Irony) != 1 || lin.Irony[0].Fact != "fact:letter" || lin.Irony[0].At != "ep01" {
		t.Fatalf("lin irony = %+v", lin.Irony)
	}
	// State, relation and memory carry over from ep01.
	if lin.State == nil || lin.State.At != "ep01" || lin.State.Goal != "查清真相" || lin.State.Tension != "嘴硬心软" {
		t.Fatalf("lin state = %+v", lin.State)
	}
	if len(lin.Relations) != 1 || lin.Relations[0].To != "mo" || lin.Relations[0].Kind != "盟友" || lin.Relations[0].At != "ep01" {
		t.Fatalf("lin relations = %+v", lin.Relations)
	}
	carried := false
	for _, m := range lin.Memories {
		if strings.HasPrefix(m.At, "ep01/") && m.Text == "林记得那晚滑落的那封信" {
			carried = true
		}
	}
	if !carried {
		t.Fatalf("lin memories missing carried memory: %+v", lin.Memories)
	}

	// Mo at ep02: carries the knowledge of fact:letter (known from ep01).
	mo, err := BuildPOVContext(doc2, "sc1", "mo")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(knowsIDs(mo), ","); got != "fact:rain,fact:letter" {
		t.Fatalf("mo knows = %s", got)
	}
	if len(mo.Secrets) != 0 || len(mo.Irony) != 0 {
		t.Fatalf("mo secrets/irony = %+v / %+v", mo.Secrets, mo.Irony)
	}
	for _, kf := range mo.Knows {
		if kf.Fact == "fact:letter" && kf.LearnedAt != "ep01" {
			t.Fatalf("carried knowledge should name ep01: %+v", kf)
		}
	}

	// Check ep02 with carry: fact:letter is established (known by mo in ep01) and
	// lin does not leak it.
	r2 := CheckFile(ep02)
	if !r2.OK {
		t.Fatalf("ep02 check errors: %+v", r2.Issues)
	}
	if codes := issueCodes(r2); codes["knowledge_leak"] != 0 || codes["fact_unestablished"] != 0 {
		t.Fatalf("ep02 issues with carry = %+v", r2.Issues)
	}
	// Mentioning fact:letter in lin's POV is still a leak: the carry does not
	// grant lin knowledge that only mo had.
	leaked := mustApply(t, doc2, Op{"op": "update_block", "block": "a1", "mentions": []any{"fact:letter"}})
	leaked.Carry = doc2.Carry
	if codes := issueCodes(Check(leaked, ep02)); codes["knowledge_leak"] != 1 {
		t.Fatalf("expected knowledge_leak for lin without carried knowledge: %+v", Check(leaked, ep02).Issues)
	}

	// Series check: both episodes in order with carry; ep01 has the
	// reveal_not_recorded warning for lin (not recorded), ep02 is clean.
	report := CheckSeriesFile(seriesFile)
	if !report.OK || len(report.Episodes) != 2 || report.Name != "雨夜" {
		t.Fatalf("series check = %+v", report)
	}
	if strings.Join([]string{report.Episodes[0].ID, report.Episodes[1].ID}, ",") != "ep01,ep02" {
		t.Fatalf("episode reports = %+v", report.Episodes)
	}
	for _, is := range report.Issues {
		if is.Episode == "ep02" && (is.Code == "knowledge_leak" || is.Code == "fact_unestablished") {
			t.Fatalf("ep02 should be clean with carry: %+v", is)
		}
	}
	if report.TotalSeconds <= 0 {
		t.Fatalf("total seconds = %v", report.TotalSeconds)
	}
}

func TestSeriesCheckMissingEpisode(t *testing.T) {
	dir, seriesFile, _, _ := seriesFixture(t)
	// Drop ep02's file: the manifest still lists it.
	_ = dir
	// Append an episode with a path that does not exist.
	s, err := LoadSeriesFile(seriesFile)
	if err != nil {
		t.Fatal(err)
	}
	s, _, err = ApplySeries(s, []Op{{"op": "add_episode", "id": "ep03", "path": "ep03"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveSeriesFile(seriesFile, s); err != nil {
		t.Fatal(err)
	}
	report := CheckSeriesFile(seriesFile)
	if report.OK {
		t.Fatalf("missing episode should fail: %+v", report)
	}
	found := false
	for _, is := range report.Issues {
		if is.Code == "series_episode_missing" && is.Episode == "ep03" && is.Severity == "error" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected series_episode_missing for ep03: %+v", report.Issues)
	}
	if len(report.Episodes) != 3 || report.Episodes[2].OK {
		t.Fatalf("episode reports = %+v", report.Episodes)
	}
}

func TestFindSeriesNotListed(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "solo", DefaultSourceFile)
	d := New("单集", FormScript)
	d = mustApply(t, d, Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "DAY"})
	if err := SaveFile(script, d); err != nil {
		t.Fatal(err)
	}
	if s, f, idx, err := FindSeriesForFile(script); err != nil || s != nil || f != "" || idx != -1 {
		t.Fatalf("solo script should not belong to a series: %+v %q %d %v", s, f, idx, err)
	}
	if carry, err := SeriesCarryForFile(script); err != nil || carry != nil {
		t.Fatalf("solo carry = %+v %v", carry, err)
	}
	// A series.xml that does not list the script is ignored.
	s := NewSeries("别的")
	s, _, _ = ApplySeries(s, []Op{{"op": "add_episode", "id": "ep01", "path": "ep01"}})
	if err := SaveSeriesFile(filepath.Join(dir, DefaultSeriesFile), s); err != nil {
		t.Fatal(err)
	}
	if carry, err := SeriesCarryForFile(script); err != nil || carry != nil {
		t.Fatalf("unlisted script carry = %+v %v", carry, err)
	}
}

func TestSeriesOutlineAndGrep(t *testing.T) {
	dir, seriesFile, _, ep02 := seriesFixture(t)
	res, err := SeriesOutlineFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.Name != "雨夜" || len(res.Episodes) != 2 || res.TotalScenes != 2 || res.TotalBeats != 2 {
		t.Fatalf("series outline = %+v", res)
	}
	ep := res.Episodes[0]
	if !ep.Exists || ep.ID != "ep01" || ep.Scenes != 1 || ep.Beats != 1 || ep.Characters != 2 || ep.Facts != 2 || ep.Seconds <= 0 {
		t.Fatalf("ep01 outline = %+v", ep)
	}
	if res.Episodes[1].ID != "ep02" || res.Episodes[1].Name != "第二集" || res.TotalSeconds <= 0 {
		t.Fatalf("ep02 outline = %+v", res.Episodes[1])
	}

	file, _, rerr := ResolveSeriesSource(dir)
	if rerr != nil || file != seriesFile {
		t.Fatalf("resolve series: %s %v", file, rerr)
	}
	series, lerr := LoadSeriesFile(file)
	if lerr != nil {
		t.Fatal(lerr)
	}
	g, err := SeriesGrep(series, file, GrepOptions{Pattern: "今夜大雨"})
	if err != nil || g.Total != 2 || len(g.Matches) != 2 || g.Matches[0].Episode != "ep01" || g.Matches[1].Episode != "ep02" {
		t.Fatalf("series grep = %+v %v", g, err)
	}
	what, err := SeriesGrep(series, file, GrepOptions{Pattern: "林", What: "character"})
	if err != nil || what.Total == 0 {
		t.Fatalf("series grep what = %+v %v", what, err)
	}
	for _, m := range what.Matches {
		if m.Kind != "character" {
			t.Fatalf("series grep what leaked: %+v", m)
		}
	}
	lim, err := SeriesGrep(series, file, GrepOptions{Pattern: "今夜大雨", Limit: 1})
	if err != nil || lim.Returned != 1 || lim.Total != 2 || !lim.Truncated {
		t.Fatalf("series grep limit = %+v %v", lim, err)
	}
	if _, err := SeriesGrep(series, file, GrepOptions{Pattern: "x", What: "nope"}); err == nil {
		t.Fatal("unknown what should fail")
	}

	// A missing episode: outline marks it, grep skips it.
	if err := os.Remove(ep02); err != nil {
		t.Fatal(err)
	}
	res2, err := SeriesOutlineFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if res2.Episodes[1].Exists || res2.Episodes[1].Error == "" {
		t.Fatalf("missing episode outline = %+v", res2.Episodes[1])
	}
	g2, err := SeriesGrep(series, file, GrepOptions{Pattern: "今夜大雨"})
	if err != nil || g2.Total != 1 || len(g2.Skipped) != 1 || g2.Skipped[0] != "ep02" {
		t.Fatalf("series grep missing = %+v %v", g2, err)
	}
}
