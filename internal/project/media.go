package project

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// Project media: files imported directly into a project as content-addressed
// records (kind=project, owned by the project id) without going through the
// library index. Timeline clips reference them as asset:<id> — the same
// handle as library assets; promoting to the library only flips the kind.

// MediaReplaceResult reports what a project-wide media replacement changed.
type MediaReplaceResult struct {
	OK        bool                 `json:"ok"`
	From      string               `json:"from"`
	To        string               `json:"to"`
	Replaced  int                  `json:"replaced"`
	Timelines []MediaReplaceChange `json:"timelines,omitempty"`
}

// MediaReplaceChange is one timeline touched by ReplaceMedia.
type MediaReplaceChange struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Replaced int    `json:"replaced"`
	Revision int    `json:"revision"`
}

// ID is the stable project id (the project folder name; renames keep it).
func (p *Project) ID() string { return p.Info().ID }

// ListMedia returns the content records owned by this project (project media
// imported into it, including library assets that were also imported).
func (p *Project) ListMedia() ([]assets.Asset, error) {
	return assets.NewStore(config.Home()).ListByProject(p.ID())
}

// ImportMediaPath imports a local file into the project media scope and
// returns its content-addressed record (handle asset:<id>). The source file is
// left untouched (bytes are streamed into the blob store, deduplicated by
// content). Network URLs are refused — download them to a local file first.
func (p *Project) ImportMediaPath(path, mimeOverride string) (assets.Asset, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return assets.Asset{}, fmt.Errorf("%w: path is required", ErrInvalid)
	}
	if timeline.IsNetworkSrc(path) {
		return assets.Asset{}, fmt.Errorf("%w: network URLs are not supported here (download the file locally first): %s", ErrInvalid, path)
	}
	abs, err := pathx.Abs(path)
	if err != nil {
		return assets.Asset{}, err
	}
	f, err := os.Open(abs)
	if err != nil {
		return assets.Asset{}, err
	}
	defer f.Close()
	info, serr := f.Stat()
	if serr != nil {
		return assets.Asset{}, serr
	}
	if info.IsDir() {
		return assets.Asset{}, fmt.Errorf("%w: %s is a directory", ErrInvalid, abs)
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	mimeType := strings.TrimSpace(mimeOverride)
	if mimeType == "" {
		mimeType = assets.GuessMime("", head, abs)
	}
	if _, serr := f.Seek(0, io.SeekStart); serr != nil {
		return assets.Asset{}, serr
	}
	store := assets.NewStore(config.Home())
	return store.PutReaderScoped(f, mimeType, assets.Source{Kind: "upload", Name: filepath.Base(abs)},
		assets.Scope{Kind: assets.KindProject, ProjectID: p.ID()})
}

// ImportMediaReader streams an uploaded file (browser multipart) into the
// project media scope.
func (p *Project) ImportMediaReader(r io.Reader, name, mimeType string) (assets.Asset, error) {
	name = strings.TrimSpace(filepath.Base(strings.ReplaceAll(name, "\\", "/")))
	if name == "" || name == "." || name == "/" {
		name = "upload"
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(r, head)
	head = head[:n]
	if strings.TrimSpace(mimeType) == "" {
		mimeType = assets.GuessMime("", head, name)
	}
	store := assets.NewStore(config.Home())
	return store.PutReaderScoped(io.MultiReader(bytes.NewReader(head), r), mimeType,
		assets.Source{Kind: "upload", Name: name}, assets.Scope{Kind: assets.KindProject, ProjectID: p.ID()})
}

// RemoveMedia detaches one content record from this project; project-only
// content with no remaining owner is deleted (blob included).
func (p *Project) RemoveMedia(assetID string) (deleted bool, err error) {
	return assets.NewStore(config.Home()).DetachFromProject(assetID, p.ID())
}

// RemoveAllMedia drops every media record owned by this project.
func (p *Project) RemoveAllMedia() (updated, deleted int, err error) {
	return assets.NewStore(config.Home()).RemoveFromProject(p.ID())
}

func countSrcRefs(doc *timeline.Document, src string) int {
	count := 0
	for ti := range doc.Tracks {
		tr := &doc.Tracks[ti]
		for ci := range tr.Clips {
			c := &tr.Clips[ci]
			if c.Src == src {
				count++
			}
			for _, t := range c.Takes {
				if t == src {
					count++
				}
			}
		}
		for oi := range tr.Overlays {
			if tr.Overlays[oi].Src == src {
				count++
			}
		}
	}
	return count
}

// ReplaceMedia rewrites every clip / take / overlay source equal to from into
// to across all timelines of the project (one revision per changed timeline).
// Content-addressed ids are immutable, so "replacing" a resource means
// pointing every reference at the new asset id with this operation.
func (p *Project) ReplaceMedia(from, to string) (MediaReplaceResult, error) {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	res := MediaReplaceResult{From: from, To: to}
	if from == "" || to == "" {
		return res, fmt.Errorf("%w: from and to are required (asset:<id> or a local path)", ErrInvalid)
	}
	if from == to {
		return res, fmt.Errorf("%w: from and to are the same reference", ErrInvalid)
	}
	if timeline.IsNetworkSrc(to) {
		return res, fmt.Errorf("%w: %s", ErrInvalid, timeline.NetworkSrcError(to).Error())
	}
	for _, e := range p.Manifest.Timelines {
		sourcePath, serr := p.entrySource(e)
		if serr != nil {
			return res, serr
		}
		raw, rerr := os.ReadFile(sourcePath)
		if rerr != nil {
			return res, rerr
		}
		doc, _, perr := timeline.ParseTLML(string(raw))
		if perr != nil {
			return res, fmt.Errorf("timeline %s: %w", e.ID, perr)
		}
		matched := countSrcRefs(doc, from)
		if matched == 0 {
			continue
		}
		next, _, aerr := timeline.ApplyWithOptions(doc, []timeline.Op{{"op": "replace_src", "from": from, "to": to}}, timeline.ApplyOptions{})
		if aerr != nil {
			return res, fmt.Errorf("timeline %s: %w", e.ID, aerr)
		}
		next = timeline.QuantizeDocument(next)
		mode := os.FileMode(0o644)
		if info, ierr := os.Stat(sourcePath); ierr == nil {
			mode = info.Mode().Perm()
		}
		if werr := writeAtomic(sourcePath, []byte(timeline.PrintTLML(next)), mode); werr != nil {
			return res, werr
		}
		res.Replaced += matched
		res.Timelines = append(res.Timelines, MediaReplaceChange{ID: e.ID, Name: e.Name, Replaced: matched, Revision: next.Revision})
	}
	res.OK = true
	return res, nil
}

// ValidateMediaSrc rejects a network URL used where a timeline source is
// expected (helper for callers outside this package).
func ValidateMediaSrc(src string) error {
	if timeline.IsNetworkSrc(src) {
		return errors.New(timeline.NetworkSrcError(src).Error())
	}
	return nil
}
