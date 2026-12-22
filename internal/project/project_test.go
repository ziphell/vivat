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

func TestInitLoadAndTimelineLifecycle(t *testing.T) {
	root := filepath.Join(t.TempDir(), "my-series")
	p, err := Init(root, "我的短剧", CreateOptions{Width: 1280, Height: 720, FPS: 25})
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if p.Manifest.Kind != ManifestKind || p.Manifest.Name != "我的短剧" || p.Manifest.DefaultTimeline != "main" {
		t.Fatalf("manifest = %+v", p.Manifest)
	}
	for _, sub := range []string{"main/" + timeline.DefaultSourceFile, "media", "fonts", "templates", "notes"} {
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
	ref, err := load.Timeline("main")
	if err != nil || ref.Entry.ID != "main" || !strings.HasSuffix(ref.SourcePath, filepath.Join("main", "index.tlml.html")) {
		t.Fatalf("timeline ref = %+v, %v", ref, err)
	}
	doc, _, err := timeline.Load(ref.SourcePath)
	if err != nil || doc.Width != 1280 || doc.Height != 720 || doc.FPS != 25 {
		t.Fatalf("skeleton = %+v, %v", doc, err)
	}

	// create another timeline
	if _, err := CreateTimeline(root, "vertical", "竖版 9:16", CreateOptions{Width: 1080, Height: 1920, FPS: 30}); err != nil {
		t.Fatalf("create timeline: %v", err)
	}
	for _, bad := range []string{"media", "fonts", "Bad_ID", "main"} {
		if _, err := CreateTimeline(root, bad, "x", CreateOptions{}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("create %q err = %v, want ErrInvalid", bad, err)
		}
	}

	// put a file into the timeline folder, duplicate must copy it
	extra := filepath.Join(root, "vertical", "poster.png")
	if err := os.WriteFile(extra, []byte("poster-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := DuplicateTimeline(root, "vertical", "ep01", "第 1 集"); err != nil {
		t.Fatalf("duplicate: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "ep01", "poster.png")); err != nil || string(got) != "poster-bytes" {
		t.Fatalf("copied asset = %q, %v", got, err)
	}
	if _, err := DuplicateTimeline(root, "vertical", "ep01", "dup"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplicate existing id err = %v", err)
	}

	if _, err := RenameTimeline(root, "ep01", "第 1 集 · 初剪"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	info, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Timelines) != 3 {
		t.Fatalf("timelines = %+v", info.Timelines)
	}
	foundRenamed := false
	for _, tl := range info.Timelines {
		if tl.ID == "ep01" {
			foundRenamed = tl.Title == "第 1 集 · 初剪" && tl.Width == 1080 && tl.Height == 1920 && tl.Revision == 1
		}
	}
	if !foundRenamed {
		t.Fatalf("renamed timeline info = %+v", info.Timelines)
	}

	if _, err := SetDefault(root, "vertical"); err != nil {
		t.Fatalf("set default: %v", err)
	}
	// removing default moves default to first remaining timeline
	info, err = RemoveTimeline(root, "vertical")
	if err != nil {
		t.Fatalf("remove default: %v", err)
	}
	if info.DefaultTimeline == "vertical" || info.DefaultTimeline == "" {
		t.Fatalf("default after remove = %q", info.DefaultTimeline)
	}
	if _, err := os.Stat(filepath.Join(root, "vertical")); !os.IsNotExist(err) {
		t.Fatalf("removed timeline dir still exists: %v", err)
	}
	// removing down to one is allowed, the last is refused
	if _, err := RemoveTimeline(root, "ep01"); err != nil {
		t.Fatalf("remove ep01: %v", err)
	}
	if _, err := RemoveTimeline(root, info.DefaultTimeline); !errors.Is(err, ErrInvalid) {
		t.Fatalf("remove last err = %v", err)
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
	base := Manifest{Kind: ManifestKind, SchemaVersion: 1, Name: "P", DefaultTimeline: "main", Timelines: []TimelineEntry{
		{ID: "main", Title: "Main", Path: "main/index.tlml.html", Order: 0},
	}}

	cases := []struct {
		name string
		edit func(*Manifest)
	}{
		{"wrong kind", func(m *Manifest) { m.Kind = "other" }},
		{"wrong schema", func(m *Manifest) { m.SchemaVersion = 2 }},
		{"duplicate id", func(m *Manifest) { m.Timelines = append(m.Timelines, m.Timelines[0]) }},
		{"escape path", func(m *Manifest) { m.Timelines[0].Path = "../outside/index.tlml.html" }},
		{"absolute path", func(m *Manifest) { m.Timelines[0].Path = filepath.Join(root, "main", "index.tlml.html") }},
		{"reserved path", func(m *Manifest) { m.Timelines[0].Path = "media/index.tlml.html" }},
		{"missing default", func(m *Manifest) { m.DefaultTimeline = "nope" }},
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
	// valid manifest with default missing but omitted default gets filled from first
	m := base
	m.DefaultTimeline = ""
	writeManifest(m)
	info, err := Load(root)
	if err != nil || info.Manifest.DefaultTimeline != "main" {
		t.Fatalf("default fallback = %+v, %v", info, err)
	}
	// missing manifest
	if _, err := Load(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing project err = %v", err)
	}
}

func TestResolveRootAcceptsManifestPath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "p2")
	if _, err := Init(root, "P2", CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	ref, err := ResolveTimeline(filepath.Join(root, ManifestFileName), "main")
	if err != nil {
		t.Fatalf("resolve manifest path: %v", err)
	}
	if !strings.HasSuffix(ref.SourcePath, filepath.Join("p2", "main", "index.tlml.html")) {
		t.Fatalf("source = %s", ref.SourcePath)
	}
}

func TestResolveNamedTimelines(t *testing.T) {
	root := filepath.Join(t.TempDir(), "series")
	if _, err := Init(root, "Series", CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateTimeline(root, "vertical", "竖版 9:16", CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := DuplicateTimeline(root, "main", "ep01", "第 1 集"); err != nil {
		t.Fatal(err)
	}
	// by id, by title (case-insensitive), and both at once
	refs, warnings, err := ResolveNamedTimelines(root, []string{"main", "竖版 9:16", "EP01"}, false)
	if err != nil || len(warnings) != 0 || len(refs) != 3 {
		t.Fatalf("refs=%v warnings=%v err=%v", refs, warnings, err)
	}
	if refs[1].Entry.ID != "vertical" || filepath.Base(refs[1].Dir) != "vertical" {
		t.Fatalf("title lookup ref = %+v", refs[1])
	}
	// duplicates dedupe with warning
	refs, warnings, err = ResolveNamedTimelines(root, []string{"main", "Main", "MAIN"}, false)
	if err != nil || len(refs) != 1 || len(warnings) == 0 {
		t.Fatalf("dedupe refs=%v warnings=%v err=%v", refs, warnings, err)
	}
	// all follows order
	refs, _, err = ResolveNamedTimelines(root, nil, true)
	if err != nil || len(refs) != 3 || refs[0].Entry.ID != "main" || refs[2].Entry.ID != "ep01" {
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
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	p.Manifest.Timelines[0].Title = "Shared"
	p.Manifest.Timelines[1].Title = "Shared"
	if err := p.saveUnlocked(); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveNamedTimeline(root, "shared"); err == nil || !strings.Contains(err.Error(), "vertical") || !strings.Contains(err.Error(), "main") {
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
	if _, err := CreateTimeline("我的短剧", "vertical", "竖版", CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	ref, err := ResolveTimeline("我的短剧", "vertical")
	if err != nil || filepath.Base(ref.Dir) != "vertical" {
		t.Fatalf("ResolveTimeline by name = %+v, %v", ref, err)
	}
	refs, _, err := ResolveNamedTimelines("我的短剧", []string{"竖版"}, false)
	if err != nil || len(refs) != 1 || refs[0].Entry.ID != "vertical" {
		t.Fatalf("ResolveNamedTimelines by project name = %+v, %v", refs, err)
	}
	// bare unknown name is refused (not treated as a relative path)
	if _, err := Load("not-a-project"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown name err = %v", err)
	}
}
