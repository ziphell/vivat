package project

import (
	"errors"
	"strings"
	"testing"
)

func TestResolveTimelineSpec(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	p, err := CreateNamed("预告", CreateOptions{Width: 1080, Height: 1920, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	defaultID := p.DefaultTimelineID()
	ep, err := CreateTimeline(p.Root, "第 2 集", CreateOptions{Width: 1080, Height: 1920, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	if p, err = Load(p.Root); err != nil {
		t.Fatal(err)
	}
	defaultRef, err := p.Timeline(defaultID)
	if err != nil {
		t.Fatal(err)
	}
	epRef, err := p.Timeline(ep.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		spec string
		want string
	}{
		{"预告", defaultRef.SourcePath},
		{"预告/" + ep.ID, epRef.SourcePath},
		{"预告:第 2 集", epRef.SourcePath},
		{"第 2 集", epRef.SourcePath},
		{defaultID, defaultRef.SourcePath},
		{InitialTimelineName, defaultRef.SourcePath},
	} {
		got, rerr := ResolveTimelineSpec(tc.spec)
		if rerr != nil || got.SourcePath() != tc.want {
			t.Fatalf("ResolveTimelineSpec(%q) = %v, %v (want %s)", tc.spec, got, rerr, tc.want)
		}
	}
	got, err := ResolveTimelineTarget("第 2 集", "预告")
	if err != nil || got.Qualified() != "预告/"+ep.ID {
		t.Fatalf("ResolveTimelineTarget by title = %v, %v", got, err)
	}

	// Reordering changes which timeline is the default; ids stay stable.
	if _, err := MoveTimeline(p.Root, "第 2 集", 0); err != nil {
		t.Fatal(err)
	}
	got, err = ResolveTimelineSpec("预告")
	if err != nil || got.Ref.Entry.ID != ep.ID {
		t.Fatalf("default after reorder = %v, %v", got, err)
	}
	got, err = ResolveTimelineSpec(defaultID)
	if err != nil || got.Ref.Entry.ID != defaultID {
		t.Fatalf("moved initial timeline by id = %v, %v", got, err)
	}

	// Duplicate titles are allowed; the bare title becomes ambiguous across projects.
	p2, err := CreateNamed("另一部", CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ep2, err := CreateTimeline(p2.Root, "第 2 集", CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveTimelineSpec("第 2 集"); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "预告/"+ep.ID) || !strings.Contains(err.Error(), "另一部/"+ep2.ID) {
		t.Fatalf("ambiguous title err = %v", err)
	}
	if _, err := ResolveTimelineSpec(InitialTimelineName); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), InitialTimelineName) {
		t.Fatalf("ambiguous initial title err = %v", err)
	}
	// A project name still means that project's first (default) timeline.
	got, err = ResolveTimelineSpec("另一部")
	if err != nil || got.Ref.Entry.ID != p2.DefaultTimelineID() {
		t.Fatalf("project default = %v, %v", got, err)
	}
	got, err = ResolveTimelineTarget("第 2 集", "另一部")
	if err != nil || got.Project.Manifest.Name != "另一部" || got.Ref.Entry.ID != ep2.ID {
		t.Fatalf("explicit target = %v, %v", got, err)
	}
	if _, err := ResolveTimelineSpec("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing err = %v", err)
	}
	if _, err := ResolveTimelineSpec("missing/ep02"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing project err = %v", err)
	}
}
