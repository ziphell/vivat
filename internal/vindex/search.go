package vindex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/vector"
)

// SearchOptions controls one semantic search.
type SearchOptions struct {
	Limit   int
	Kinds   []string
	Timeout time.Duration
	// MinScore drops hits scored below this similarity (0..1; 0 = keep all).
	MinScore float32
	// Hybrid also runs the library's keyword search and fuses it with the
	// vector hits: keyword-matching vector hits get a small boost, and
	// keyword-only matches are appended as Keyword hits (AssetID + Asset set).
	// Only applies to text queries (Search), not image queries.
	Hybrid bool
}

// Hit is one semantic search result, enriched with the backing asset record
// when the record points at a still-existing asset.
type Hit struct {
	Rank    int           `json:"rank"`
	Score   float32       `json:"score"`
	Kind    string        `json:"kind"`
	Engine  string        `json:"engine,omitempty"` // asr | ocr for transcript records
	ID      string        `json:"id"`
	AssetID string        `json:"assetId,omitempty"`
	Parent  string        `json:"parent,omitempty"`
	JobID   string        `json:"jobId,omitempty"`
	AtSec   float64       `json:"atSec,omitempty"`
	Text    string        `json:"text,omitempty"`
	Keyword bool          `json:"keyword,omitempty"` // matched by keyword search (hybrid mode)
	Asset   *assets.Asset `json:"asset,omitempty"`
}

// Info describes the asset index on disk (for status output). Pending and
// Orphaned compare the index with the current library: Pending records exist
// in the library but are not indexed yet; Orphaned records are indexed but no
// longer correspond to a library item.
type Info struct {
	Exists    bool           `json:"exists"`
	Path      string         `json:"path"`
	Model     string         `json:"model,omitempty"`
	Dim       int            `json:"dim,omitempty"`
	Records   int            `json:"records"`
	Kinds     map[string]int `json:"kinds,omitempty"`
	Pending   int            `json:"pending"`
	Orphaned  int            `json:"orphaned"`
	UpdatedAt time.Time      `json:"updatedAt,omitempty"`
}

// Inspect reports the asset index state without loading vectors into memory.
func Inspect(home string) (Info, error) {
	path := IndexPath(home)
	out := Info{Path: path}
	items, collectErr := Collect(home)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			if collectErr == nil {
				out.Pending = len(items)
			}
			return out, nil
		}
		return out, err
	}
	ix, err := loadIndexCached(path)
	if err != nil {
		return out, err
	}
	out.Exists = true
	out.Model = ix.Header.Model
	out.Dim = ix.Header.Dim
	out.Records = len(ix.Records)
	out.UpdatedAt = ix.Header.UpdatedAt
	out.Kinds = map[string]int{}
	indexed := ix.IndexByID()
	for _, r := range ix.Records {
		out.Kinds[r.Kind]++
	}
	if collectErr == nil {
		desired := make(map[string]bool, len(items))
		for _, it := range items {
			desired[it.id] = true
			if _, ok := indexed[it.id]; !ok {
				out.Pending++
			}
		}
		for _, r := range ix.Records {
			// Video frame records (`frame:<videoId>:<ms>`, assetId == parent ==
			// the video asset) come from opt-in `embed index --videos` sampling
			// and are not part of Collect; saved-frame asset records are.
			if r.Kind == KindFrame && strings.HasPrefix(r.ID, "frame:") && r.Parent != "" && r.AssetID == r.Parent {
				continue
			}
			if !desired[r.ID] {
				out.Orphaned++
			}
		}
	}
	return out, nil
}

// PruneAsset removes every index record pointing at or derived from assetID
// (record.AssetID == assetID or record.Parent == assetID) and saves the index.
// It is a no-op when the index does not exist or has no matching records; it
// returns the number of records removed.
func PruneAsset(home, assetID string) (int, error) {
	assetID = strings.TrimSpace(assetID)
	if assetID == "" {
		return 0, nil
	}
	path := IndexPath(home)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	lock, lerr := acquireIndexLockShort(home)
	if lerr != nil {
		return 0, lerr
	}
	defer releaseIndexLock(lock)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	ix, err := vector.Load(path, embed.DefaultModel, 256)
	if err != nil {
		return 0, err
	}
	kept := ix.Records[:0]
	removed := 0
	for _, r := range ix.Records {
		if r.AssetID == assetID || r.Parent == assetID {
			removed++
			continue
		}
		kept = append(kept, r)
	}
	if removed == 0 {
		return 0, nil
	}
	ix.Records = kept
	if err := ix.Save(path); err != nil {
		return 0, err
	}
	return removed, nil
}

