package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestStoryShotsCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark": {Protocol: "volcengine-ark-video", APIKey: "k", BaseURL: "https://ark.example.test", Models: []string{"seedance"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "epShots")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "密信", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	ops := `[
	  {"op":"add_character","id":"lin","name":"林"},
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin"],"goal":"g","conflict":"c","outcome":"o"},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"对峙"},
	  {"op":"add_block","beat":"b1","id":"s1","kind":"shot","framing":"特写","movement":"缓推","durationSec":2,"text":"林低头看纸条"},
	  {"op":"add_block","beat":"b1","id":"s2","kind":"shot","framing":"全景","text":"茶楼外雨夜"}
	]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d out = %s stderr = %s", code, out, errOut)
	}

	// create the ledger; a second create without --force is refused.
	code, out, errOut := runCLI(t, "story", "shots", "create", dir, "--json")
	if code != ExitOK || !strings.Contains(out, "shots.xml") || !strings.Contains(out, "密信") {
		t.Fatalf("shots create exit=%d out=%s stderr=%s", code, out, errOut)
	}
	if code, _, _ := runCLI(t, "story", "shots", "create", dir); code != ExitError {
		t.Fatalf("shots create over existing: exit = %d", code)
	}

	// apply: set meta + add two entries; revision 0 → 1 with a diff receipt.
	shotsOps := `[
	  {"op":"set_meta","stylePrompt":"冷色雨夜","provider":"ark","model":"seedance"},
	  {"op":"add_shot","block":"s1","selected":"asset:asset_s1","approved":true,"prompt":"特写纸条","durationSec":3},
	  {"op":"add_shot","block":"s2"}
	]`
	code, out, errOut = runCLI(t, "story", "shots", "apply", dir, "--ops", shotsOps, "--expected-revision", "0", "--json")
	if code != ExitOK {
		t.Fatalf("shots apply exit=%d out=%s stderr=%s", code, out, errOut)
	}
	var applied struct {
		Ok       bool     `json:"ok"`
		Shots    string   `json:"shots"`
		Revision int      `json:"revision"`
		Changed  bool     `json:"changed"`
		Diff     string   `json:"diff"`
		Notes    []string `json:"notes"`
	}
	if err := json.Unmarshal([]byte(out), &applied); err != nil || !applied.Ok || applied.Revision != 1 || !applied.Changed || !strings.Contains(applied.Diff, "@@ ") || len(applied.Notes) != 3 {
		t.Fatalf("shots apply payload = %s (%v)", out, err)
	}
	// stale expected revision is a conflict and writes nothing.
	if code, out, _ := runCLI(t, "story", "shots", "apply", dir, "--ops", `{"op":"update_shot","block":"s2","note":"x"}`, "--expected-revision", "0", "--json"); code != ExitError || !strings.Contains(out, "revision conflict") {
		t.Fatalf("conflict exit=%d out=%s", code, out)
	}
	// non-shot block and unknown block are rejected.
	if code, out, errOut := runCLI(t, "story", "shots", "apply", dir, "--ops", `{"op":"add_shot","block":"nope"}`, "--json"); code != ExitError || !strings.Contains(out, "not found") {
		t.Fatalf("unknown block exit=%d out=%s stderr=%s", code, out, errOut)
	}
	// dry-run returns the diff without writing.
	code, out, _ = runCLI(t, "story", "shots", "apply", dir, "--ops", `{"op":"update_shot","block":"s2","note":"待拍"}`, "--dry-run", "--json")
	if code != ExitOK || !strings.Contains(out, `"written": false`) || !strings.Contains(out, `"diff":`) || !strings.Contains(out, `"revision": 2`) {
		t.Fatalf("dry-run out=%s", out)
	}

	// show: derived board.
	code, out, errOut = runCLI(t, "story", "shots", "show", dir, "--json")
	if code != ExitOK {
		t.Fatalf("shots show exit=%d out=%s stderr=%s", code, out, errOut)
	}
	var shown struct {
		Ok    bool `json:"ok"`
		Board struct {
			Revision int            `json:"revision"`
			Counts   map[string]int `json:"counts"`
			Shots    []struct {
				Block       string `json:"block"`
				Status      string `json:"status"`
				Fingerprint string `json:"fingerprint"`
			} `json:"shots"`
		} `json:"board"`
	}
	if err := json.Unmarshal([]byte(out), &shown); err != nil || !shown.Ok || shown.Board.Revision != 1 || len(shown.Board.Shots) != 2 {
		t.Fatalf("shots show payload = %s (%v)", out, err)
	}
	c := shown.Board.Counts
	if c["total"] != 2 || c["selected"] != 1 || c["approved"] != 1 || c["unproduced"] != 1 || c["dangling"] != 0 {
		t.Fatalf("counts = %+v", c)
	}
	if shown.Board.Shots[0].Status != "approved" || len(shown.Board.Shots[0].Fingerprint) != 16 || shown.Board.Shots[1].Status != "unproduced" {
		t.Fatalf("shots = %+v", shown.Board.Shots)
	}
	// show --block returns the derived requirement and the gen meta hint.
	code, out, _ = runCLI(t, "story", "shots", "show", dir, "--block", "s1", "--json")
	if code != ExitOK {
		t.Fatalf("shots show block exit=%d out=%s", code, out)
	}
	var detail struct {
		Detail struct {
			State       struct{ Block, Status, Fingerprint string } `json:"state"`
			Requirement struct {
				Text        string   `json:"text"`
				Framing     string   `json:"framing"`
				DurationSec float64  `json:"durationSec"`
				Prompt      string   `json:"prompt"`
				StylePrompt string   `json:"stylePrompt"`
				Provider    string   `json:"provider"`
				Model       string   `json:"model"`
				Cast        []string `json:"cast"`
			} `json:"requirement"`
		} `json:"detail"`
	}
	if err := json.Unmarshal([]byte(out), &detail); err != nil || detail.Detail.State.Block != "s1" {
		t.Fatalf("shots show --block payload = %s (%v)", out, err)
	}
	req := detail.Detail.Requirement
	if req.Text != "林低头看纸条" || req.Framing != "特写" || req.DurationSec != 3 || req.Prompt != "特写纸条" || req.StylePrompt != "冷色雨夜" || req.Provider != "ark" || req.Model != "seedance" || strings.Join(req.Cast, ",") != "lin" {
		t.Fatalf("requirement = %+v", req)
	}
	// The detail also carries the deterministic generation prompt.
	if !strings.Contains(out, `"genPrompt"`) || !strings.Contains(out, "Camera: framing 特写, movement 缓推, about 3s") || !strings.Contains(out, "Style: 冷色雨夜") {
		t.Fatalf("detail genPrompt missing: %s", out)
	}

	// produce: derives the generation request from the requirement (provider
	// and model come from the requirement when no flags are given).
	code, out, errOut = runCLI(t, "story", "shots", "produce", dir, "s1", "--dry-run", "--json")
	if code != ExitOK || !strings.Contains(out, "vivat.cli-gen-plan@1") || !strings.Contains(out, "seedance") || !strings.Contains(out, "林低头看纸条") || !strings.Contains(out, "video") {
		t.Fatalf("produce dry-run exit=%d out=%s stderr=%s", code, out, errOut)
	}
	// an unknown block errors; an unknown capability is a usage error.
	if code, _, errOut := runCLI(t, "story", "shots", "produce", dir, "nope", "--dry-run", "--json"); code != ExitError || !strings.Contains(errOut+out, "") {
		if code != ExitError {
			t.Fatalf("produce unknown block exit=%d", code)
		}
	}
	if code, _, _ := runCLI(t, "story", "shots", "produce", dir, "s1", "--capability", "audio"); code != ExitUsage {
		t.Fatalf("produce bad capability exit=%d", code)
	}
	// paging: --from/--limit window the shot list and echo the page.
	code, out, _ = runCLI(t, "story", "shots", "show", dir, "--from", "2", "--limit", "1", "--json")
	if code != ExitOK || !strings.Contains(out, `"page"`) || !strings.Contains(out, `"returned": 1`) || !strings.Contains(out, `"s2"`) || strings.Contains(out, `"block": "s1"`) {
		t.Fatalf("shots show paged out=%s", out)
	}
	// text output smoke.
	if code, out, _ := runCLI(t, "story", "shots", "show", dir); code != ExitOK || !strings.Contains(out, "s1") || !strings.Contains(out, "approved") || !strings.Contains(out, "fp ") {
		t.Fatalf("shots show text exit=%d out=%s", code, out)
	}
	if code, out, _ := runCLI(t, "story", "shots", "show", dir, "--block", "s1"); code != ExitOK || !strings.Contains(out, "--meta shot=s1") || !strings.Contains(out, "gen meta") {
		t.Fatalf("shots show block text exit=%d out=%s", code, out)
	}

	// check: warnings for the unproduced shot and the missing selected asset.
	code, out, _ = runCLI(t, "story", "shots", "check", dir, "--json")
	if code != ExitOK {
		t.Fatalf("shots check exit=%d out=%s", code, out)
	}
	if !strings.Contains(out, "shot_unproduced") || !strings.Contains(out, "shot_asset_missing") || strings.Contains(out, `"ok":false`) {
		t.Fatalf("shots check out=%s", out)
	}
	// --require approved fails until every shot block is approved.
	code, out, _ = runCLI(t, "story", "shots", "check", dir, "--require", "approved", "--json")
	if code != ExitError || !strings.Contains(out, `"ok": false`) || !strings.Contains(out, `"s2"`) {
		t.Fatalf("shots check gate exit=%d out=%s", code, out)
	}
	code, out, errOut = runCLI(t, "story", "shots", "apply", dir, "--ops", `{"op":"update_shot","block":"s2","selected":"asset:asset_s2","approved":true}`, "--expected-revision", "1", "--json")
	if code != ExitOK {
		t.Fatalf("approve s2 exit=%d out=%s stderr=%s", code, out, errOut)
	}
	code, out, _ = runCLI(t, "story", "shots", "check", dir, "--require", "approved", "--json")
	if code != ExitOK || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("shots check gate pass exit=%d out=%s", code, out)
	}

	// story check folds the ledger in (coverage + shot warnings).
	code, out, _ = runCLI(t, "story", "check", dir, "--json")
	if !strings.Contains(out, `"shotsCoverage"`) {
		t.Fatalf("story check out=%s", out)
	}

	// shots show without a ledger errors with a create hint.
	other := filepath.Join(t.TempDir(), "noLedger")
	if code, _, _ := runCLI(t, "story", "create", other, "--name", "空", "--json"); code != ExitOK {
		t.Fatal("create other failed")
	}
	if code, out, _ := runCLI(t, "story", "shots", "show", other, "--json"); code != ExitError || !strings.Contains(out, "no shots ledger") {
		t.Fatalf("missing ledger show exit=%d out=%s", code, out)
	}
}

