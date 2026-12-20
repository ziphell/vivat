package gen

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

// ExportedFile describes one asset copied out of the library into a directory.
type ExportedFile struct {
	Asset string `json:"asset"`
	Path  string `json:"path"`
	Bytes int    `json:"bytes"`
	Mime  string `json:"mime,omitempty"`
}

// ExportAssets copies every asset's bytes into dir as "<asset_id><ext>" (the
// extension comes from the asset MIME; unknown types use ".bin"). The asset
// library stays the authority: these files are a convenience copy for
// downstream tools that want a plain directory of outputs. The directory is
// created when missing; existing files with the same asset id are overwritten
// with the same content.
func ExportAssets(dir string, list []assets.Asset) ([]ExportedFile, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, fmt.Errorf("export directory is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	store := assets.NewStore(config.Home())
	out := make([]ExportedFile, 0, len(list))
	for _, asset := range list {
		data, err := store.Read(asset.ID)
		if err != nil {
			return out, err
		}
		ext := assets.ExtForMime(asset.Mime)
		if ext == "" {
			ext = ".bin"
		}
		path := filepath.Join(dir, asset.ID+ext)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return out, err
		}
		out = append(out, ExportedFile{Asset: asset.ID, Path: path, Bytes: len(data), Mime: asset.Mime})
	}
	return out, nil
}
