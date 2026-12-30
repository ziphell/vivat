// Package assets implements vivat's local content-addressed asset store.
//
// Layout under $VIVAT_HOME/assets:
//
//	blobs/<sha[0:2]>/<sha256>   raw bytes (content-addressed, deduplicated)
//	meta/<asset_id>.json        metadata (asset id is "asset_" + sha256[:16])
package assets

import (
	"bytes"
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
	// Prompt is the generation prompt that produced this asset (truncated to a
	// few thousand runes). It makes asset keyword search and embedding of
	// prompt text possible without reading the job record.
	Prompt string `json:"prompt,omitempty"`
	// Parent is the source asset id for derived assets (a frame extracted from
	// a video, a sheet, …) and AtSec the timestamp within that source.
	Parent string  `json:"parent,omitempty"`
	AtSec  float64 `json:"atSec,omitempty"`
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
	// Media holds probed duration/resolution/fps/codec/hasAudio metadata
	// (persisted at ingest; lazily backfilled for older assets).
	Media *MediaInfo `json:"media,omitempty"`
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
	return s.PutReader(bytes.NewReader(data), mimeType, src)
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

	return s.finishMeta(id, sha, size, mimeType, src)
}

// sniffStoredMime fills a generic or empty declared MIME from the blob's
// leading bytes (and the source file extension) so the media type and the
// ingest probe still work when a download carried no useful Content-Type.
func sniffStoredMime(blob, declared, name string) string {
	base := strings.ToLower(strings.TrimSpace(declared))
	if i := strings.Index(base, ";"); i >= 0 {
		base = strings.TrimSpace(base[:i])
	}
	if !isGenericMime(base) {
		return declared
	}
	f, err := os.Open(blob)
	if err != nil {
		return declared
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	if n <= 0 {
		return declared
	}
	guessed := GuessMime(declared, head[:n], name)
	if guessed == "" || isGenericMime(guessed) {
		return declared
	}
	return guessed
}

// finishMeta writes (or reuses) the metadata record once the blob is in place.
func (s *Store) finishMeta(id, sha string, size int64, mimeType string, src Source) (Asset, error) {
	// Reuse an existing metadata record when the same content was stored before.
	if existing, err := s.Get(id); err == nil {
		return existing, nil
	}
	blob := s.blobPath(sha)
	mimeType = sniffStoredMime(blob, mimeType, src.Name)
	asset := Asset{
		ID:        id,
		MediaType: MediaTypeFromMime(mimeType),
		Mime:      mimeType,
		Size:      size,
		Sha256:    sha,
		CreatedAt: time.Now().UTC(),
		Source:    src,
	}
	// Probe the stored bytes for container metadata (dimensions, duration,
	// fps, codecs, audio layout, alpha) so every product lands with media info.
	asset.Media = probeAssetMedia(blob, mimeType, asset.MediaType)
	if err := s.writeMeta(asset); err != nil {
		return Asset{}, err
	}
	return asset, nil
}

// writeMeta persists an asset metadata record atomically (temp + rename).
func (s *Store) writeMeta(asset Asset) error {
	data, err := json.MarshalIndent(asset, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(s.Root, "meta"), 0o700); err != nil {
		return err
	}
	path := s.metaPath(asset.ID)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, 10), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// PutFile imports the file at path without loading it into memory: it streams
// the bytes through sha256 and, when the content is new, moves the file into
// the blob store (rename when on the same volume, streaming copy otherwise).
// The source file is consumed (moved or removed) on success. Used for video
// exports, where holding the whole file in memory is what we are avoiding.
func (s *Store) PutFile(path, mimeType string, src Source) (Asset, error) {
	if err := os.MkdirAll(filepath.Join(s.Root, "blobs"), 0o700); err != nil {
		return Asset{}, err
	}
	if err := os.MkdirAll(filepath.Join(s.Root, "meta"), 0o700); err != nil {
		return Asset{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return Asset{}, err
	}
	hash := sha256.New()
	size, err := io.Copy(hash, f)
	cerr := f.Close()
	if err != nil {
		return Asset{}, err
	}
	if cerr != nil {
		return Asset{}, cerr
	}
	sha := hex.EncodeToString(hash.Sum(nil))
	id := assetID(sha)
	blob := s.blobPath(sha)

	_, statErr := os.Stat(blob)
	switch {
	case errors.Is(statErr, os.ErrNotExist):
		if err := os.MkdirAll(filepath.Dir(blob), 0o700); err != nil {
			return Asset{}, err
		}
		if rerr := os.Rename(path, blob); rerr != nil {
			// Cross-volume (or the target appeared concurrently): stream a copy
			// into a temp file next to the blob and swap it in.
			tmp, terr := os.CreateTemp(filepath.Dir(blob), ".incoming-*")
			if terr != nil {
				return Asset{}, terr
			}
			tmpName := tmp.Name()
			defer os.Remove(tmpName)
			in, oerr := os.Open(path)
			if oerr != nil {
				_ = tmp.Close()
				return Asset{}, oerr
			}
			_, cerr := io.Copy(tmp, in)
			_ = in.Close()
			if cerr == nil {
				cerr = tmp.Close()
			} else {
				_ = tmp.Close()
			}
			if cerr != nil {
				return Asset{}, cerr
			}
			if rerr := os.Rename(tmpName, blob); rerr != nil {
				if _, serr := os.Stat(blob); serr != nil {
					return Asset{}, rerr
				}
			}
		}
		_ = os.Remove(path)
	case statErr != nil:
		return Asset{}, statErr
	default:
		_ = os.Remove(path)
	}
	return s.finishMeta(id, sha, size, mimeType, src)
}

// CopyFile copies src to dst (streaming, creating or truncating dst).
func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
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
	asset.CreatedAt = asset.CreatedAt.UTC()
	if asset.Media == nil {
		mimeType := sniffStoredMime(s.blobPath(asset.Sha256), asset.Mime, asset.Source.Name)
		mediaType := asset.MediaType
		if mimeType != asset.Mime {
			asset.Mime = mimeType
			mediaType = MediaTypeFromMime(mimeType)
			asset.MediaType = mediaType
		}
		if media := probeAssetMedia(s.blobPath(asset.Sha256), asset.Mime, mediaType); media != nil {
			asset.Media = media
			_ = s.writeMeta(asset)
		}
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
			if a.Media == nil {
				mimeType := sniffStoredMime(s.blobPath(a.Sha256), a.Mime, a.Source.Name)
				mediaType := a.MediaType
				if mimeType != a.Mime {
					a.Mime = mimeType
					mediaType = MediaTypeFromMime(mimeType)
					a.MediaType = mediaType
				}
				if media := probeAssetMedia(s.blobPath(a.Sha256), a.Mime, mediaType); media != nil {
					a.Media = media
					_ = s.writeMeta(a)
				}
			}
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}