// Search embeds query with the same model/dimension as the index and returns
// the top hits by cosine similarity.
func Search(ctx context.Context, home string, embedFn EmbedFunc, query string, opts SearchOptions) ([]Hit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, errors.New("search query is required")
	}
	return searchJob(ctx, home, embedFn, embed.Job{Texts: []string{embed.QueryText(q)}}, q, opts)
}

// ErrBadReference marks an invalid or missing image reference passed to
// SearchByImage (rejected before any embedding call).
var ErrBadReference = errors.New("invalid media reference")

// SearchByImage embeds an image reference (asset:<id> or local path) with the
// same model/dimension as the index and returns the nearest records — the
// image-to-image / image-to-asset counterpart of Search.
func SearchByImage(ctx context.Context, home string, embedFn EmbedFunc, imageRef string, opts SearchOptions) ([]Hit, error) {
	imageRef = strings.TrimSpace(imageRef)
	if imageRef == "" {
		return nil, fmt.Errorf("%w: image reference is required", ErrBadReference)
	}
	path := ""
	assetID := ""
	if strings.HasPrefix(imageRef, "asset:") {
		assetID = strings.TrimPrefix(imageRef, "asset:")
	} else if strings.HasPrefix(imageRef, "asset_") && !strings.ContainsAny(imageRef, `/\`) {
		if _, serr := os.Stat(imageRef); serr != nil {
			assetID = imageRef
		}
	}
	if assetID != "" {
		store := assets.NewStore(home)
		if _, gerr := store.Get(assetID); gerr != nil {
			return nil, fmt.Errorf("%w: asset %q not found", ErrBadReference, assetID)
		}
		blob, berr := store.BlobPath(assetID)
		if berr != nil {
			return nil, fmt.Errorf("%w: %v", ErrBadReference, berr)
		}
		if abs, aerr := filepath.Abs(blob); aerr == nil {
			blob = abs
		}
		path = blob
	} else {
		local, err := mediaref.Resolve(imageRef)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrBadReference, err)
		}
		path = local.Path
	}
	return searchJob(ctx, home, embedFn, embed.Job{Images: []string{path}}, "", opts)
}

func searchJob(ctx context.Context, home string, embedFn EmbedFunc, job embed.Job, rawQuery string, opts SearchOptions) ([]Hit, error) {
	path := IndexPath(home)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, errors.New("asset index is empty — run `vivat embed index` first")
		}
		return nil, err
	}
	ix, err := loadIndexCached(path)
	if err != nil {
		return nil, err
	}
	if len(ix.Records) == 0 {
		return nil, errors.New("asset index is empty — run `vivat embed index` first")
	}
	if ix.Header.Model != embed.DefaultModel {
		return nil, fmt.Errorf("asset index was built with model %q (current: %q) — run `vivat embed index --force` to rebuild", ix.Header.Model, embed.DefaultModel)
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}
	kinds := map[string]bool{}
	for _, k := range opts.Kinds {
		k = strings.ToLower(strings.TrimSpace(k))
		if k != "" && k != "all" {
			kinds[k] = true
		}
	}
	res, err := embedFn(ctx, job, embed.Options{Dim: ix.Header.Dim, Timeout: opts.Timeout})
	if err != nil {
		return nil, err
	}
	if res == nil || len(res.Vectors) != 1 || len(res.Vectors[0]) != ix.Header.Dim {
		return nil, fmt.Errorf("embedding the query returned an unexpected vector shape")
	}
	store := assets.NewStore(home)
	// Fetch extra candidates so ghost-hit filtering, min_score and hybrid
	// fusion still leave up to `limit` results when possible.
	fetch := limit * 3
	if fetch < limit+8 {
		fetch = limit + 8
	}
	if fetch > 300 {
		fetch = 300
	}
	raw := ix.Search(res.Vectors[0], fetch, kinds)
	hybrid := opts.Hybrid && strings.TrimSpace(rawQuery) != ""
	var kwRank map[string]int
	var kwAssets []assets.Asset
	// Hybrid keyword matching also scans timed-text/record snippets (ASR
	// transcripts, OCR cues, text chunks), not only asset metadata.
	var kwRecordRank map[string]int
	var kwRecords []vector.Record
	if hybrid {
		if kres, kerr := store.Search(assets.ListOptions{Query: rawQuery, Limit: 100}); kerr == nil {
			kwRank = make(map[string]int, len(kres.Assets))
			kwAssets = kres.Assets
			for i, a := range kres.Assets {
				kwRank[a.ID] = i
			}
		}
		terms := strings.Fields(strings.ToLower(rawQuery))
		if len(terms) > 0 {
			kwRecordRank = make(map[string]int, 32)
			for _, r := range ix.Records {
				if strings.TrimSpace(r.Text) == "" {
					continue
				}
				hay := strings.ToLower(r.Text)
				ok := true
				for _, term := range terms {
					if !strings.Contains(hay, term) {
						ok = false
						break
					}
				}
				if !ok {
					continue
				}
				kwRecordRank[r.ID] = len(kwRecords)
				kwRecords = append(kwRecords, r)
				if len(kwRecords) >= 100 {
					break
				}
			}
		}
	}
	out := make([]Hit, 0, len(raw))
	for _, h := range raw {
		hit := Hit{Score: h.Score, Kind: h.Kind, Engine: h.Engine, ID: h.ID, AssetID: h.AssetID, Parent: h.Parent, JobID: h.JobID, AtSec: h.AtSec, Text: h.Text}
		if hit.Kind == KindTranscript && hit.Engine == "" {
			hit.Engine = "asr" // older index records predate the engine field
		}
		if h.AssetID != "" {
			a, aerr := store.Get(h.AssetID)
			if aerr != nil {
				// The backing asset is gone (deleted outside the library or before
				// PruneAsset ran): never return a ghost hit.
				continue
			}
			aa := a
			hit.Asset = &aa
		}
		if hybrid && (kwRank != nil || kwRecordRank != nil) {
			matched := false
			if kwRank != nil && hit.AssetID != "" {
				_, matched = kwRank[hit.AssetID]
			}
			if !matched && kwRank != nil && hit.Parent != "" {
				_, matched = kwRank[hit.Parent]
			}
			if !matched && kwRecordRank != nil {
				_, matched = kwRecordRank[hit.ID]
			}
			if matched {
				boosted := hit.Score + 0.15
				if boosted > 1 {
					boosted = 1
				}
				hit.Score = boosted
				hit.Keyword = true
			}
		}
		if opts.MinScore > 0 && hit.Score < opts.MinScore {
			continue
		}
		out = append(out, hit)
	}
	if hybrid && (kwRank != nil || len(kwRecords) > 0) {
		seen := make(map[string]bool, len(out))
		seenAssets := make(map[string]bool, len(out))
		for _, h := range out {
			seen[h.ID] = true
			if h.AssetID != "" {
				seenAssets[h.AssetID] = true
			}
		}
		// Keyword hits from transcript/OCR/text record snippets (timed hits keep
		// their asset, atSec and engine so they can be opened at the right moment).
		for rank, r := range kwRecords {
			if seen[r.ID] {
				continue
			}
			if len(kinds) > 0 && !kinds[r.Kind] {
				continue
			}
			hit := Hit{Kind: r.Kind, Engine: r.Engine, ID: r.ID, AssetID: r.AssetID, Parent: r.Parent, JobID: r.JobID, AtSec: r.AtSec, Text: r.Text, Keyword: true}
			if hit.Kind == KindTranscript && hit.Engine == "" {
				hit.Engine = "asr"
			}
			if hit.AssetID != "" {
				a, aerr := store.Get(hit.AssetID)
				if aerr != nil {
					continue
				}
				aa := a
				hit.Asset = &aa
			}
			score := float32(0.50 - 0.005*float64(rank))
			if score < 0.30 {
				score = 0.30
			}
			if opts.MinScore > 0 && score < opts.MinScore {
				continue
			}
			hit.Score = score
			seen[r.ID] = true
			if r.AssetID != "" {
				seenAssets[r.AssetID] = true
			}
			out = append(out, hit)
		}
		for rank, a := range kwAssets {
			if seenAssets[a.ID] {
				continue
			}
			kind := "text"
			switch a.MediaType {
			case "image":
				kind = KindImage
			case "video":
				kind = "video"
			case "audio":
				kind = "audio"
			}
			if len(kinds) > 0 && !kinds[kind] {
				continue
			}
			score := float32(0.55 - 0.01*float64(rank))
			if score < 0.25 {
				score = 0.25
			}
			if opts.MinScore > 0 && score < opts.MinScore {
				continue
			}
			aa := a
			out = append(out, Hit{Score: score, Kind: kind, ID: "keyword:" + a.ID, AssetID: a.ID, Keyword: true, Asset: &aa})
			seenAssets[a.ID] = true
		}
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].Score != out[j].Score {
				return out[i].Score > out[j].Score
			}
			return out[i].ID < out[j].ID
		})
	}
	if len(out) > limit {
		out = out[:limit]
	}
	for i := range out {
		out[i].Rank = i + 1
	}
	return out, nil
}
