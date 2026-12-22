// Package assets implements vivat's local content-addressed asset store.
//
// Layout under $VIVAT_HOME/assets:
//
//	blobs/<sha[0:2]>/<sha256>   raw bytes (content-addressed, deduplicated)
//	meta/<asset_id>.json        metadata (asset id is "asset_" + sha256[:16])
package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Source records where an asset came from (provenance).
type Source struct {
	Kind     string `json:"kind"`           // generate | upload | file | url | render
	Name     string `json:"name,omitempty"` // original file name for uploads / imports
	Provider string `json:"provider,omitempty"`
	Protocol string `json:"protocol,omitempty"`
	Model    string `json:"model,omitempty"`
	JobID    string `json:"jobId,omitempty"`
}

// Asset is one stored media object.
type Asset struct {
	ID        string    `json:"id"`
	MediaType string    `json:"mediaType"` // image | video | audio | text | other
	Mime      string    `json:"mime,omitempty"`
	Size      int64     `json:"size"`
	Sha256    string    `json:"sha256"`
	CreatedAt time.Time `json:"createdAt"`
	Source    Source    `json:"source"`
}

// Store is the local asset library.
type Store struct {
	Root string
}

// NewStore returns the store under home (usually config.Home()).
func NewStore(home string) *Store {
	return &Store{Root: filepath.Join(home, "assets")}
}

func (s *Store) blobPath(sha string) string {
	if len(sha) < 2 {
		return filepath.Join(s.Root, "blobs", sha)
	}
	return filepath.Join(s.Root, "blobs", sha[:2], sha)
}

func (s *Store) metaPath(id string) string {
	return filepath.Join(s.Root, "meta", id+".json")
}

// MediaTypeFromMime maps a MIME type to vivat's coarse media type.
func MediaTypeFromMime(mime string) string {
	mime = strings.ToLower(strings.TrimSpace(mime))
	switch {
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case strings.HasPrefix(mime, "video/"):
		return "video"
	case strings.HasPrefix(mime, "audio/"):
		return "audio"
	case strings.HasPrefix(mime, "text/"), mime == "application/x-subrip", mime == "application/srt":
		return "text"
	default:
		return "other"
	}
}

func assetID(sha string) string {
	if len(sha) > 16 {
		sha = sha[:16]
	}
	return "asset_" + sha
}

// PutBytes stores data and returns the asset (content-addressed, deduplicated).
func (s *Store) PutBytes(data []byte, mimeType string, src Source) (Asset, error) {
	return s.PutReader(strings.NewReader(string(data)), mimeType, src)
}

// PutReader streams r into the blob store while hashing it.
func (s *Store) PutReader(r io.Reader, mimeType string, src Source) (Asset, error) {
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
	sha := hex.EncodeToString(hash.Sum(nil))
	id := assetID(sha)
	blob := s.blobPath(sha)

	if _, statErr := os.Stat(blob); errors.Is(statErr, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(blob), 0o700); err != nil {
			return Asset{}, err
		}
		if err := os.Rename(tmpName, blob); err != nil {
			return Asset{}, err
		}
	}

	// Reuse an existing metadata record when the same content was stored before.
	if existing, err := s.Get(id); err == nil {
		return existing, nil
	}

	asset := Asset{
		ID:        id,
		MediaType: MediaTypeFromMime(mimeType),
		Mime:      mimeType,
		Size:      size,
		Sha256:    sha,
		CreatedAt: time.Now().UTC(),
		Source:    src,
	}
	data, err := json.MarshalIndent(asset, "", "  ")
	if err != nil {
		return Asset{}, err
	}
	if err := os.WriteFile(s.metaPath(id), append(data, '\n'), 0o600); err != nil {
		return Asset{}, err
	}
	return asset, nil
}

// Get loads one asset's metadata.
func (s *Store) Get(id string) (Asset, error) {
	data, err := os.ReadFile(s.metaPath(id))
	if err != nil {
		return Asset{}, fmt.Errorf("asset %s: %w", id, err)
	}
	var asset Asset
	if err := json.Unmarshal(data, &asset); err != nil {
		return Asset{}, fmt.Errorf("parse asset %s: %w", id, err)
	}
	return asset, nil
}

// Read returns the raw bytes of an asset.
func (s *Store) Read(id string) ([]byte, error) {
	asset, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(s.blobPath(asset.Sha256))
}

// BlobPath returns the on-disk path of the asset's bytes.
func (s *Store) BlobPath(id string) (string, error) {
	asset, err := s.Get(id)
	if err != nil {
		return "", err
	}
	return s.blobPath(asset.Sha256), nil
}

// Delete removes an asset's metadata and its content blob. Assets are
// content-addressed (one id per sha256 prefix), so the blob belongs to this
// asset alone.
func (s *Store) Delete(id string) error {
	asset, err := s.Get(id)
	if err != nil {
		return err
	}
	if err := os.Remove(s.metaPath(id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	if asset.Sha256 != "" {
		if err := os.Remove(s.blobPath(asset.Sha256)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// List returns all assets, newest first.
func (s *Store) List() ([]Asset, error) {
	entries, err := os.ReadDir(filepath.Join(s.Root, "meta"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]Asset, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.Root, "meta", e.Name()))
		if err != nil {
			continue
		}
		var a Asset
		if json.Unmarshal(data, &a) == nil {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}
