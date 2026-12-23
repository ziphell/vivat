// Package mediaref resolves vivat media references (asset:<id>, bare asset ids
// or local paths) to a local file plus metadata, shared by the recording,
// image and understand tools.
package mediaref

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
)

// Local is a resolved local media reference.
type Local struct {
	Ref       string        `json:"ref"`
	AssetID   string        `json:"assetId,omitempty"`
	Path      string        `json:"path"`
	Mime      string        `json:"mime,omitempty"`
	MediaType string        `json:"mediaType,omitempty"`
	Size      int64         `json:"size,omitempty"`
	Asset     *assets.Asset `json:"asset,omitempty"`
}

// Resolve resolves ref (asset:<id>, asset_<id>, or a local file path) to a
// local file. Remote URLs and data URLs are rejected: media tools operate on
// local files or library assets.
func Resolve(ref string) (Local, error) {
	raw := strings.TrimSpace(ref)
	if raw == "" {
		return Local{}, fmt.Errorf("media reference is required (asset:<id> or a local path)")
	}
	if strings.HasPrefix(strings.ToLower(raw), "http://") || strings.HasPrefix(strings.ToLower(raw), "https://") || strings.HasPrefix(strings.ToLower(raw), "data:") {
		return Local{}, fmt.Errorf("local media reference required (asset:<id> or a local path), got %q", raw)
	}
	assetID := ""
	if strings.HasPrefix(raw, "asset:") {
		assetID = strings.TrimSpace(strings.TrimPrefix(raw, "asset:"))
	} else if strings.HasPrefix(raw, "asset_") && !strings.ContainsAny(raw, `/\`) && len(raw) > len("asset_") {
		if _, err := os.Stat(raw); err != nil {
			assetID = raw
		}
	}
	if assetID != "" {
		store := assets.NewStore(config.Home())
		asset, err := store.Get(assetID)
		if err != nil {
			return Local{}, fmt.Errorf("asset %q not found", assetID)
		}
		p, err := store.BlobPath(assetID)
		if err != nil {
			return Local{}, err
		}
		abs, aerr := pathx.Abs(p)
		if aerr == nil {
			p = abs
		}
		mime := strings.TrimSpace(asset.Mime)
		if mime == "" {
			mime = sniffMime(p, assetID)
		}
		mediaType := asset.MediaType
		if mediaType == "" {
			mediaType = assets.MediaTypeFromMime(mime)
		}
		a := asset
		return Local{Ref: raw, AssetID: assetID, Path: p, Mime: mime, MediaType: mediaType, Size: asset.Size, Asset: &a}, nil
	}
	path := raw
	if abs, err := pathx.Abs(path); err == nil {
		path = abs
	}
	st, err := os.Stat(path)
	if err != nil {
		return Local{}, fmt.Errorf("media file: %w", err)
	}
	if st.IsDir() {
		return Local{}, fmt.Errorf("%s is a directory, want a media file", path)
	}
	mime := sniffMime(path, filepath.Base(path))
	return Local{
		Ref: raw, Path: path, Mime: mime, MediaType: assets.MediaTypeFromMime(mime), Size: st.Size(),
	}, nil
}

func sniffMime(path, name string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	if n < 0 {
		n = 0
	}
	return assets.GuessMime("", head[:n], name)
}
