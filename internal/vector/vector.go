// Package vector is vivat's flat on-disk vector index: one immutable header
// (embedding model + dimension) followed by length-prefixed records carrying a
// meta JSON blob and a float32 vector. Searches are brute-force dot products
// over the L2-normalized vectors loaded in memory — plenty for local asset
// libraries (256d: 10k vectors ≈ 10 MB, ~0.03 ms per scan; 100k ≈ 98 MB, ~6 ms).
package vector

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const (
	// Magic identifies the file format. The trailing newline makes the header
	// line fixed-width so hex dumps / version checks are easy.
	Magic = "VIVIDX1\n"
	// Version is the current record format version.
	Version = 1
)

// Header describes what the vectors in one index file are (model + dimension).
type Header struct {
	Version   int       `json:"version"`
	Model     string    `json:"model"`
	Dim       int       `json:"dim"`
	UpdatedAt time.Time `json:"updatedAt,omitempty"`
}

// Record is one indexed item: metadata for filtering/display plus its vector.
type Record struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // image | frame | prompt | text | transcript
	// Engine labels timed-text provenance: "asr" (speech transcription) or
	// "ocr" (burned-in subtitle/text OCR). Both can coexist for one asset.
	Engine  string `json:"engine,omitempty"`
	AssetID string `json:"assetId,omitempty"`
	// Parent is the source asset id for derived records (frame -> the video asset).
	Parent string    `json:"parent,omitempty"`
	JobID  string    `json:"jobId,omitempty"`
	AtSec  float64   `json:"atSec,omitempty"`
	Text   string    `json:"text,omitempty"` // short snippet for search results
	Vector []float32 `json:"-"`
}

// Hit is one search result.
type Hit struct {
	Record
	Score float32 `json:"score"`
}

// Index is the in-memory form of a vector index file.
type Index struct {
	Header  Header
	Records []Record
}

// New returns an empty index for model at dim.
func New(model string, dim int) *Index {
	return &Index{Header: Header{Version: Version, Model: model, Dim: dim}}
}

// Load reads an index file. A missing file returns an empty index (same model
// and dim as the arguments) and no error, so callers can treat "not built yet"
// uniformly.
func Load(path, model string, dim int) (*Index, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return New(model, dim), nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, 1<<20)
	magic := make([]byte, len(Magic))
	if _, err := io.ReadFull(br, magic); err != nil {
		return nil, fmt.Errorf("vector index %s: read magic: %w", path, err)
	}
	if string(magic) != Magic {
		return nil, fmt.Errorf("vector index %s: bad magic %q (not a vivat vector index)", path, string(magic))
	}
	hdrLen, err := readU32(br)
	if err != nil {
		return nil, fmt.Errorf("vector index %s: read header length: %w", path, err)
	}
	if hdrLen > 16<<20 {
		return nil, fmt.Errorf("vector index %s: header too large (%d bytes)", path, hdrLen)
	}
	hdrBuf := make([]byte, hdrLen)
	if _, err := io.ReadFull(br, hdrBuf); err != nil {
		return nil, fmt.Errorf("vector index %s: read header: %w", path, err)
	}
	var h Header
	if err := json.Unmarshal(hdrBuf, &h); err != nil {
		return nil, fmt.Errorf("vector index %s: decode header: %w", path, err)
	}
	if h.Version != Version {
		return nil, fmt.Errorf("vector index %s: unsupported version %d (this vivat reads version %d)", path, h.Version, Version)
	}
	if h.Dim <= 0 || h.Dim > 8192 {
		return nil, fmt.Errorf("vector index %s: invalid dimension %d", path, h.Dim)
	}
	count, err := readU32(br)
	if err != nil {
		return nil, fmt.Errorf("vector index %s: read record count: %w", path, err)
	}
	recs := make([]Record, 0, count)
	vecBuf := make([]byte, h.Dim*4)
	for i := uint32(0); i < count; i++ {
		metaLen, err := readU32(br)
		if err != nil {
			return nil, fmt.Errorf("vector index %s: record %d meta length: %w", path, i, err)
		}
		if metaLen > 1<<20 {
			return nil, fmt.Errorf("vector index %s: record %d meta too large (%d bytes)", path, i, metaLen)
		}
		metaBuf := make([]byte, metaLen)
		if _, err := io.ReadFull(br, metaBuf); err != nil {
			return nil, fmt.Errorf("vector index %s: record %d meta: %w", path, i, err)
		}
		var r Record
		if err := json.Unmarshal(metaBuf, &r); err != nil {
			return nil, fmt.Errorf("vector index %s: record %d meta decode: %w", path, i, err)
		}
		if _, err := io.ReadFull(br, vecBuf); err != nil {
			return nil, fmt.Errorf("vector index %s: record %d vector: %w", path, i, err)
		}
		v := make([]float32, h.Dim)
		for j := 0; j < h.Dim; j++ {
			v[j] = math.Float32frombits(binary.LittleEndian.Uint32(vecBuf[j*4:]))
		}
		r.Vector = v
		recs = append(recs, r)
	}
	return &Index{Header: h, Records: recs}, nil
}

