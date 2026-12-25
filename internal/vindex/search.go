package vindex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
}

// Hit is one semantic search result, enriched with the backing asset record
// when the record points at a still-existing asset.
type Hit struct {
	Rank    int           `json:"rank"`
	Score   float32       `json:"score"`
	Kind    string        `json:"kind"`
	ID      string        `json:"id"`
	AssetID string        `json:"assetId,omitempty"`
	Parent  string        `json:"parent,omitempty"`
	JobID   string        `json:"jobId,omitempty"`
	AtSec   float64       `json:"atSec,omitempty"`
	Text    string        `json:"text,omitempty"`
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
	ix, err := vector.Load(path, embed.DefaultModel, 256)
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
	return searchJob(ctx, home, embedFn, embed.Job{Texts: []string{embed.QueryText(q)}}, opts)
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
	return searchJob(ctx, home, embedFn, embed.Job{Images: []string{path}}, opts)
}

func searchJob(ctx context.Context, home string, embedFn EmbedFunc, job embed.Job, opts SearchOptions) ([]Hit, error) {
	path := IndexPath(home)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, errors.New("asset index is empty — run `vivat embed index` first")
		}
		return nil, err
	}
	ix, err := vector.Load(path, embed.DefaultModel, 256)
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
	raw := ix.Search(res.Vectors[0], limit, kinds)
	store := assets.NewStore(home)
	out := make([]Hit, 0, len(raw))
	for _, h := range raw {
		hit := Hit{Rank: len(out) + 1, Score: h.Score, Kind: h.Kind, ID: h.ID, AssetID: h.AssetID, Parent: h.Parent, JobID: h.JobID, AtSec: h.AtSec, Text: h.Text}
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
		out = append(out, hit)
	}
	return out, nil
}