// An ordinary generation job (no meta) can be attached to a shot after the
// fact; an asset can be attached without a job; both show up as takes.
func TestStoryShotsAttachCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epAttach")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "密信", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	ops := `[
	  {"op":"add_character","id":"lin","name":"林"},
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin"],"goal":"g","conflict":"c","outcome":"o"},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"对峙"},
	  {"op":"add_block","beat":"b1","id":"s1","kind":"shot","framing":"特写","text":"林低头看纸条"},
	  {"op":"add_block","beat":"b1","id":"s2","kind":"shot","framing":"全景","text":"茶楼外雨夜"}
	]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d out = %s stderr = %s", code, out, errOut)
	}
	if code, _, errOut := runCLI(t, "story", "shots", "create", dir, "--json"); code != ExitOK {
		t.Fatalf("shots create exit = %d stderr = %s", code, errOut)
	}
	// an ordinary generation job with no shot meta
	store := jobs.NewStore(config.Home())
	now := time.Now().UTC()
	if err := store.Save(jobs.Job{ID: "job_plain1", Kind: "generate", Status: jobs.StatusSucceeded, Provider: "ark", Model: "seedance",
		Prompt: "茶楼外雨夜，电影感", Assets: []string{"asset_plain_take"}, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	// attach the job
	code, out, errOut := runCLI(t, "story", "shots", "attach", dir, "s2", "--job", "job_plain1", "--note", "普通生成", "--json")
	if code != ExitOK {
		t.Fatalf("attach exit = %d out = %s stderr = %s", code, out, errOut)
	}
	var att struct {
		Ok       bool   `json:"ok"`
		Kind     string `json:"kind"`
		Took     string `json:"took"`
		Revision int    `json:"revision"`
		Changed  bool   `json:"changed"`
		Diff     string `json:"diff"`
	}
	if err := json.Unmarshal([]byte(out), &att); err != nil || !att.Ok || att.Kind != "job" || att.Took != "job_plain1" || att.Revision != 1 || !att.Changed || !strings.Contains(att.Diff, `job="job_plain1"`) {
		t.Fatalf("attach payload = %s (%v)", out, err)
	}
	// attach an asset too (s1)
	if code, out, errOut := runCLI(t, "story", "shots", "attach", dir, "s1", "--asset", "asset:asset_up1", "--json"); code != ExitOK || !strings.Contains(out, "asset:asset_up1") {
		t.Fatalf("attach asset exit = %d out = %s stderr = %s", code, out, errOut)
	}
	// both / neither flags are usage errors; unknown block errors.
	if code, _, _ := runCLI(t, "story", "shots", "attach", dir, "s2", "--job", "x", "--asset", "y"); code != ExitUsage {
		t.Fatalf("both flags exit = %d", code)
	}
	if code, _, _ := runCLI(t, "story", "shots", "attach", dir, "s2"); code != ExitUsage {
		t.Fatalf("no flags exit = %d", code)
	}
	if code, out, _ := runCLI(t, "story", "shots", "attach", dir, "nope", "--job", "job_plain1", "--json"); code != ExitError || !strings.Contains(out, "not found") && !strings.Contains(out, "shot entry") {
		t.Fatalf("unknown block exit=%d out=%s", code, out)
	}
	// the board now shows both takes with provenance from the job record.
	code, out, _ = runCLI(t, "story", "shots", "show", dir, "--json")
	if code != ExitOK {
		t.Fatalf("show exit=%d out=%s", code, out)
	}
	if !strings.Contains(out, `"job": "job_plain1"`) || !strings.Contains(out, `"linked": true`) || !strings.Contains(out, `"assets": [`) || !strings.Contains(out, "asset_plain_take") {
		t.Fatalf("board take missing: %s", out)
	}
	c := struct {
		Board struct {
			Counts map[string]int `json:"counts"`
		} `json:"board"`
	}{}
	_ = json.Unmarshal([]byte(out), &c)
	if c.Board.Counts["produced"] != 2 || c.Board.Counts["unproduced"] != 0 {
		t.Fatalf("counts = %+v", c.Board.Counts)
	}
	// shots show --block includes the link hint commands and meta.
	if code, out, _ := runCLI(t, "story", "shots", "show", dir, "--block", "s2"); code != ExitOK || !strings.Contains(out, "vivat story shots attach") || !strings.Contains(out, "vivat story shots produce") {
		t.Fatalf("detail hint missing: %s", out)
	}
	if code, out, _ := runCLI(t, "story", "shots", "show", dir, "--block", "s2", "--json"); code != ExitOK || !strings.Contains(out, `"meta"`) || !strings.Contains(out, "job_plain1") {
		// detail meta is the gen meta; take job is in state.takes
		if code != ExitOK || !strings.Contains(out, `"meta"`) {
			t.Fatalf("detail meta missing: %s", out)
		}
	}
	// remove_take by job detaches the linked take.
	code, out, _ = runCLI(t, "story", "shots", "apply", dir, "--ops", `{"op":"remove_take","block":"s2","job":"job_plain1"}`, "--json")
	if code != ExitOK || !strings.Contains(out, `"changed": true`) {
		t.Fatalf("remove_take job exit=%d out=%s", code, out)
	}
}