// Save writes the index atomically (part file + rename) and creates parent
// directories.
func (ix *Index) Save(path string) error {
	if ix.Header.Dim <= 0 {
		return fmt.Errorf("vector index %s: invalid dimension %d", path, ix.Header.Dim)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	h := ix.Header
	h.Version = Version
	// Every save bumps the timestamp so Inspect/Sync can tell when the index
	// last changed (incremental saves included).
	h.UpdatedAt = time.Now().UTC()
	ix.Header = h
	hdrBuf, err := json.Marshal(h)
	if err != nil {
		return err
	}
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(f, 1<<20)
	fail := func(err error) error {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if _, err := w.WriteString(Magic); err != nil {
		return fail(err)
	}
	if err := writeU32(w, uint32(len(hdrBuf))); err != nil {
		return fail(err)
	}
	if _, err := w.Write(hdrBuf); err != nil {
		return fail(err)
	}
	if err := writeU32(w, uint32(len(ix.Records))); err != nil {
		return fail(err)
	}
	vecBuf := make([]byte, h.Dim*4)
	for i, r := range ix.Records {
		if len(r.Vector) != h.Dim {
			return fail(fmt.Errorf("vector index %s: record %d (%s) has vector dim %d, want %d", path, i, r.ID, len(r.Vector), h.Dim))
		}
		metaBuf, merr := json.Marshal(r)
		if merr != nil {
			return fail(merr)
		}
		if err := writeU32(w, uint32(len(metaBuf))); err != nil {
			return fail(err)
		}
		if _, err := w.Write(metaBuf); err != nil {
			return fail(err)
		}
		for j, x := range r.Vector {
			binary.LittleEndian.PutUint32(vecBuf[j*4:], math.Float32bits(x))
		}
		if _, err := w.Write(vecBuf); err != nil {
			return fail(err)
		}
	}
	if err := w.Flush(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func writeU32(w io.Writer, v uint32) error {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	_, err := w.Write(b[:])
	return err
}

func readU32(r io.Reader) (uint32, error) {
	var b [4]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b[:]), nil
}

// IndexByID maps record id → position in Records.
func (ix *Index) IndexByID() map[string]int {
	m := make(map[string]int, len(ix.Records))
	for i, r := range ix.Records {
		m[r.ID] = i
	}
	return m
}

// Upsert inserts or replaces records by ID (replacing keeps the old position
// when possible). It returns how many were added and updated.
func (ix *Index) Upsert(recs []Record) (added, updated int) {
	idx := ix.IndexByID()
	for _, r := range recs {
		if i, ok := idx[r.ID]; ok {
			ix.Records[i] = r
			updated++
		} else {
			ix.Records = append(ix.Records, r)
			idx[r.ID] = len(ix.Records) - 1
			added++
		}
	}
	return added, updated
}

// Prune removes records whose ID is not in keep. It returns the number removed.
func (ix *Index) Prune(keep map[string]bool) int {
	out := ix.Records[:0]
	removed := 0
	for _, r := range ix.Records {
		if keep[r.ID] {
			out = append(out, r)
		} else {
			removed++
		}
	}
	ix.Records = out
	return removed
}

// Search returns the top-limit records by dot product with query (vectors are
// expected L2-normalized). kinds, when non-empty, restricts record kinds.
func (ix *Index) Search(query []float32, limit int, kinds map[string]bool) []Hit {
	if limit <= 0 {
		limit = 10
	}
	if len(query) != ix.Header.Dim {
		return nil
	}
	hits := make([]Hit, 0, len(ix.Records))
	for _, r := range ix.Records {
		if len(kinds) > 0 && !kinds[r.Kind] {
			continue
		}
		if len(r.Vector) != len(query) {
			continue
		}
		var s float32
		for i := range query {
			s += query[i] * r.Vector[i]
		}
		hits = append(hits, Hit{Record: r, Score: s})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].ID < hits[j].ID
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}
