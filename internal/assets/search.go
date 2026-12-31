package assets

import (
	"fmt"
	"sort"
	"strings"
)

// ListOptions filters and paginates the asset library.
//
// Query is a case-insensitive keyword match over the asset's own metadata
// (id, mime, mediaType, source kind/name/provider/protocol/model/jobId);
// multiple whitespace-separated terms must all match (AND). MediaType and Kind
// narrow by category ("" or "all" = any). Limit <= 0 returns every match after
// Offset.
type ListOptions struct {
	Query     string
	MediaType string
	Kind      string
	// Scope selects which records to include: "" / "library" (default) lists
	// library assets only; "attachment" lists session attachments; "project"
	// lists project media; "all" lists every kind (explicit management view).
	Scope  string
	Sort   string // newest (default) | oldest | id
	Limit  int
	Offset int
}

// ListResult is one page of assets plus the totals needed for paging and
// category chips.
type ListResult struct {
	Assets []Asset `json:"assets"`
	// Total is the number of assets matching Query+MediaType+Kind (before paging).
	Total int `json:"total"`
	// Categories counts assets per mediaType among those matching Query+Kind
	// (the MediaType filter is not applied, so a UI can show its category tabs).
	Categories map[string]int `json:"categories"`
	// Query / MediaType / Kind echo the normalized filters.
	Query     string `json:"query,omitempty"`
	MediaType string `json:"mediaType,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Scope     string `json:"scope,omitempty"`
	Sort      string `json:"sort,omitempty"`
	Limit     int    `json:"limit,omitempty"`
	Offset    int    `json:"offset"`
	HasMore   bool   `json:"hasMore"`
}

// NormalizeSort normalizes an asset list sort key ("" -> newest).
func NormalizeSort(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "newest", "recent", "created-desc", "new":
		return "newest"
	case "oldest", "old", "created-asc":
		return "oldest"
	case "id", "name":
		return "id"
	default:
		return ""
	}
}

// MediaTypes are the library's asset categories, in display order.
var MediaTypes = []string{"image", "video", "audio", "text", "other"}

// NormalizeScope normalizes an asset scope filter: "" / "library" (default),
// "attachment", "project", "all".
func NormalizeScope(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "attachment", "attachments":
		return "attachment"
	case "project", "projects":
		return "project"
	case "all", "any":
		return "all"
	default:
		return ""
	}
}

// NormalizeMediaType lowercases a category filter ("" / "all" -> "").
func NormalizeMediaType(v string) string {
	t := strings.ToLower(strings.TrimSpace(v))
	if t == "all" || t == "any" {
		return ""
	}
	return t
}

// ValidMediaType reports whether t is one of MediaTypes (or "").
func ValidMediaType(t string) bool {
	if t == "" {
		return true
	}
	for _, m := range MediaTypes {
		if t == m {
			return true
		}
	}
	return false
}

// Search returns the assets matching opts.Query / opts.MediaType / opts.Kind,
// sorted by opts.Sort (default newest first), paginated by opts.Limit/opts.Offset,
// with totals for paging.
func (s *Store) Search(opts ListOptions) (ListResult, error) {
	sortBy := NormalizeSort(opts.Sort)
	if sortBy == "" {
		return ListResult{}, fmt.Errorf("unknown asset sort %q (use newest|oldest|id)", strings.TrimSpace(opts.Sort))
	}
	res := ListResult{
		Categories: map[string]int{},
		Query:      strings.TrimSpace(opts.Query),
		MediaType:  NormalizeMediaType(opts.MediaType),
		Kind:       strings.ToLower(strings.TrimSpace(opts.Kind)),
		Sort:       sortBy,
		Limit:      opts.Limit,
		Offset:     opts.Offset,
	}
	if res.Kind == "all" || res.Kind == "any" {
		res.Kind = ""
	}
	res.Scope = NormalizeScope(opts.Scope)
	if res.Offset < 0 {
		res.Offset = 0
	}
	all, err := s.list(func(a Asset) bool {
		switch res.Scope {
		case "attachment":
			return a.Kind == KindAttachment
		case "project":
			return a.Kind == KindProject || len(a.ProjectIDs) > 0
		case "all":
			return true
		default:
			return IsLibraryAsset(a)
		}
	})
	if err != nil {
		return res, err
	}
	terms := strings.Fields(strings.ToLower(res.Query))
	matched := make([]Asset, 0, len(all))
	for _, a := range all {
		if res.Kind != "" && !strings.EqualFold(strings.TrimSpace(a.Source.Kind), res.Kind) {
			continue
		}
		if !matchesTerms(a, terms) {
			continue
		}
		res.Categories[a.MediaType]++
		if res.MediaType != "" && !strings.EqualFold(a.MediaType, res.MediaType) {
			continue
		}
		matched = append(matched, a)
	}
	res.Total = len(matched)
	sort.SliceStable(matched, func(i, j int) bool {
		a, b := matched[i], matched[j]
		switch sortBy {
		case "oldest":
			if !a.CreatedAt.Equal(b.CreatedAt) {
				return a.CreatedAt.Before(b.CreatedAt)
			}
			return a.ID < b.ID
		case "id":
			return a.ID < b.ID
		default: // newest
			if !a.CreatedAt.Equal(b.CreatedAt) {
				return a.CreatedAt.After(b.CreatedAt)
			}
			return a.ID > b.ID
		}
	})
	page := matched
	if res.Offset >= len(matched) {
		page = []Asset{}
	} else {
		page = matched[res.Offset:]
	}
	if res.Limit > 0 && len(page) > res.Limit {
		page = page[:res.Limit]
		res.HasMore = res.Offset+res.Limit < res.Total
	}
	if page == nil {
		page = []Asset{}
	}
	res.Assets = page
	return res, nil
}

func matchesTerms(a Asset, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	parts := []string{
		a.ID, a.Mime, a.MediaType,
		a.Source.Kind, a.Source.Name, a.Source.Provider, a.Source.Protocol, a.Source.Model, a.Source.JobID,
		a.Source.Prompt,
	}
	// File-extension keyword ("srt", "png", "mp4", …) derived from the MIME type.
	if ext := strings.TrimPrefix(strings.ToLower(ExtForMime(a.Mime)), "."); ext != "" {
		parts = append(parts, ext)
	}
	hay := strings.ToLower(strings.Join(parts, "\x00"))
	for _, t := range terms {
		if !strings.Contains(hay, t) {
			return false
		}
	}
	return true
}
