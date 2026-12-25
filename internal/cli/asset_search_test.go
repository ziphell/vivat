package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func TestAssetListSearchFilterPagingCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := assets.NewStore(config.Home())
	cat, err := store.PutBytes([]byte("img-cat"), "image/png", assets.Source{Kind: "upload", Name: "cat.png"})
	if err != nil {
		t.Fatal(err)
	}
	dog, err := store.PutBytes([]byte("img-dog"), "image/png", assets.Source{Kind: "upload", Name: "dog.png"})
	if err != nil {
		t.Fatal(err)
	}
	notes, err := store.PutBytes([]byte("notes"), "text/plain", assets.Source{Kind: "generate", Name: "notes.txt", Provider: "td", Model: "seedream", JobID: "job_1"})
	if err != nil {
		t.Fatal(err)
	}
	clip, err := store.PutBytes([]byte("clip"), "video/mp4", assets.Source{Kind: "render", Name: "clip.mp4"})
	if err != nil {
		t.Fatal(err)
	}

	runCLI := func(args ...string) (int, string, string) {
		t.Helper()
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}
	type listJSON struct {
		Count      int            `json:"count"`
		Total      int            `json:"total"`
		Offset     int            `json:"offset"`
		Limit      int            `json:"limit"`
		HasMore    bool           `json:"hasMore"`
		Query      string         `json:"query"`
		Type       string         `json:"type"`
		Kind       string         `json:"kind"`
		Categories map[string]int `json:"categories"`
		Assets     []assets.Asset `json:"assets"`
	}
	decode := func(out string) listJSON {
		t.Helper()
		var p listJSON
		if err := json.Unmarshal([]byte(out), &p); err != nil {
			t.Fatalf("invalid JSON: %v (%s)", err, out)
		}
		return p
	}

	// Keyword search (--query) with JSON.
	code, out, errs := runCLI("asset", "ls", "--query", "dog", "--json")
	if code != ExitOK {
		t.Fatalf("asset ls --query dog: code=%d err=%s", code, errs)
	}
	p := decode(out)
	if p.Count != 1 || p.Total != 1 || len(p.Assets) != 1 || p.Assets[0].ID != dog.ID || p.Query != "dog" {
		t.Fatalf("query dog result: %+v", p)
	}
	// --q alias and model match.
	if code, out, _ := runCLI("asset", "ls", "--q", "seedream", "--json"); code != ExitOK {
		t.Fatalf("--q alias code=%d", code)
	} else if p := decode(out); p.Total != 1 || p.Assets[0].ID != notes.ID {
		t.Fatalf("--q seedream: %+v", p)
	}
	// Extension keyword derived from MIME: "png" matches the two images.
	if p := decode(func() string { _, o, _ := runCLI("asset", "ls", "--query", "png", "--json"); return o }()); p.Total != 2 {
		t.Fatalf("query png: total=%d", p.Total)
	}

	// Category filter via --type / --category alias.
	if p := decode(func() string { _, o, _ := runCLI("asset", "ls", "--type", "image", "--json"); return o }()); p.Total != 2 || p.Type != "image" {
		t.Fatalf("--type image: %+v", p)
	}
	if p := decode(func() string { _, o, _ := runCLI("asset", "ls", "--category", "video", "--json"); return o }()); p.Total != 1 || p.Assets[0].ID != clip.ID {
		t.Fatalf("--category video: %+v", p)
	}
	// Source kind filter.
	if p := decode(func() string { _, o, _ := runCLI("asset", "ls", "--kind", "generate", "--json"); return o }()); p.Total != 1 || p.Assets[0].ID != notes.ID {
		t.Fatalf("--kind generate: %+v", p)
	}

	// Paging: limit 1 offset 1 of 2 images.
	p = decode(func() string {
		_, o, _ := runCLI("asset", "ls", "--type", "image", "--limit", "1", "--offset", "1", "--json")
		return o
	}())
	if p.Count != 1 || p.Total != 2 || p.Offset != 1 || p.Limit != 1 || p.HasMore {
		t.Fatalf("paged result: %+v", p)
	}
	// Still one of the two images.
	if p.Assets[0].ID != cat.ID && p.Assets[0].ID != dog.ID {
		t.Fatalf("paged asset = %s", p.Assets[0].ID)
	}

	// Text output: asset lines + summary footer when filtered/paged.
	code, out, _ = runCLI("asset", "ls", "--query", "notes")
	if code != ExitOK || !strings.Contains(out, notes.ID) || !strings.Contains(out, "showing 1-1 of 1") || !strings.Contains(out, "categories: text=1") {
		t.Fatalf("text output: code=%d out=%q", code, out)
	}
	// Unfiltered text output stays exactly the plain asset lines (no footer).
	code, out, _ = runCLI("asset", "ls")
	if code != ExitOK || strings.Contains(out, "showing ") || strings.Count(out, "\n") != 4 {
		t.Fatalf("plain list output: code=%d out=%q", code, out)
	}

	// Invalid category -> usage error.
	if code, _, errs := runCLI("asset", "ls", "--type", "bogus"); code != ExitUsage || !strings.Contains(errs, "unknown category") {
		t.Fatalf("bogus type: code=%d err=%q", code, errs)
	}
}
