package project

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/timeline"
)

func isGeneratedTimelineID(id string) bool {
	return len(id) == timelineIDLength && strings.HasPrefix(id, "t") && validTimelineID(id)
}

func TestInitLoadAndTimelineLifecycle(t *testing.T) {
	root := filepath.Join(t.TempDir(), "my-series")
	p, err := Init(root, "我的短剧", CreateOptions{Width: 1280, Height: 720, FPS: 25})
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if p.Manifest.Kind != ManifestKind || p.Manifest.Name != "我的短剧" || len(p.Manifest.Timelines) != 1 {
		t.Fatalf("manifest = %+v", p.Manifest)
	}
	first := p.Manifest.Timelines[0]
	if !isGeneratedTimelineID(first.ID) || first.Name != InitialTimelineName || first.Path != first.ID+"/"+timeline.DefaultSourceFile {
		t.Fatalf("initial timeline = %+v", first)
	}
	firstID := first.ID
	if info := p.Info(); info.DefaultTimeline != firstID {
		t.Fatalf("default timeline = %q", info.DefaultTimeline)
	}
	for _, sub := range []string{firstID + "/" + timeline.DefaultSourceFile, "media", "fonts", "templates", "notes"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(sub))); err != nil {
			t.Fatalf("missing %s: %v", sub, err)
		}
	}
	if _, err := Init(root, "again", CreateOptions{}); !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate init err = %v, want ErrExists", err)
	}
	load, err := Load(root)
	if err != nil || len(load.Manifest.Timelines) != 1 {
		t.Fatalf("load = %+v, %v", load, err)
	}
	ref, err := load.Timeline(firstID)
	if err != nil || ref.Entry.ID != firstID || !strings.HasSuffix(ref.SourcePath, filepath.Join(firstID, "index.tlml.html")) {
		t.Fatalf("timeline ref = %+v, %v", ref, err)
	}
	doc, _, err := timeline.Load(ref.SourcePath)
	if err != nil || doc.Width != 1280 || doc.Height != 720 || doc.FPS != 25 {
		t.Fatalf("skeleton = %+v, %v", doc, err)
	}

	// create another timeline: id is generated, title is the caller's
	verticalInfo, err := CreateTimeline(root, "竖版 9:16", CreateOptions{Width: 1080, Height: 1920, FPS: 30})
	if err != nil {
		t.Fatalf("create timeline: %v", err)
	}
	verticalID := verticalInfo.ID
	if !isGeneratedTimelineID(verticalID) || verticalID == firstID || verticalInfo.Name != "竖版 9:16" {
		t.Fatalf("vertical info = %+v", verticalInfo)
	}
	// put a file into the timeline folder, duplicate must copy it (by unique title)
	extra := filepath.Join(root, verticalID, "poster.png")
	if err := os.WriteFile(extra, []byte("poster-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	epInfo, err := DuplicateTimeline(root, "竖版 9:16", "第 1 集")
	if err != nil {
		t.Fatalf("duplicate: %v", err)
	}
	epID := epInfo.ID
	if !isGeneratedTimelineID(epID) || epID == verticalID || epID == firstID || epInfo.Name != "第 1 集" {
		t.Fatalf("duplicate info = %+v", epInfo)
	}
	if got, err := os.ReadFile(filepath.Join(root, epID, "poster.png")); err != nil || string(got) != "poster-bytes" {
		t.Fatalf("copied asset = %q, %v", got, err)
	}
	if _, err := DuplicateTimeline(root, "missing", "x"); err == nil {
		t.Fatal("duplicate unknown source should fail")
	}

	if _, err := RenameTimeline(root, epID, "第 1 集 · 初剪"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	// every timeline can be renamed, including the first/default one; reference by title or id
	renamedFirst, err := RenameTimeline(root, InitialTimelineName, "正片")
	if err != nil || renamedFirst.ID != firstID || renamedFirst.Name != "正片" {
		t.Fatalf("rename first = %+v, %v", renamedFirst, err)
	}
	info, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Timelines) != 3 || info.DefaultTimeline != firstID {
		t.Fatalf("timelines = %+v", info)
	}
	foundRenamed := false
	for _, tl := range info.Timelines {
		if tl.ID == epID {
			foundRenamed = tl.Name == "第 1 集 · 初剪" && tl.Width == 1080 && tl.Height == 1920 && tl.Revision == 1
		}
	}
	if !foundRenamed {
		t.Fatalf("renamed timeline info = %+v", info.Timelines)
	}

	// reorder by unique title: moving a timeline to position 0 makes it the default
	moved, err := MoveTimeline(root, "竖版 9:16", 0)
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	if moved.DefaultTimeline != verticalID || len(moved.Timelines) != 3 || moved.Timelines[0].ID != verticalID || moved.Timelines[1].ID != firstID || moved.Timelines[2].ID != epID {
		t.Fatalf("move result = %+v", moved)
	}
	if _, err := MoveTimeline(root, verticalID, -1); !errors.Is(err, ErrInvalid) {
		t.Fatalf("move negative err = %v", err)
	}
	if _, err := MoveTimeline(root, verticalID, 3); !errors.Is(err, ErrInvalid) {
		t.Fatalf("move out of range err = %v", err)
	}
	reloaded, err := Load(root)
	if err != nil || reloaded.DefaultTimelineID() != verticalID || reloaded.Manifest.Timelines[0].Order != 0 || reloaded.Manifest.Timelines[1].Order != 1 {
		t.Fatalf("reloaded order = %+v, %v", reloaded, err)
	}

	// removing the first (default) timeline hands the default to the next timeline
	info, err = RemoveTimeline(root, verticalID)
	if err != nil {
		t.Fatalf("remove first: %v", err)
	}
	if info.DefaultTimeline != firstID {
		t.Fatalf("default after removing first = %q", info.DefaultTimeline)
	}
	if _, err := os.Stat(filepath.Join(root, verticalID)); !os.IsNotExist(err) {
		t.Fatalf("removed timeline dir still exists: %v", err)
	}
	if _, err := RemoveTimeline(root, "第 1 集 · 初剪"); err != nil {
		t.Fatalf("remove by title: %v", err)
	}
	// only the last remaining timeline cannot be removed
	if _, err := RemoveTimeline(root, firstID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("remove last err = %v", err)
	}
}

func TestAutoTitlesAndGeneratedIDs(t *testing.T) {
	root := filepath.Join(t.TempDir(), "titles")
	if _, err := Init(root, "Titles", CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	second, err := CreateTimeline(root, "", CreateOptions{})
	if err != nil {
		t.Fatalf("create auto title: %v", err)
	}
	if second.Name != "时间线 02" || !isGeneratedTimelineID(second.ID) {
		t.Fatalf("second = %+v", second)
	}
	// titles can be renamed and reused; ids stay unique
	if _, err := RenameTimeline(root, second.ID, "正片"); err != nil {
		t.Fatal(err)
	}
	third, err := CreateTimeline(root, "", CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if third.Name != "时间线 02" || third.ID == second.ID {
		t.Fatalf("third = %+v (second id %s)", third, second.ID)
	}
	// duplicate titles are allowed; resolving by title is ambiguous, ids remain unique
	a, err := CreateTimeline(root, "同名", CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := CreateTimeline(root, "同名", CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == b.ID || !isGeneratedTimelineID(a.ID) || !isGeneratedTimelineID(b.ID) {
		t.Fatalf("same-title ids = %s / %s", a.ID, b.ID)
	}
	if _, err := ResolveNamedTimeline(root, "同名"); err == nil || !strings.Contains(err.Error(), a.ID) || !strings.Contains(err.Error(), b.ID) {
		t.Fatalf("ambiguous title err = %v", err)
	}
}

func TestManifestValidationAndSafety(t *testing.T) {
	root := filepath.Join(t.TempDir(), "proj")
	if _, err := Init(root, "P", CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	writeManifest := func(m Manifest) {
		raw, _ := json.Marshal(m)
		if err := os.WriteFile(filepath.Join(root, ManifestFileName), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	base := Manifest{Kind: ManifestKind, SchemaVersion: SchemaVersion, Name: "P", Stories: []StoryEntry{}, Timelines: []TimelineEntry{
		{ID: "timeline-01", Name: InitialTimelineName, Path: "timeline-01/index.tlml.html", Order: 0},
	}}

	cases := []struct {
		name string
		edit func(*Manifest)
	}{
		{"wrong kind", func(m *Manifest) { m.Kind = "other" }},
		{"old schema", func(m *Manifest) { m.SchemaVersion = 1 }},
		{"duplicate id", func(m *Manifest) { m.Timelines = append(m.Timelines, m.Timelines[0]) }},
		{"escape path", func(m *Manifest) { m.Timelines[0].Path = "../outside/index.tlml.html" }},
		{"absolute path", func(m *Manifest) { m.Timelines[0].Path = filepath.Join(root, "timeline-01", "index.tlml.html") }},
		{"reserved path", func(m *Manifest) { m.Timelines[0].Path = "media/index.tlml.html" }},
		{"no timelines", func(m *Manifest) { m.Timelines = nil }},
	}
	for _, tc := range cases {
		m := base
		m.Timelines = append([]TimelineEntry(nil), base.Timelines...)
		tc.edit(&m)
		writeManifest(m)
		if _, err := Load(root); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: err = %v, want ErrInvalid", tc.name, err)
		}
	}
	// display order is normalized on load; the lowest Order is the default timeline
	orderTest := Manifest{Kind: ManifestKind, SchemaVersion: SchemaVersion, Name: "P", Stories: []StoryEntry{}, Timelines: []TimelineEntry{
		{ID: "a", Name: "A", Path: "a/index.tlml.html", Order: 1},
		{ID: "b", Name: "B", Path: "b/index.tlml.html", Order: 0},
	}}
	writeManifest(orderTest)
	ordered, err := Load(root)
	if err != nil || ordered.DefaultTimelineID() != "b" || ordered.Manifest.Timelines[0].ID != "b" || ordered.Manifest.Timelines[1].Order != 1 {
		t.Fatalf("order normalization = %+v, %v", ordered, err)
	}
	// missing manifest
	if _, err := Load(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing project err = %v", err)
	}
}

func TestResolveRootAcceptsManifestPath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "p2")
	p, err := Init(root, "P2", CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defaultID := p.DefaultTimelineID()
	ref, err := ResolveTimeline(filepath.Join(root, ManifestFileName), defaultID)
	if err != nil {
		t.Fatalf("resolve manifest path: %v", err)
	}
	if !strings.HasSuffix(ref.SourcePath, filepath.Join("p2", defaultID, "index.tlml.html")) {
		t.Fatalf("source = %s", ref.SourcePath)
	}
}

func TestResolveNamedTimelines(t *testing.T) {
	root := filepath.Join(t.TempDir(), "series")
	p, err := Init(root, "Series", CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	firstID := p.DefaultTimelineID()
	vertical, err := CreateTimeline(root, "竖版 9:16", CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ep, err := DuplicateTimeline(root, firstID, "第 1 集")
	if err != nil {
		t.Fatal(err)
	}
	// by id, by title (case-insensitive), and both at once
	refs, warnings, err := ResolveNamedTimelines(root, []string{firstID, "竖版 9:16", strings.ToUpper(ep.ID)}, false)
	if err != nil || len(warnings) != 0 || len(refs) != 3 {
		t.Fatalf("refs=%v warnings=%v err=%v", refs, warnings, err)
	}
	if refs[1].Entry.ID != vertical.ID || filepath.Base(refs[1].Dir) != vertical.ID {
		t.Fatalf("title lookup ref = %+v", refs[1])
	}
	// duplicates dedupe with warning (the initial timeline's id and title both name it)
	refs, warnings, err = ResolveNamedTimelines(root, []string{firstID, InitialTimelineName, strings.ToUpper(firstID)}, false)
	if err != nil || len(refs) != 1 || len(warnings) == 0 {
		t.Fatalf("dedupe refs=%v warnings=%v err=%v", refs, warnings, err)
	}
	// all follows order
	refs, _, err = ResolveNamedTimelines(root, nil, true)
	if err != nil || len(refs) != 3 || refs[0].Entry.ID != firstID || refs[2].Entry.ID != ep.ID {
		t.Fatalf("all refs=%v err=%v", refs, err)
	}
	// unknown + empty selection
	if _, _, err := ResolveNamedTimelines(root, []string{"missing"}, false); err == nil || !strings.Contains(err.Error(), "available:") {
		t.Fatalf("unknown err = %v", err)
	}
	if _, _, err := ResolveNamedTimelines(root, nil, false); err == nil {
		t.Fatal("empty selection should fail")
	}
	// ambiguous title refused listing ids
	p, err = Load(root)
	if err != nil {
		t.Fatal(err)
	}
	p.Manifest.Timelines[0].Name = "Shared"
	p.Manifest.Timelines[1].Name = "Shared"
	if err := p.saveUnlocked(); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveNamedTimeline(root, "shared"); err == nil || !strings.Contains(err.Error(), firstID) || !strings.Contains(err.Error(), vertical.ID) {
		t.Fatalf("ambiguous err = %v", err)
	}
}

func TestNamedProjectStore(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	p, err := CreateNamed("我的短剧", CreateOptions{Width: 320, Height: 180, FPS: 24})
	if err != nil {
		t.Fatal(err)
	}
	if p.Root == "" || filepath.Dir(p.Root) != StoreDir() {
		t.Fatalf("project root %q not under store %q", p.Root, StoreDir())
	}
	id := filepath.Base(p.Root)
	if id == "" || !strings.HasPrefix(id, "project-") {
		t.Fatalf("slug for non-ascii name = %q", id)
	}
	if first := p.Manifest.Timelines[0]; !isGeneratedTimelineID(first.ID) || first.Name != InitialTimelineName {
		t.Fatalf("initial timeline = %+v", first)
	}
	// load by display name, id (case-insensitive) and manifest path
	for _, ref := range []string{"我的短剧", id, strings.ToUpper(id), p.ManifestPath} {
		got, lerr := Load(ref)
		if lerr != nil || got.Root != p.Root {
			t.Fatalf("Load(%q) = %+v, %v", ref, got, lerr)
		}
	}
	// duplicate name refused
	if _, err := CreateNamed("我的短剧", CreateOptions{}); !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate create err = %v", err)
	}
	// ASCII name uses ASCII slug
	p2, err := CreateNamed("Series Show", CreateOptions{})
	if err != nil || filepath.Base(p2.Root) != "series-show" {
		t.Fatalf("ascii project = %+v, %v", p2, err)
	}
	infos, warnings, err := ListProjects()
	if err != nil || len(warnings) != 0 || len(infos) != 2 {
		t.Fatalf("ListProjects = %v warnings=%v err=%v", infos, warnings, err)
	}
	// timelines and named export resolution work through the project name
	created, err := CreateTimeline("我的短剧", "竖版", CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := ResolveTimeline("我的短剧", created.ID)
	if err != nil || filepath.Base(ref.Dir) != created.ID {
		t.Fatalf("ResolveTimeline by name = %+v, %v", ref, err)
	}
	refs, _, err := ResolveNamedTimelines("我的短剧", []string{"竖版"}, false)
	if err != nil || len(refs) != 1 || refs[0].Entry.ID != created.ID {
		t.Fatalf("ResolveNamedTimelines by project name = %+v, %v", refs, err)
	}
	// rename keeps root/id and timelines; old name stops resolving
	beforeInfo, err := List("我的短剧")
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := RenameProject("我的短剧", "新剧名")
	if err != nil || renamed.Name != "新剧名" || renamed.ID != id || renamed.Root != p.Root || len(renamed.Timelines) != len(beforeInfo.Timelines) {
		t.Fatalf("rename project = %+v, %v", renamed, err)
	}
	if _, err := Load("我的短剧"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old project name still resolves: %v", err)
	}
	if got, err := Load("新剧名"); err != nil || got.Root != p.Root {
		t.Fatalf("renamed project load = %+v, %v", got, err)
	}
	if ref, err := ResolveTimeline("新剧名", created.ID); err != nil || filepath.Base(ref.Dir) != created.ID {
		t.Fatalf("timeline after rename = %+v, %v", ref, err)
	}
	// duplicate name (case-insensitive) refused; empty/path names invalid
	if _, err := RenameProject(p.Root, "series show"); !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate rename err = %v", err)
	}
	if _, err := RenameProject(p.Root, " "); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty rename err = %v", err)
	}
	if _, err := RenameProject(p.Root, "../escape"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("path rename err = %v", err)
	}
	// bare unknown name is refused (not treated as a relative path)
	if _, err := Load("not-a-project"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown name err = %v", err)
	}
}

func TestProjectStoriesAndConstraints(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	p, err := CreateNamed("StoryProject", CreateOptions{Width: 1280, Height: 720, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	info, err := CreateStory(p.Root, "第一集", func(scriptPath string) error {
		return os.WriteFile(scriptPath, []byte("<script-source version=\"1\"></script-source>"), 0o644)
	})
	if err != nil {
		t.Fatalf("CreateStory: %v", err)
	}
	if info.ID == "" || len(info.ID) != 8 || info.Name != "第一集" || info.Path != filepath.Join(p.Root, "stories", info.ID, "script.xml") {
		t.Fatalf("story info = %+v", info)
	}
	if _, err := os.Stat(info.Path); err != nil {
		t.Fatalf("story file missing: %v", err)
	}
	// Lookup by id/name, rename.
	if ref, err := ResolveStory(p.Root, "第一集"); err != nil || ref.Entry.ID != info.ID {
		t.Fatalf("ResolveStory name = %+v err=%v", ref, err)
	}
	renamed, err := RenameStory(p.Root, info.ID, "EP01")
	if err != nil || renamed.Name != "EP01" {
		t.Fatalf("RenameStory = %+v err=%v", renamed, err)
	}
	// Timeline linked to a story must record valid story id/revision; invalid id rejected.
	if _, err := CreateTimeline(p.Root, "bad", CreateOptions{StoryID: "s-missing"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown story timeline err = %v", err)
	}
	tl, err := CreateTimeline(p.Root, "第一集粗剪", CreateOptions{Width: 1080, Height: 1920, FPS: 30, StoryID: info.ID, StoryRevision: 3})
	if err != nil {
		t.Fatalf("CreateTimeline with story: %v", err)
	}
	if tl.StoryID != info.ID || tl.StoryRevision != 3 {
		t.Fatalf("timeline story link = %+v", tl)
	}
	dup, err := DuplicateTimeline(p.Root, tl.ID, "第一集竖版")
	if err != nil || dup.StoryID != info.ID || dup.StoryRevision != 3 {
		t.Fatalf("duplicate timeline story link = %+v err=%v", dup, err)
	}
	// Story referenced by timelines cannot be removed.
	if err := RemoveStory(p.Root, info.ID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("removing referenced story err = %v", err)
	}
	// Unreferenced story can be removed with its directory.
	other, err := CreateStory(p.Root, "草稿", func(scriptPath string) error {
		return os.WriteFile(scriptPath, []byte("<script-source version=\"1\"></script-source>"), 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := RemoveStory(p.Root, other.ID); err != nil {
		t.Fatalf("RemoveStory unreferenced: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(other.Path)); !os.IsNotExist(err) {
		t.Fatalf("removed story dir still exists: %v", err)
	}
	loaded, err := Load(p.Root)
	if err != nil || len(loaded.Manifest.Stories) != 1 || loaded.Manifest.Stories[0].ID != info.ID {
		t.Fatalf("manifest stories = %+v err=%v", loaded, err)
	}
	// Manifest constraints: canonical story path, shared id namespace, unknown story link.
	writeManifest := func(m Manifest) {
		raw, _ := json.Marshal(m)
		if err := os.WriteFile(filepath.Join(p.Root, ManifestFileName), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	base := Manifest{Kind: ManifestKind, SchemaVersion: SchemaVersion, Name: "P",
		Stories:   []StoryEntry{{ID: info.ID, Name: "EP01", Path: "stories/" + info.ID + "/script.xml", Order: 0}},
		Timelines: []TimelineEntry{{ID: tl.ID, Name: "T", Path: tl.ID + "/index.tlml.html", Order: 0, StoryID: info.ID, StoryRevision: 3}},
	}
	cases := []struct {
		name string
		edit func(*Manifest)
	}{
		{"story path outside stories", func(m *Manifest) { m.Stories[0].Path = info.ID + "/script.xml" }},
		{"story path wrong dir", func(m *Manifest) { m.Stories[0].Path = "stories/other/script.xml" }},
		{"story id collides timeline", func(m *Manifest) { m.Stories[0].ID = tl.ID; m.Stories[0].Path = "stories/" + tl.ID + "/script.xml" }},
		{"timeline unknown story", func(m *Manifest) { m.Timelines[0].StoryID = "s-missing" }},
		{"storyRevision without source", func(m *Manifest) { m.Timelines[0].StoryID = "" }},
	}
	for _, tc := range cases {
		m := base
		m.Stories = append([]StoryEntry(nil), base.Stories...)
		m.Timelines = append([]TimelineEntry(nil), base.Timelines...)
		tc.edit(&m)
		writeManifest(m)
		if _, err := Load(p.Root); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: err = %v, want ErrInvalid", tc.name, err)
		}
	}
}
