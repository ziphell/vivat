package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func TestProjectMediaImportListReplaceRemove(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "proj-media")
	p, err := Init(root, "媒体项目", CreateOptions{Width: 640, Height: 360, FPS: 24})
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	srcDir := t.TempDir()
	fileA := filepath.Join(srcDir, "a.txt")
	if err := os.WriteFile(fileA, []byte("media-a-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileB := filepath.Join(srcDir, "b.txt")
	if err := os.WriteFile(fileB, []byte("media-b-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Network URLs are refused; the local file is imported into project scope
	// without entering the library index.
	if _, err := p.ImportMediaPath("https://example.test/a.png", ""); err == nil || !strings.Contains(err.Error(), "network URL") {
		t.Fatalf("import URL err = %v", err)
	}
	assetA, err := p.ImportMediaPath(fileA, "")
	if err != nil {
		t.Fatalf("import A: %v", err)
	}
	if assetA.Kind != assets.KindProject || len(assetA.ProjectIDs) != 1 || assetA.ProjectIDs[0] != p.ID() {
		t.Fatalf("asset A = %+v", assetA)
	}
	// The source file is left untouched (bytes were streamed into the blob store).
	if _, serr := os.Stat(fileA); serr != nil {
		t.Fatalf("source file should remain: %v", serr)
	}
	store := assets.NewStore(config.Home())
	list, _ := store.List()
	if len(list) != 0 {
		t.Fatalf("project media should not appear in the library list: %+v", list)
	}
	media, err := p.ListMedia()
	if err != nil || len(media) != 1 || media[0].ID != assetA.ID {
		t.Fatalf("ListMedia = %+v, %v", media, err)
	}

	// Clip references the project media via asset:<id>; ResolveSrc maps it to
	// the blob path (asset handles are shared across scopes).
	ref, _, err := timeline.ResolveSource(filepath.Join(root, p.Manifest.Timelines[0].Path))
	if err != nil {
		t.Fatalf("resolve timeline: %v", err)
	}
	raw, _ := os.ReadFile(ref)
	doc, _, perr := timeline.ParseTLML(string(raw))
	if perr != nil {
		t.Fatalf("parse: %v", perr)
	}
	next, _, aerr := timeline.Apply(doc, []timeline.Op{{"op": "add_clip", "src": "asset:" + assetA.ID, "for": 1}})
	if aerr != nil {
		t.Fatalf("add_clip asset ref: %v", aerr)
	}
	next = timeline.QuantizeDocument(next)
	if err := os.WriteFile(ref, []byte(timeline.PrintTLML(next)), 0o644); err != nil {
		t.Fatal(err)
	}
	if blob := timeline.ResolveSrc(filepath.Dir(ref), "asset:"+assetA.ID); blob == "" {
		t.Fatalf("ResolveSrc asset: returned empty path")
	}
	if fp, ferr := store.BlobPath(assetA.ID); ferr != nil {
		t.Fatalf("BlobPath: %v", ferr)
	} else if _, serr := os.Stat(fp); serr != nil {
		t.Fatalf("blob missing: %v", serr)
	}

	// Replace media across the project: new asset id, all referencing clips follow.
	assetB, err := p.ImportMediaPath(fileB, "")
	if err != nil {
		t.Fatalf("import B: %v", err)
	}
	res, err := p.ReplaceMedia("asset:"+assetA.ID, "asset:"+assetB.ID)
	if err != nil {
		t.Fatalf("replace: %v", err)
	}
	if res.Replaced != 1 || len(res.Timelines) != 1 {
		t.Fatalf("replace result = %+v", res)
	}
	raw, _ = os.ReadFile(ref)
	if !strings.Contains(string(raw), "asset:"+assetB.ID) || strings.Contains(string(raw), "asset:"+assetA.ID) {
		t.Fatalf("timeline not rewritten:\n%s", string(raw))
	}

	// Removing project media: project-only records are deleted with their blob.
	deleted, err := p.RemoveMedia(assetA.ID)
	if err != nil || !deleted {
		t.Fatalf("RemoveMedia = deleted %v, %v", deleted, err)
	}
	if _, gerr := store.Get(assetA.ID); gerr == nil {
		t.Fatalf("removed project media should be gone")
	}
}
