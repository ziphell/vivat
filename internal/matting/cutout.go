// Package matting provides the dedicated online background-removal (cutout)
// command: it resolves a configured processing provider that serves the
// "cutout" action (for example the vivat Toolkit cutout provider) and stores
// the transparent result as a scratch file, an explicit output file, or a
// library asset.
package matting

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// Options selects the online cutout target and output destination.
type Options struct {
	// Provider / Model optionally pin the online cutout provider.
	Provider string
	Model    string
	// Timeout bounds one cutout run (default 5m).
	Timeout time.Duration
	// Save stores the cutout PNG in the asset library. Default writes a scratch
	// file (or OutPath when given) — cutout does not enter the library implicitly.
	Save    bool
	OutPath string
}

// Result is one finished cutout (library asset when Save is set, otherwise a
// scratch/out PNG file).
type Result struct {
	Engine   string       `json:"engine"` // online
	Model    string       `json:"model,omitempty"`
	Provider string       `json:"provider,omitempty"`
	Asset    assets.Asset `json:"asset"`
	Path     string       `json:"path"`
	Mime     string       `json:"mime"`
	Width    int          `json:"width"`
	Height   int          `json:"height"`
	Bytes    int64        `json:"bytes"`
}

// MarshalJSON omits the asset object when the cutout is a scratch/out file.
func (r Result) MarshalJSON() ([]byte, error) {
	type resultJSON struct {
		Engine   string        `json:"engine"`
		Model    string        `json:"model,omitempty"`
		Provider string        `json:"provider,omitempty"`
		Asset    *assets.Asset `json:"asset,omitempty"`
		Path     string        `json:"path"`
		Mime     string        `json:"mime"`
		Width    int           `json:"width"`
		Height   int           `json:"height"`
		Bytes    int64         `json:"bytes"`
	}
	out := resultJSON{
		Engine: r.Engine, Model: r.Model, Provider: r.Provider, Path: r.Path,
		Mime: r.Mime, Width: r.Width, Height: r.Height, Bytes: r.Bytes,
	}
	if r.Asset.ID != "" {
		a := r.Asset
		out.Asset = &a
	}
	return json.Marshal(out)
}

// storeCutout applies the destination rule: Save stores a library asset (and
// copies to OutPath when set); otherwise OutPath (if given) or a scratch file
// is the destination and Asset stays empty.
func storeCutout(data []byte, mime string, opts Options, src assets.Source) (assets.Asset, string, error) {
	outPath := strings.TrimSpace(opts.OutPath)
	if outPath != "" {
		if abs, aerr := pathx.Abs(outPath); aerr == nil {
			outPath = abs
		}
		if dir := filepath.Dir(outPath); dir != "" && dir != "." {
			if mkerr := os.MkdirAll(dir, 0o755); mkerr != nil {
				return assets.Asset{}, "", mkerr
			}
		}
	}
	if opts.Save {
		store := assets.NewStore(config.Home())
		asset, err := store.PutBytes(data, mime, src)
		if err != nil {
			return assets.Asset{}, "", err
		}
		blob, _ := store.BlobPath(asset.ID)
		if abs, aerr := pathx.Abs(blob); aerr == nil {
			blob = abs
		}
		if outPath != "" {
			if werr := os.WriteFile(outPath, data, 0o644); werr != nil {
				return assets.Asset{}, "", werr
			}
		}
		return asset, blob, nil
	}
	if outPath != "" {
		if werr := os.WriteFile(outPath, data, 0o644); werr != nil {
			return assets.Asset{}, "", werr
		}
		return assets.Asset{}, outPath, nil
	}
	dir, derr := config.NewScratchDir("cutout")
	if derr != nil {
		return assets.Asset{}, "", derr
	}
	ext := assets.ExtForMime(mime)
	if ext == "" {
		ext = ".png"
	}
	dest := filepath.Join(dir, "cutout"+ext)
	if werr := os.WriteFile(dest, data, 0o644); werr != nil {
		return assets.Asset{}, "", werr
	}
	return assets.Asset{}, dest, nil
}

// Cutout removes the background of ref using the configured online provider
// that serves action "cutout" (or the explicitly pinned provider/model).
func Cutout(ctx context.Context, cfg *config.Config, ref string, opts Options) (*Result, error) {
	if cfg == nil {
		cfg = &config.Config{}
	}
	providerID := strings.TrimSpace(opts.Provider)
	modelID := strings.TrimSpace(opts.Model)
	if providerID == "" && modelID == "" && cfg.Cutout != nil {
		providerID = strings.TrimSpace(cfg.Cutout.Provider)
		modelID = strings.TrimSpace(cfg.Cutout.Model)
	}
	var err error
	switch {
	case providerID == "" && modelID == "":
		providerID, modelID, err = gen.ResolveAction(cfg, protocol.CapabilityImage, "cutout")
	case providerID == "":
		providerID, modelID, err = gen.ResolveTarget(cfg, protocol.CapabilityImage, "", modelID)
	default:
		providerID, modelID, err = gen.ResolveTarget(cfg, protocol.CapabilityImage, providerID, modelID)
	}
	if err != nil {
		return nil, err
	}
	refs, err := gen.ResolveMediaRefs([]string{ref}, "image")
	if err != nil {
		return nil, err
	}
	// The provider result is fetched into a scratch directory (never the asset
	// library); storeCutout decides the final destination (Save/OutPath/scratch).
	tmpDir, derr := config.NewScratchDir("cutout-online")
	if derr != nil {
		return nil, derr
	}
	out, err := gen.Run(ctx, cfg, gen.Request{
		Capability: protocol.CapabilityImage,
		ProviderID: providerID,
		Model:      modelID,
		Images:     refs,
		Timeout:    opts.Timeout,
		NoAssets:   true,
		OutputDir:  tmpDir,
	})
	if err != nil {
		return nil, err
	}
	if len(out.Files) == 0 {
		return nil, errors.New("online cutout returned no image output")
	}
	data, rerr := os.ReadFile(out.Files[0])
	if rerr != nil {
		return nil, rerr
	}
	mime := "image/png"
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	if guessed := assets.GuessMime("", head, out.Files[0]); strings.HasPrefix(guessed, "image/") {
		mime = guessed
	}
	asset, path, serr := storeCutout(data, mime, opts, assets.Source{Kind: "cutout", Provider: providerID, Model: modelID, Name: "cutout.png"})
	if serr != nil {
		return nil, serr
	}
	res := &Result{Engine: "online", Provider: providerID, Model: modelID, Asset: asset, Path: path, Mime: mime, Bytes: int64(len(data))}
	if w, h, derr := decodeDimensions(data); derr == nil {
		res.Width, res.Height = w, h
	}
	return res, nil
}

func decodeDimensions(data []byte) (int, int, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}
