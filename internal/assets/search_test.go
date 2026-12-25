package assets

import (
	"testing"
)

func seedSearchAssets(t *testing.T) (*Store, map[string]Asset) {
	t.Helper()
	store := NewStore(t.TempDir())
	out := map[string]Asset{}
	put := func(key, mime, name string, src Source) {
		t.Helper()
		a, err := store.PutBytes([]byte("payload-"+key), mime, Source{
			Kind: src.Kind, Name: name, Provider: src.Provider, Protocol: src.Protocol, Model: src.Model, JobID: src.JobID,
		})
		if err != nil {
			t.Fatal(err)
		}
		out[key] = a
	}
	put("cat", "image/jpeg", "cat.png", Source{Kind: "upload"})
	put("dog", "image/jpeg", "dog.png", Source{Kind: "upload"})
	put("notes", "text/plain", "notes.txt", Source{Kind: "generate", Provider: "td-img", Model: "seedream-5.0-flash", JobID: "job_abc"})
	put("clip", "video/mp4", "clip.mp4", Source{Kind: "render", Name: "clip.mp4"})
	return store, out
}

func TestSearchKeywordCategoryPaging(t *testing.T) {
	store, ids := seedSearchAssets(t)

	// Unfiltered: all 4, categories by media type.
	res, err := store.Search(ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 4 || len(res.Assets) != 4 || res.HasMore {
		t.Fatalf("unfiltered: total=%d len=%d hasMore=%v", res.Total, len(res.Assets), res.HasMore)
	}
	if res.Categories["image"] != 2 || res.Categories["text"] != 1 || res.Categories["video"] != 1 {
		t.Fatalf("categories = %v", res.Categories)
	}

	// Keyword: name (case-insensitive).
	res, _ = store.Search(ListOptions{Query: "DOG"})
	if res.Total != 1 || res.Assets[0].ID != ids["dog"].ID {
		t.Fatalf("query DOG: total=%d assets=%+v", res.Total, res.Assets)
	}
	// Keyword: model / jobId / provider fields.
	for _, q := range []string{"seedream", "job_abc", "td-img"} {
		if r, _ := store.Search(ListOptions{Query: q}); r.Total != 1 || r.Assets[0].ID != ids["notes"].ID {
			t.Fatalf("query %q: total=%d assets=%v", q, r.Total, r.Assets)
		}
	}
	// Multi-term AND: "upload dog" -> dog only; "upload cat" -> cat only.
	if r, _ := store.Search(ListOptions{Query: "upload dog"}); r.Total != 1 || r.Assets[0].ID != ids["dog"].ID {
		t.Fatalf("query 'upload dog': total=%d", r.Total)
	}
	if r, _ := store.Search(ListOptions{Query: "upload seedream"}); r.Total != 0 || len(r.Assets) != 0 {
		t.Fatalf("query 'upload seedream' should be empty, got %d", r.Total)
	}

	// Category filter; categories facet still reflects Query+Kind (not the type filter).
	res, _ = store.Search(ListOptions{MediaType: "image"})
	if res.Total != 2 || res.MediaType != "image" {
		t.Fatalf("type=image: total=%d", res.Total)
	}
	if res.Categories["text"] != 1 || res.Categories["image"] != 2 {
		t.Fatalf("categories under type filter = %v", res.Categories)
	}
	if r, _ := store.Search(ListOptions{MediaType: "all"}); r.Total != 4 || r.MediaType != "" {
		t.Fatalf("type=all: total=%d mediaType=%q", r.Total, r.MediaType)
	}
	// Category + query.
	if r, _ := store.Search(ListOptions{Query: "upload", MediaType: "image"}); r.Total != 2 {
		t.Fatalf("upload+image: total=%d", r.Total)
	}
	if r, _ := store.Search(ListOptions{Query: "seedream", MediaType: "image"}); r.Total != 0 {
		t.Fatalf("seedream+image should be empty, got %d", r.Total)
	}

	// Source kind filter.
	res, _ = store.Search(ListOptions{Kind: "generate"})
	if res.Total != 1 || res.Assets[0].ID != ids["notes"].ID {
		t.Fatalf("kind=generate: total=%d", res.Total)
	}
	if r, _ := store.Search(ListOptions{Kind: "render"}); r.Total != 1 || r.Assets[0].ID != ids["clip"].ID {
		t.Fatalf("kind=render: total=%d", r.Total)
	}

	// Paging.
	p1, _ := store.Search(ListOptions{Limit: 2, Offset: 0})
	if p1.Total != 4 || len(p1.Assets) != 2 || !p1.HasMore {
		t.Fatalf("page1: total=%d len=%d hasMore=%v", p1.Total, len(p1.Assets), p1.HasMore)
	}
	p2, _ := store.Search(ListOptions{Limit: 2, Offset: 2})
	if p2.Total != 4 || len(p2.Assets) != 2 || p2.HasMore {
		t.Fatalf("page2: total=%d len=%d hasMore=%v", p2.Total, len(p2.Assets), p2.HasMore)
	}
	seen := map[string]bool{}
	for _, a := range append(p1.Assets, p2.Assets...) {
		if seen[a.ID] {
			t.Fatalf("duplicate asset %s across pages", a.ID)
		}
		seen[a.ID] = true
	}
	if len(seen) != 4 {
		t.Fatalf("pages covered %d assets, want 4", len(seen))
	}
	// Limit larger than total: one page, no more.
	if r, _ := store.Search(ListOptions{Limit: 10}); len(r.Assets) != 4 || r.HasMore {
		t.Fatalf("limit=10: len=%d hasMore=%v", len(r.Assets), r.HasMore)
	}
	// Offset past end: empty page, total preserved.
	if r, _ := store.Search(ListOptions{Limit: 2, Offset: 99}); len(r.Assets) != 0 || r.Total != 4 || r.Assets == nil {
		t.Fatalf("offset past end: len=%d total=%d assetsNil=%v", len(r.Assets), r.Total, r.Assets == nil)
	}
	// Negative offset clamps to 0.
	if r, _ := store.Search(ListOptions{Offset: -5, Limit: 2}); r.Offset != 0 || len(r.Assets) != 2 {
		t.Fatalf("negative offset: offset=%d len=%d", r.Offset, len(r.Assets))
	}
}

func TestValidMediaType(t *testing.T) {
	for _, ok := range []string{"", "image", "video", "audio", "text", "other"} {
		if !ValidMediaType(ok) {
			t.Fatalf("ValidMediaType(%q) = false", ok)
		}
	}
	if ValidMediaType("gif") {
		t.Fatal("ValidMediaType(gif) must be false")
	}
}

func TestSearchMatchesSourcePrompt(t *testing.T) {
	store := NewStore(t.TempDir())
	a, err := store.PutBytes([]byte("poster-img"), "image/png", Source{
		Kind: "generate", Model: "seedream", JobID: "job_1",
		Prompt: "一只赛博朋克风格的机械猫在霓虹雨夜街头，电影感光影",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.PutBytes([]byte("other-img"), "image/png", Source{Kind: "upload", Name: "cat.png"}); err != nil {
		t.Fatal(err)
	}
	// Keyword found only in the prompt (Chinese, case-insensitive for Latin).
	for _, q := range []string{"赛博朋克", "机械猫", "霓虹雨夜", "SEEDREAM", "seedream 机械猫"} {
		res, err := store.Search(ListOptions{Query: q})
		if err != nil {
			t.Fatal(err)
		}
		if res.Total != 1 || res.Assets[0].ID != a.ID {
			t.Fatalf("query %q: total=%d assets=%v", q, res.Total, res.Assets)
		}
	}
	// A prompt term combined with a non-matching term stays empty.
	if res, _ := store.Search(ListOptions{Query: "赛博朋克 cat.png"}); res.Total != 0 {
		t.Fatalf("query should not match: %+v", res.Assets)
	}
}
