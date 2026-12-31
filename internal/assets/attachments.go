package assets

import (
	"fmt"
	"strings"
	"time"
)

// Attachment lifecycle:
//
//	staging   kind=attachment, not yet used  → expires by TTL
//	library   kind="" (PromoteToLibrary) → permanent, same asset:<id> handle
//
// Content addressing keeps one record per sha across all scopes: promoting an
// attachment flips the kind without changing the asset:<id> handle.

// DefaultStagingAttachmentTTL is how long an unsent attachment survives before
// the storage GC removes it.
const DefaultStagingAttachmentTTL = 24 * time.Hour

// MarkUsed records that the content was consumed as an input (generation /
// tool call). Only attachments are tracked: an attachment that was used stops
// being staging garbage and is retained until explicitly deleted or promoted.
func (s *Store) MarkUsed(assetIDs ...string) {
	now := time.Now().UTC()
	for _, raw := range assetIDs {
		id := normalizeAssetID(raw)
		if id == "" {
			continue
		}
		a, err := s.Get(id)
		if err != nil || a.Kind != KindAttachment {
			continue
		}
		if a.UsedAt == nil {
			a.UsedAt = &now
		}
		a.UseCount++
		_ = s.writeMeta(a)
	}
}

func normalizeAssetID(id string) string {
	return strings.TrimPrefix(strings.TrimSpace(id), "asset:")
}

// CleanupStagingAttachments removes staging attachment records that were never
// used/owned by a project and are older than ttl. With dryRun it only counts.
func (s *Store) CleanupStagingAttachments(now time.Time, ttl time.Duration, dryRun bool) (deleted int, freed int64, err error) {
	if ttl <= 0 {
		ttl = DefaultStagingAttachmentTTL
	}
	all, lerr := s.ListAll()
	if lerr != nil {
		return 0, 0, lerr
	}
	for _, a := range all {
		// Only never-used staging attachments expire; used inputs are the basis
		// of outputs and are managed explicitly (delete / promote).
		if a.Kind != KindAttachment || len(a.ProjectIDs) > 0 || a.UsedAt != nil || a.UseCount > 0 {
			continue
		}
		if !a.CreatedAt.IsZero() && now.Sub(a.CreatedAt) < ttl {
			continue
		}
		deleted++
		freed += a.Size
		if dryRun {
			continue
		}
		if derr := s.Delete(a.ID); derr != nil {
			return deleted - 1, freed - a.Size, derr
		}
	}
	return deleted, freed, nil
}

// PromoteToLibrary turns a project media / attachment record into a library
// asset: only the kind changes, the asset:<id> handle stays the same and the
// blob is untouched.
func (s *Store) PromoteToLibrary(assetID string) (Asset, error) {
	id := normalizeAssetID(assetID)
	if id == "" {
		return Asset{}, fmt.Errorf("asset id is required")
	}
	a, err := s.Get(id)
	if err != nil {
		return Asset{}, err
	}
	if IsLibraryAsset(a) {
		return a, nil
	}
	a.Kind = KindLibrary
	if werr := s.writeMeta(a); werr != nil {
		return Asset{}, werr
	}
	return a, nil
}
