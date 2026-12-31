package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ImportFromCloud stores a content object received from the cloud Cloud Drive,
// preserving the metadata the source device recorded. The blob is verified
// against the declared sha256 (and size, when non-zero) before it is kept;
// existing local metadata is merged (scope unions, never overwrites content).
// Assets are content-addressed and immutable, so this merge is conflict-free.
func (s *Store) ImportFromCloud(a Asset, r io.Reader) (Asset, error) {
	sha := strings.ToLower(strings.TrimSpace(a.Sha256))
	if len(sha) != 64 {
		return Asset{}, fmt.Errorf("sync asset %q: invalid sha256", a.ID)
	}
	if _, err := hex.DecodeString(sha); err != nil {
		return Asset{}, fmt.Errorf("sync asset %q: invalid sha256: %w", a.ID, err)
	}
	id := assetID(sha)
	if a.ID != "" && a.ID != id {
		return Asset{}, fmt.Errorf("sync asset id %q does not match sha256 (%s)", a.ID, id)
	}
	if err := os.MkdirAll(filepath.Join(s.Root, "blobs"), 0o700); err != nil {
		return Asset{}, err
	}
	if err := os.MkdirAll(filepath.Join(s.Root, "meta"), 0o700); err != nil {
		return Asset{}, err
	}
	tmp, err := os.CreateTemp(filepath.Join(s.Root, "blobs"), ".incoming-*")
	if err != nil {
		return Asset{}, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, hash), r)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return Asset{}, err
	}
	got := hex.EncodeToString(hash.Sum(nil))
	if got != sha {
		return Asset{}, fmt.Errorf("sync asset %s: sha256 mismatch (got %s)", id, got)
	}
	if a.Size > 0 && a.Size != size {
		return Asset{}, fmt.Errorf("sync asset %s: size mismatch (declared %d, got %d)", id, a.Size, size)
	}
	blob := s.blobPath(sha)
	if _, statErr := os.Stat(blob); errors.Is(statErr, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(blob), 0o700); err != nil {
			return Asset{}, err
		}
		if err := os.Rename(tmpName, blob); err != nil {
			return Asset{}, err
		}
	}

	if existing, gerr := s.Get(id); gerr == nil {
		merged := existing
		changed := false
		if len(a.ProjectIDs) > 0 {
			for _, pid := range a.ProjectIDs {
				if pid != "" && !containsString(merged.ProjectIDs, pid) {
					merged.ProjectIDs = append(merged.ProjectIDs, pid)
					changed = true
				}
			}
		}
		if len(a.SessionIDs) > 0 {
			for _, sid := range a.SessionIDs {
				if sid != "" && !containsString(merged.SessionIDs, sid) {
					merged.SessionIDs = append(merged.SessionIDs, sid)
					changed = true
				}
			}
		}
		if IsLibraryAsset(a) && !IsLibraryAsset(merged) {
			merged.Kind = KindLibrary
			changed = true
		}
		if a.UsedAt != nil && (merged.UsedAt == nil || a.UsedAt.Before(*merged.UsedAt)) {
			merged.UsedAt = a.UsedAt
			changed = true
		}
		if a.UseCount > merged.UseCount {
			merged.UseCount = a.UseCount
			changed = true
		}
		if merged.Media == nil && a.Media != nil {
			merged.Media = a.Media
			changed = true
		}
		if merged.Source.Prompt == "" && a.Source.Prompt != "" {
			merged.Source.Prompt = a.Source.Prompt
			changed = true
		}
		if merged.Mime == "" && a.Mime != "" {
			merged.Mime = a.Mime
			changed = true
		}
		if changed {
			if err := s.writeMeta(merged); err != nil {
				return Asset{}, err
			}
		}
		return merged, nil
	}

	a.ID = id
	a.Sha256 = sha
	a.Size = size
	if a.Kind == "" || a.Kind == "asset" {
		a.Kind = KindLibrary
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	if strings.TrimSpace(a.Mime) == "" {
		a.Mime = sniffStoredMime(blob, a.Mime, a.Source.Name)
	}
	a.MediaType = strings.ToLower(strings.TrimSpace(a.MediaType))
	if a.MediaType == "" {
		a.MediaType = MediaTypeFromMime(a.Mime)
	}
	if a.Media == nil {
		a.Media = probeAssetMedia(blob, a.Mime, a.MediaType)
	}
	if err := s.writeMeta(a); err != nil {
		return Asset{}, err
	}
	return a, nil
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// OpenBlob returns a readable stream of the asset's stored bytes (for sync
// upload without loading large media into memory).
func (s *Store) OpenBlob(a Asset) (*os.File, error) {
	return os.Open(s.blobPath(a.Sha256))
}
