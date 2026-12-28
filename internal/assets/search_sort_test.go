package assets

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestSearchSortOrders(t *testing.T) {
	store, ids := seedSearchAssets(t)
	base := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	times := map[string]time.Time{
		"cat":   base.Add(1 * time.Hour),
		"dog":   base.Add(2 * time.Hour),
		"notes": base.Add(3 * time.Hour),
		"clip":  base.Add(4 * time.Hour),
	}
	for key, ts := range times {
		path := store.metaPath(ids[key].ID)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var a Asset
		if err := json.Unmarshal(data, &a); err != nil {
			t.Fatal(err)
		}
		a.CreatedAt = ts
		encoded, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, encoded, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	newest, err := store.Search(ListOptions{Sort: "newest"})
	if err != nil || newest.Total != 4 || newest.Sort != "newest" {
		t.Fatalf("newest = %+v err=%v", newest, err)
	}
	wantNewest := []string{ids["clip"].ID, ids["notes"].ID, ids["dog"].ID, ids["cat"].ID}
	for i, id := range wantNewest {
		if newest.Assets[i].ID != id {
			t.Fatalf("newest[%d] = %s, want %s", i, newest.Assets[i].ID, id)
		}
	}
	oldest, err := store.Search(ListOptions{Sort: "oldest", Limit: 2})
	if err != nil || len(oldest.Assets) != 2 || !oldest.HasMore {
		t.Fatalf("oldest = %+v err=%v", oldest, err)
	}
	if oldest.Assets[0].ID != ids["cat"].ID || oldest.Assets[1].ID != ids["dog"].ID {
		t.Fatalf("oldest order = %v", []string{oldest.Assets[0].ID, oldest.Assets[1].ID})
	}
	byID, err := store.Search(ListOptions{Sort: "id"})
	if err != nil || len(byID.Assets) != 4 {
		t.Fatalf("id = %+v err=%v", byID, err)
	}
	for i := 1; i < len(byID.Assets); i++ {
		if byID.Assets[i-1].ID > byID.Assets[i].ID {
			t.Fatalf("id sort not ascending: %s > %s", byID.Assets[i-1].ID, byID.Assets[i].ID)
		}
	}
	if _, err := store.Search(ListOptions{Sort: "bogus"}); err == nil {
		t.Fatal("unknown sort accepted")
	}
}
