package editing

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/story"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func TestEditingStoryShotsGenerateAndExportTools(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	p, err := project.CreateNamed("Closure", project.CreateOptions{Width: 1280, Height: 720, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	info, err := project.CreateStory(p.Root, "故事一", func(scriptPath string) error {
		doc := story.New("故事一", story.FormStoryboard)
		doc.Revision = 1
		doc.Scenes = []story.Scene{{
			ID: "sc1", IntExt: "EXT", Location: "茶楼", TimeOfDay: "NIGHT",
			Beats: []story.Beat{{ID: "b1", Blocks: []story.Block{{
				ID: "s1", Kind: "shot", Text: "林低头看纸条",
				Shot: &story.Shot{Framing: "wide", Movement: "static", Duration: 2.5},
			}}}},
		}}
		return story.SaveFile(scriptPath, doc)
	})
	if err != nil {
		t.Fatalf("CreateStory: %v", err)
	}
	tl, err := project.CreateTimeline(p.Root, "成片", project.CreateOptions{Width: 1280, Height: 720, FPS: 30, StoryID: info.ID, StoryRevision: 0})
	if err != nil {
		t.Fatalf("CreateTimeline: %v", err)
	}
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark": {Protocol: "volcengine-ark-video", APIKey: "k", BaseURL: "https://ark.example.test", Models: []string{"seedance"}},
	}}
	st := &loopState{
		ctx: context.Background(), cfg: cfg, timeout: time.Minute,
		projectName: p.Manifest.Name, projectRoot: p.Root,
		timelineID: tl.ID, timelineName: tl.Name, target: tl.Path,
		checksByTimeline: map[string]*timeline.CheckReport{}, dirty: map[string]bool{},
	}

	// story_list flags the timeline as stale because story revision 1 != 0.
	list := st.toolStoryList(map[string]any{})
	if !list.ok || !strings.Contains(mustJSON(list.result), `"stale":true`) || !strings.Contains(mustJSON(list.result), `"revision":1`) {
		t.Fatalf("story_list = %+v (%s)", list, mustJSON(list.result))
	}
	show := st.toolStoryShow(map[string]any{})
	if !show.ok || !strings.Contains(mustJSON(show.result), `"sc1"`) || !strings.Contains(mustJSON(show.result), `"totalScenes":1`) && !strings.Contains(mustJSON(show.result), `"scenes"`) {
		t.Fatalf("story_show = %+v (%s)", show, mustJSON(show.result))
	}
	if board := st.toolShotsBoard(map[string]any{}); board.ok {
		t.Fatalf("shots_board without ledger must fail: %+v", board)
	}
	created := st.toolShotsCreate(map[string]any{})
	if !created.ok || !strings.Contains(mustJSON(created.result), `"revision":0`) {
		t.Fatalf("shots_create = %+v (%s)", created, mustJSON(created.result))
	}
	applied := st.toolShotsApply(map[string]any{
		"expected_revision": float64(0),
		"ops":               []any{map[string]any{"op": "add_shot", "block": "s1", "provider": "ark", "model": "seedance"}},
	})
	if !applied.ok || !strings.Contains(mustJSON(applied.result), `"revision":1`) {
		t.Fatalf("shots_apply = %+v (%s)", applied, mustJSON(applied.result))
	}
	produced := st.toolShotsProduce(map[string]any{"block": "s1", "capability": "video", "dry_run": true})
	if !produced.ok || !strings.Contains(mustJSON(produced.result), `"dryRun":true`) || !strings.Contains(mustJSON(produced.result), `"plan"`) || !strings.Contains(mustJSON(produced.result), "林低头看纸条") {
		t.Fatalf("shots_produce = %+v (%s)", produced, mustJSON(produced.result))
	}
	// Generic generate tool (dry run) works for video without a shots ledger.
	genOut := st.toolGenerate(map[string]any{"capability": "video", "prompt": "a paper boat", "provider": "ark", "model": "seedance", "dry_run": true}, "")
	if !genOut.ok || !strings.Contains(mustJSON(genOut.result), `"dryRun":true`) || !strings.Contains(mustJSON(genOut.result), `"plan"`) {
		t.Fatalf("generate = %+v (%s)", genOut, mustJSON(genOut.result))
	}

	// Give the timeline content so the export plan has a duration.
	doc, _, lerr := timeline.Load(tl.Path)
	if lerr != nil {
		t.Fatal(lerr)
	}
	add := st.toolApply(map[string]any{
		"expected_revision": float64(doc.Revision),
		"ops":               []any{map[string]any{"op": "add_overlay", "text": "hello", "at": 0, "for": 2, "preset": "subtitle"}},
	})
	if !add.ok {
		t.Fatalf("add_overlay = %+v (%s)", add, mustJSON(add.result))
	}

	// timeline_export dry run resolves preset/settings and rejects bad options.
	plan := st.toolExport(map[string]any{"preset": "vertical", "dry_run": true})
	if !plan.ok {
		t.Fatalf("export plan = %+v (%s)", plan, mustJSON(plan.result))
	}
	var planPayload map[string]any
	if err := json.Unmarshal([]byte(mustJSON(plan.result)), &planPayload); err != nil {
		t.Fatal(err)
	}
	settings, _ := planPayload["settings"].(map[string]any)
	if settings["width"] != float64(1080) || settings["height"] != float64(1920) {
		t.Fatalf("export plan settings = %v", settings)
	}
	if bad := st.toolExport(map[string]any{"container": "avi", "dry_run": true}); bad.ok {
		t.Fatalf("bad container must fail: %+v", bad)
	}
	if bad := st.toolExport(map[string]any{"save": false, "dry_run": true}); bad.ok {
		t.Fatalf("save=false without out must fail: %+v", bad)
	}
}
