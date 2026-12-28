package server

import (
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func storyTestQuery(path string) string { return url.QueryEscape(path) }

func TestStoryAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epA")
	srv := New()

	// create (+ duplicate/force and method guard)
	if rec, _ := doServerJSON(t, srv, http.MethodGet, "/api/story/create", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET create = %d", rec.Code)
	}
	rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/story/create", map[string]any{"path": dir, "name": "密信"})
	if rec.Code != http.StatusOK || payload["ok"] != true || payload["revision"].(float64) != 0 || payload["name"] != "密信" {
		t.Fatalf("create = %d %v", rec.Code, payload)
	}
	if rec, _ := doServerJSON(t, srv, http.MethodPost, "/api/story/create", map[string]any{"path": dir}); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate create = %d", rec.Code)
	}
	if rec, _ := doServerJSON(t, srv, http.MethodPost, "/api/story/create", map[string]any{"path": dir, "force": true}); rec.Code != http.StatusOK {
		t.Fatalf("force create = %d", rec.Code)
	}

	// apply + CAS conflict
	ops := []any{
		map[string]any{"op": "add_character", "id": "lin", "name": "林"},
		map[string]any{"op": "add_character", "id": "mo", "name": "莫"},
		map[string]any{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨", "public": true},
		map[string]any{"op": "add_fact", "id": "fact:betray", "text": "莫家已叛变"},
		map[string]any{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		map[string]any{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "林撞见密信"},
		map[string]any{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "text": "谁？"},
		map[string]any{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "雨巷", "timeOfDay": "NIGHT", "pov": "mo", "characters": []any{"mo"}},
		map[string]any{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "turn", "summary": "莫盘算"},
		map[string]any{"op": "add_block", "beat": "b2", "id": "a2", "kind": "action", "text": "莫走进雨夜。", "mentions": []any{"fact:rain"}},
		map[string]any{"op": "add_knowledge", "character": "lin", "fact": "fact:betray", "at": "sc1", "via": "witnessed"},
	}
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/story/apply", map[string]any{"path": dir, "ops": ops, "expected_revision": 0})
	if rec.Code != http.StatusOK || payload["revision"].(float64) != 1 || payload["createdIds"] == nil {
		t.Fatalf("apply = %d %v", rec.Code, payload)
	}
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/story/apply", map[string]any{
		"path": dir, "ops": map[string]any{"op": "set_meta", "name": "x"}, "expected_revision": 0,
	})
	if rec.Code != http.StatusConflict || !strings.Contains(payload["error"].(string), "revision conflict") {
		t.Fatalf("conflict = %d %v", rec.Code, payload)
	}

	// doc / source
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/doc?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("doc = %d", rec.Code)
	}
	counts := payload["counts"].(map[string]any)
	if counts["scenes"].(float64) != 2 || counts["beats"].(float64) != 2 || counts["characters"].(float64) != 2 {
		t.Fatalf("doc counts = %v", counts)
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/source?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusOK || payload["revision"].(float64) != 1 || !strings.Contains(payload["source"].(string), `<script version="1"`) {
		t.Fatalf("source = %d %v", rec.Code, payload["revision"])
	}

	// check / pov
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/check?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("check = %d %v", rec.Code, payload)
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/pov?path="+storyTestQuery(dir)+"&scene=sc2", nil)
	if rec.Code != http.StatusOK || payload["character"] != "mo" {
		t.Fatalf("pov = %d %v", rec.Code, payload)
	}
	if body := payload["context"].(map[string]any); len(body["knows"].([]any)) != 1 {
		t.Fatalf("pov knows = %v", body["knows"])
	}
	if rec, _ := doServerJSON(t, srv, http.MethodGet, "/api/story/pov?path="+storyTestQuery(dir)+"&scene=sc2&character=lin", nil); rec.Code != http.StatusOK || !strings.Contains(strings.ToLower(rec.Body.String()), "莫家已叛变") {
		t.Fatalf("lin pov = %d %s", rec.Code, rec.Body.String())
	}
	if rec, _ := doServerJSON(t, srv, http.MethodGet, "/api/story/pov?path="+storyTestQuery(dir)+"&scene=sc404", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("pov unknown scene = %d", rec.Code)
	}

	// leak → check ok false; simulate reflects added flags
	leak := map[string]any{"path": dir, "ops": []any{map[string]any{"op": "update_block", "block": "a2", "mentions": []any{"fact:rain", "fact:betray"}}}, "expected_revision": 1}
	if rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/story/apply", leak); rec.Code != http.StatusOK || payload["revision"].(float64) != 2 {
		t.Fatalf("apply leak = %d %v", rec.Code, payload)
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/check?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusOK || payload["ok"] != false || !strings.Contains(rec.Body.String(), "knowledge_leak") {
		t.Fatalf("leak check = %d %s", rec.Code, rec.Body.String())
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/simulate?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusOK || payload["ok"] != true || len(payload["steps"].([]any)) != 2 {
		t.Fatalf("simulate = %d %v", rec.Code, payload)
	}
	gateOps := []any{
		map[string]any{"op": "add_flag", "id": "gate"},
		map[string]any{"op": "add_beat", "scene": "sc2", "id": "b3", "role": "payoff", "summary": "打不开", "when": []any{"gate"}},
	}
	if rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/story/apply", map[string]any{"path": dir, "ops": gateOps, "expected_revision": 2}); rec.Code != http.StatusOK || payload["revision"].(float64) != 3 {
		t.Fatalf("apply gate = %d %v", rec.Code, payload)
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/simulate?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusOK || payload["ok"] != false || payload["unreachable"].(float64) != 1 {
		t.Fatalf("unmet simulate = %d %v", rec.Code, payload)
	}

	// export / devices
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/export?path="+storyTestQuery(dir)+"&form=script", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "INT. 茶楼 - NIGHT") {
		t.Fatalf("export = %d %s", rec.Code, rec.Body.String())
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/devices?category=pacing", nil)
	if rec.Code != http.StatusOK || payload["count"].(float64) < 2 {
		t.Fatalf("devices = %d %v", rec.Code, payload)
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/device?id=foreshadow", nil)
	if rec.Code != http.StatusOK || payload["device"].(map[string]any)["label"] != "伏笔" {
		t.Fatalf("device = %d %v", rec.Code, payload)
	}
	if rec, _ := doServerJSON(t, srv, http.MethodGet, "/api/story/device?id=nope", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown device = %d", rec.Code)
	}

	// to-timeline (+ force/conflict)
	out := filepath.Join(t.TempDir(), "cutA")
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/story/to-timeline", map[string]any{"path": dir, "out": out})
	if rec.Code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("to-timeline = %d %v", rec.Code, payload)
	}
	result := payload["result"].(map[string]any)
	if result["captions"].(float64) < 1 || result["duration"].(float64) <= 0 {
		t.Fatalf("to-timeline result = %v", result)
	}
	if rec, _ := doServerJSON(t, srv, http.MethodPost, "/api/story/to-timeline", map[string]any{"path": dir, "out": out}); rec.Code != http.StatusConflict {
		t.Fatalf("to-timeline overwrite = %d", rec.Code)
	}
	if rec, _ := doServerJSON(t, srv, http.MethodPost, "/api/story/to-timeline", map[string]any{"path": dir, "out": out, "force": true}); rec.Code != http.StatusOK {
		t.Fatalf("to-timeline force = %d", rec.Code)
	}

	// instantiate a device (revision is 3 here).
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/story/instantiate", map[string]any{
		"path": dir, "scene": "sc1", "device": "foreshadow", "params": map[string]any{"subject": "密信"}, "expected_revision": 3,
	})
	if rec.Code != http.StatusOK || payload["ok"] != true || payload["revision"].(float64) != 4 {
		t.Fatalf("instantiate = %d %v", rec.Code, payload)
	}
	createdID := payload["createdIds"].(map[string]any)
	if beats := createdID["beats"].([]any); len(beats) != 2 || beats[0] != "foreshadow-1" {
		t.Fatalf("instantiate createdIds = %v", createdID)
	}
	if rec, _ := doServerJSON(t, srv, http.MethodPost, "/api/story/instantiate", map[string]any{
		"path": dir, "scene": "sc1", "device": "foreshadow", "expected_revision": 3,
	}); rec.Code != http.StatusConflict {
		t.Fatalf("instantiate conflict = %d", rec.Code)
	}
	if rec, _ := doServerJSON(t, srv, http.MethodPost, "/api/story/instantiate", map[string]any{
		"path": dir, "scene": "sc1", "device": "nope", "expected_revision": 4,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("instantiate unknown device = %d", rec.Code)
	}
}

func TestStoryKernelAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epK")
	srv := New()

	if rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/story/kernel/create", map[string]any{"path": dir, "name": "雨夜 IP"}); rec.Code != http.StatusOK || payload["revision"].(float64) != 0 {
		t.Fatalf("kernel create = %d %v", rec.Code, payload)
	}
	kops := []any{
		map[string]any{"op": "add_character", "id": "lin", "name": "林"},
		map[string]any{"op": "add_event", "id": "e1", "title": "雨夜结盟", "characters": []any{"lin"}},
		map[string]any{"op": "add_event", "id": "e2", "title": "莫家背叛", "requires": []any{"e1"}},
	}
	rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/story/kernel/apply", map[string]any{"path": dir, "ops": kops, "expected_revision": 0})
	if rec.Code != http.StatusOK || payload["revision"].(float64) != 1 {
		t.Fatalf("kernel apply = %d %v", rec.Code, payload)
	}
	if rec, _ := doServerJSON(t, srv, http.MethodPost, "/api/story/kernel/apply", map[string]any{"path": dir, "ops": map[string]any{"op": "set_meta", "name": "x"}, "expected_revision": 0}); rec.Code != http.StatusConflict {
		t.Fatalf("kernel conflict = %d", rec.Code)
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/kernel?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusOK || payload["counts"].(map[string]any)["events"].(float64) != 2 {
		t.Fatalf("kernel show = %d %v", rec.Code, payload)
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/kernel/check?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("kernel check = %d %v", rec.Code, payload)
	}
	// Script in the same dir anchors to the sibling kernel.
	if rec, _ := doServerJSON(t, srv, http.MethodPost, "/api/story/create", map[string]any{"path": dir, "name": "剧本"}); rec.Code != http.StatusOK {
		t.Fatalf("script create = %d", rec.Code)
	}
	sops := []any{
		map[string]any{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "characters": []any{"lin"}},
		map[string]any{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "结盟", "covers": []any{"e1"}},
		map[string]any{"op": "set_meta", "omits": []any{"e2"}},
	}
	if rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/story/apply", map[string]any{"path": dir, "ops": sops, "expected_revision": 0}); rec.Code != http.StatusOK {
		t.Fatalf("script apply = %d %v", rec.Code, payload)
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/check?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusOK || payload["kernel"] != "ip.xml" || payload["ok"] != true {
		t.Fatalf("anchored check = %d %v", rec.Code, payload)
	}
}

func TestStoryShotsAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark": {Protocol: "volcengine-ark-video", APIKey: "k", BaseURL: "https://ark.example.test", Models: []string{"seedance"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "epShotsAPI")
	srv := New()
	if rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/story/create", map[string]any{"path": dir, "name": "密信"}); rec.Code != http.StatusOK {
		t.Fatalf("create = %d %v", rec.Code, payload)
	}
	scriptOps := []any{
		map[string]any{"op": "add_character", "id": "lin", "name": "林"},
		map[string]any{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}, "goal": "g", "conflict": "c", "outcome": "o"},
		map[string]any{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "对峙"},
		map[string]any{"op": "add_block", "beat": "b1", "id": "s1", "kind": "shot", "framing": "特写", "movement": "缓推", "durationSec": 2.0, "text": "林低头看纸条"},
		map[string]any{"op": "add_block", "beat": "b1", "id": "s2", "kind": "shot", "framing": "全景", "text": "茶楼外雨夜"},
	}
	if rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/story/apply", map[string]any{"path": dir, "ops": scriptOps, "expected_revision": 0}); rec.Code != http.StatusOK {
		t.Fatalf("apply script = %d %v", rec.Code, payload)
	}
	// no ledger yet → 404 with a create hint
	rec, payload := doServerJSON(t, srv, http.MethodGet, "/api/story/shots?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusNotFound || !strings.Contains(payload["error"].(string), "no shots ledger") {
		t.Fatalf("missing ledger = %d %v", rec.Code, payload)
	}
	// create (+ duplicate conflict)
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/story/shots/create", map[string]any{"path": dir})
	if rec.Code != http.StatusOK || payload["ok"] != true || payload["name"] != "密信" {
		t.Fatalf("shots create = %d %v", rec.Code, payload)
	}
	if rec, _ := doServerJSON(t, srv, http.MethodPost, "/api/story/shots/create", map[string]any{"path": dir}); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate shots create = %d", rec.Code)
	}
	// apply: set meta + entries
	shotsOps := []any{
		map[string]any{"op": "set_meta", "stylePrompt": "冷色雨夜", "provider": "ark", "model": "seedance"},
		map[string]any{"op": "add_shot", "block": "s1", "selected": "asset:asset_s1", "approved": true, "prompt": "特写纸条"},
		map[string]any{"op": "add_shot", "block": "s2"},
	}
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/story/shots/apply", map[string]any{"path": dir, "ops": shotsOps, "expected_revision": 0})
	if rec.Code != http.StatusOK || payload["revision"].(float64) != 1 || payload["changed"] != true || !strings.Contains(payload["diff"].(string), "@@ ") {
		t.Fatalf("shots apply = %d %v", rec.Code, payload)
	}
	// stale revision → 409
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/story/shots/apply", map[string]any{"path": dir, "ops": map[string]any{"op": "update_shot", "block": "s2", "note": "x"}, "expected_revision": 0})
	if rec.Code != http.StatusConflict || !strings.Contains(payload["error"].(string), "revision conflict") {
		t.Fatalf("shots conflict = %d %v", rec.Code, payload)
	}
	// board
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/shots?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("shots board = %d %v", rec.Code, payload)
	}
	board := payload["board"].(map[string]any)
	counts := board["counts"].(map[string]any)
	if counts["total"].(float64) != 2 || counts["approved"].(float64) != 1 || counts["selected"].(float64) != 1 || counts["unproduced"].(float64) != 1 {
		t.Fatalf("board counts = %v", counts)
	}
	// block detail carries requirement + genPrompt
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/shots?path="+storyTestQuery(dir)+"&block=s1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("shots block = %d %v", rec.Code, payload)
	}
	detail := payload["detail"].(map[string]any)
	if detail["state"].(map[string]any)["block"] != "s1" || !strings.Contains(detail["genPrompt"].(string), "林低头看纸条") || !strings.Contains(detail["genPrompt"].(string), "Camera: framing 特写, movement 缓推") {
		t.Fatalf("detail = %v", detail)
	}
	// paging
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/shots?path="+storyTestQuery(dir)+"&from=2&limit=1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("shots page = %d", rec.Code)
	}
	if page, _ := payload["page"].(map[string]any); page == nil || page["returned"].(float64) != 1 || page["total"].(float64) != 2 {
		t.Fatalf("page = %v", payload["page"])
	}
	// check + require gate
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/shots/check?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusOK || payload["ok"] != true || !strings.Contains(rec.Body.String(), "shot_unproduced") {
		t.Fatalf("shots check = %d %s", rec.Code, rec.Body.String())
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/shots/check?path="+storyTestQuery(dir)+"&require=approved", nil)
	if rec.Code != http.StatusOK || payload["ok"] != false {
		t.Fatalf("shots check require = %d %v", rec.Code, payload)
	}
	if unmet, _ := payload["unmet"].([]any); len(unmet) != 1 || unmet[0] != "s2" {
		t.Fatalf("unmet = %v", payload["unmet"])
	}
	// produce (dry run plan): prompt/refs/provider/model come from the requirement, meta tags the take.
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/story/shots/produce", map[string]any{"path": dir, "block": "s1", "capability": "video", "dry_run": true})
	if rec.Code != http.StatusOK || payload["ok"] != true || payload["dryRun"] != true || payload["plan"] == nil {
		t.Fatalf("produce dry-run = %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(payload["prompt"].(string), "林低头看纸条") || !strings.Contains(payload["prompt"].(string), "Style: 冷色雨夜") {
		t.Fatalf("produce prompt = %v", payload["prompt"])
	}
	meta := payload["meta"].(map[string]any)
	if meta["shot"] != "s1" || meta["requirement"] != payload["fingerprint"] || !strings.HasSuffix(meta["script"].(string), "script.xml") {
		t.Fatalf("produce meta = %v", meta)
	}
	// story check folds the coverage in
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/story/check?path="+storyTestQuery(dir), nil)
	if rec.Code != http.StatusOK || payload["shotsCoverage"] == nil {
		t.Fatalf("story check coverage = %d %v", rec.Code, payload["shotsCoverage"])
	}
}
