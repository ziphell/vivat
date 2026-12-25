package vector

import (
	"os"
	"path/filepath"
	"testing"
)

func vec(seed float32) []float32 {
	v := make([]float32, 4)
	v[0] = seed
	v[1] = 1 - seed
	return v // not normalized on purpose (search uses dot products only)
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "idx", "assets.idx")
	ix := New("embeddinggemma-2-q4", 4)
	ix.Records = []Record{
		{ID: "a", Kind: "prompt", AssetID: "asset_1", JobID: "job_1", Text: "一只猫", Vector: vec(1)},
		{ID: "b", Kind: "image", AssetID: "asset_2", Text: "猫的图片", Vector: vec(0.2)},
	}
	if err := ix.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := os.Stat(path + ".part"); !os.IsNotExist(err) {
		t.Fatalf("part file left behind: %v", err)
	}
	got, err := Load(path, "embeddinggemma-2-q4", 4)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Header.Model != "embeddinggemma-2-q4" || got.Header.Dim != 4 || got.Header.Version != Version || got.Header.UpdatedAt.IsZero() {
		t.Fatalf("header = %+v", got.Header)
	}
	if len(got.Records) != 2 {
		t.Fatalf("records = %d, want 2", len(got.Records))
	}
	if got.Records[0].ID != "a" || got.Records[0].Kind != "prompt" || got.Records[0].AssetID != "asset_1" || got.Records[0].JobID != "job_1" || got.Records[0].Text != "一只猫" {
		t.Fatalf("record[0] = %+v", got.Records[0])
	}
	if len(got.Records[0].Vector) != 4 || got.Records[0].Vector[0] != 1 || got.Records[0].Vector[1] != 0 {
		t.Fatalf("record[0].Vector = %v", got.Records[0].Vector)
	}
	if got.Records[1].Vector[0] != 0.2 {
		t.Fatalf("record[1].Vector[0] = %v, want 0.2", got.Records[1].Vector[0])
	}
}

func TestLoadMissingIsEmpty(t *testing.T) {
	ix, err := Load(filepath.Join(t.TempDir(), "nope.idx"), "m", 8)
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if ix == nil || len(ix.Records) != 0 || ix.Header.Model != "m" || ix.Header.Dim != 8 {
		t.Fatalf("empty index = %+v", ix)
	}
}

func TestLoadRejectsBadFiles(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.idx")
	if err := os.WriteFile(bad, []byte("NOTVIVAT-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(bad, "m", 4); err == nil {
		t.Fatal("bad magic must error")
	}
	// Unsupported version: header JSON has version 99.
	p := filepath.Join(dir, "ver.idx")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(Magic)
	hdr := []byte(`{"version":99,"model":"m","dim":4}`)
	_ = writeU32(f, uint32(len(hdr)))
	_, _ = f.Write(hdr)
	_ = writeU32(f, 0)
	_ = f.Close()
	if _, err := Load(p, "m", 4); err == nil {
		t.Fatal("unsupported version must error")
	}
}

func TestUpsertPrune(t *testing.T) {
	ix := New("m", 4)
	added, updated := ix.Upsert([]Record{
		{ID: "a", Kind: "text", Vector: vec(1)},
		{ID: "b", Kind: "text", Vector: vec(0.5)},
		{ID: "c", Kind: "image", Vector: vec(0.1)},
	})
	if added != 3 || updated != 0 || len(ix.Records) != 3 {
		t.Fatalf("upsert new: added=%d updated=%d n=%d", added, updated, len(ix.Records))
	}
	added, updated = ix.Upsert([]Record{{ID: "b", Kind: "text", Text: "changed", Vector: vec(0.9)}})
	if added != 0 || updated != 1 {
		t.Fatalf("upsert existing: added=%d updated=%d", added, updated)
	}
	if ix.Records[1].ID != "b" || ix.Records[1].Text != "changed" || ix.Records[1].Vector[0] != 0.9 {
		t.Fatalf("upserted record = %+v", ix.Records[1])
	}
	removed := ix.Prune(map[string]bool{"b": true, "c": true})
	if removed != 1 || len(ix.Records) != 2 || ix.Records[0].ID != "b" {
		t.Fatalf("prune: removed=%d records=%+v", removed, ix.Records)
	}
}

func TestSearchOrderFilterLimit(t *testing.T) {
	ix := New("m", 4)
	ix.Upsert([]Record{
		{ID: "a", Kind: "image", Vector: []float32{1, 0, 0, 0}},
		{ID: "b", Kind: "prompt", Vector: []float32{0.8, 0.6, 0, 0}},
		{ID: "c", Kind: "image", Vector: []float32{0, 1, 0, 0}},
		{ID: "d", Kind: "transcript", Vector: []float32{0.6, 0.8, 0, 0}},
	})
	q := []float32{1, 0, 0, 0}
	hits := ix.Search(q, 10, nil)
	if len(hits) != 4 || hits[0].ID != "a" || hits[1].ID != "b" || hits[2].ID != "d" || hits[3].ID != "c" {
		t.Fatalf("search order = %+v", hits)
	}
	if hits[0].Score != 1 || hits[1].Score != 0.8 {
		t.Fatalf("scores = %v %v", hits[0].Score, hits[1].Score)
	}
	// Kind filter.
	imgs := ix.Search(q, 10, map[string]bool{"image": true})
	if len(imgs) != 2 || imgs[0].ID != "a" || imgs[1].ID != "c" {
		t.Fatalf("image hits = %+v", imgs)
	}
	// Limit.
	top2 := ix.Search(q, 2, nil)
	if len(top2) != 2 || top2[0].ID != "a" || top2[1].ID != "b" {
		t.Fatalf("limit 2 = %+v", top2)
	}
	// Dimension mismatch -> no hits.
	if got := ix.Search([]float32{1, 0}, 5, nil); len(got) != 0 {
		t.Fatalf("dim mismatch hits = %+v", got)
	}
}
