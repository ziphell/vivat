package vindex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/embed"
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

// Infos describes the asset index on disk (for status output).
type Info struct {
	Exists    bool           `json:"exists"`
	Path      string         `json:"path"`
	Model     string         `json:"model,omitempty"`
	Dim       int            `json:"dim,omitempty"`
	Records   int            `json:"records"`
	Kinds     map[string]int `json:"kinds,omitempty"`
	UpdatedAt time.Time      `json:"updatedAt,omitempty"`
}

// Inspect reports the asset index state without loading vectors into memory.
func Inspect(home string) (Info, error) {
	path := IndexPath(home)
	out := Info{Path: path}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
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
	for _, r := range ix.Records {
		out.Kinds[r.Kind]++
	}
	return out, nil
}

// Search embeds query with the same model/dimension as the index and returns
// the top hits by cosine similarity.
func Search(ctx context.Context, home string, embedFn EmbedFunc, query string, opts SearchOptions) ([]Hit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, errors.New("search query is required")
	}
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
	res, err := embedFn(ctx, embed.Job{Texts: []string{embed.QueryText(q)}}, embed.Options{Dim: ix.Header.Dim, Timeout: opts.Timeout})
	if err != nil {
		return nil, err
	}
	if res == nil || len(res.Vectors) != 1 || len(res.Vectors[0]) != ix.Header.Dim {
		return nil, fmt.Errorf("embedding the query returned an unexpected vector shape")
	}
	raw := ix.Search(res.Vectors[0], limit, kinds)
	store := assets.NewStore(home)
	out := make([]Hit, 0, len(raw))
	for i, h := range raw {
		hit := Hit{Rank: i + 1, Score: h.Score, Kind: h.Kind, ID: h.ID, AssetID: h.AssetID, Parent: h.Parent, JobID: h.JobID, AtSec: h.AtSec, Text: h.Text}
		if h.AssetID != "" {
			if a, aerr := store.Get(h.AssetID); aerr == nil {
				aa := a
				hit.Asset = &aa
			}
		}
		out = append(out, hit)
	}
	return out, nil
}
