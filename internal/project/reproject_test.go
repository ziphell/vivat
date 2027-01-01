package project

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/story"
)

func TestReprojectTimeline(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	p, err := CreateNamed("ReprojectTest", CreateOptions{Width: 1280, Height: 720, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	info, err := CreateStory(p.Root, "故事一", func(scriptPath string) error {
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
		t.Fatal(err)
	}
	tl, err := CreateTimeline(p.Root, "成片", CreateOptions{Width: 1280, Height: 720, FPS: 30, StoryID: info.ID, StoryRevision: 0})
	if err != nil {
		t.Fatal(err)
	}
	res, err := ReprojectTimeline(p.Root, tl.ID, ReprojectOptions{})
	if err != nil {
		t.Fatalf("reproject: %v", err)
	}
	if res.Skipped || res.StoryRevision != 1 || res.Result == nil || res.Timeline.StoryRevision != 1 || res.Result.Cards == 0 {
		b, _ := json.Marshal(res)
		t.Fatalf("reproject result = %s", b)
	}
	if res.Check == nil || !res.Check.OK {
		t.Fatalf("reproject check = %+v", res.Check)
	}
	again, err := ReprojectTimeline(p.Root, "成片", ReprojectOptions{StoryRef: info.ID})
	if err != nil || !again.Skipped || !again.UpToDate || !strings.Contains(again.Reason, "force") {
		b, _ := json.Marshal(again)
		t.Fatalf("reproject skip = %s err=%v", b, err)
	}
	forced, err := ReprojectTimeline(p.Root, tl.ID, ReprojectOptions{Force: true})
	if err != nil || forced.Skipped || forced.Result == nil {
		b, _ := json.Marshal(forced)
		t.Fatalf("reproject force = %s err=%v", b, err)
	}
	// Unlinked timeline with no story ref is rejected.
	plain, err := CreateTimeline(p.Root, "独立剪", CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReprojectTimeline(p.Root, plain.ID, ReprojectOptions{}); err == nil || !strings.Contains(err.Error(), "not linked") {
		t.Fatalf("unlinked timeline error = %v", err)
	}
}
