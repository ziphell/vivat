package assets

import (
	"fmt"
	"strings"
	"time"
)

// Session attachment lifecycle:
//
//	staging   kind=attachment, no session/project owner  → expires by TTL
//	bound     kind=attachment, owned by one or more sessions (SessionIDs)
//	          → lives as long as any owning session (RemoveSession detaches;
//	            the record + blob are deleted once the last owner is gone)
//	library   kind="" (PromoteToLibrary) → permanent, same asset:<id> handle
//
// Content addressing keeps one record per sha across all scopes: a library
// asset that is also attached to a session stays a library asset (attaching
// only records the session ownership; deleting the session never deletes it).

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

// AttachToSession records session ownership on the given content records
// (idempotent; unknown ids are ignored). Returns how many records changed.
func (s *Store) AttachToSession(assetIDs []string, sessionID string) (int, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" || len(assetIDs) == 0 {
		return 0, nil
	}
	seen := map[string]bool{}
	updated := 0
	for _, raw := range assetIDs {
		id := normalizeAssetID(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		a, err := s.Get(id)
		if err != nil {
			continue // referenced id that is not in the store: nothing to own
		}
		found := false
		for _, sid := range a.SessionIDs {
			if sid == sessionID {
				found = true
				break
			}
		}
		if found {
			continue
		}
		a.SessionIDs = append(a.SessionIDs, sessionID)
		if werr := s.writeMeta(a); werr != nil {
			return updated, werr
		}
		updated++
	}
	return updated, nil
}

// DetachFromSession removes sessionID from every record that owns it. Records
// that are attachment-only and lose their last owner (no session, no project,
// not library) are deleted together with their blob. Library and project media
// records just drop the session ownership. Returns updated / deleted counts.
func (s *Store) DetachFromSession(sessionID string) (updated, deleted int, err error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return 0, 0, nil
	}
	all, lerr := s.ListAll()
	if lerr != nil {
		return 0, 0, lerr
	}
	for _, a := range all {
		next := make([]string, 0, len(a.SessionIDs))
		found := false
		for _, sid := range a.SessionIDs {
			if sid == sessionID {
				found = true
				continue
			}
			next = append(next, sid)
		}
		if !found {
			continue
		}
		if len(next) == 0 && a.Kind == KindAttachment && len(a.ProjectIDs) == 0 && a.UsedAt == nil {
			if derr := s.Delete(a.ID); derr != nil {
				return updated, deleted, derr
			}
			deleted++
			continue
		}
		a.SessionIDs = next
		if werr := s.writeMeta(a); werr != nil {
			return updated, deleted, werr
		}
		updated++
	}
	return updated, deleted, nil
}

// CleanupStagingAttachments removes attachment records that were never bound
// to a session or project and are older than ttl. With dryRun it only counts.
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
		if a.Kind != KindAttachment || len(a.SessionIDs) > 0 || len(a.ProjectIDs) > 0 || a.UsedAt != nil || a.UseCount > 0 {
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

// ListBySession returns the records attached to one session, newest first.
func (s *Store) ListBySession(sessionID string) ([]Asset, error) {
	sessionID = strings.TrimSpace(sessionID)
	return s.list(func(a Asset) bool {
		for _, sid := range a.SessionIDs {
			if sid == sessionID {
				return true
			}
		}
		return false
	})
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
