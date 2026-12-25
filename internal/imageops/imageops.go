// Package imageops implements local image inspection and transforms (resize,
// crop, rotate, convert, thumbnail) for the CLI/MCP image tool.
package imageops

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/pathx"
)

// Info describes an image file.
type Info struct {
	Ref         string `json:"ref"`
	AssetID     string `json:"assetId,omitempty"`
	Path        string `json:"path"`
	Mime        string `json:"mime"`
	Format      string `json:"format"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Bytes       int64  `json:"bytes"`
	MediaType   string `json:"mediaType"`
	Orientation int    `json:"orientation,omitempty"`
}

// Options selects one image transform.
type Options struct {
	// Save stores the result in the asset library. Default writes a scratch
	// file (or OutPath when given) — transforms never enter the library implicitly.
	Save    bool
	OutPath string
	Op      string // info | resize | thumbnail | crop | rotate | convert
	Width   int
	Height  int
	MaxEdge int
	X       int
	Y       int
	W       int
	H       int
	Degrees int
	Format  string // png | jpeg | gif ("" keeps the source format)
	Quality int    // jpeg quality, default 85
}

// Result is a stored transformed image. Info describes the stored output
// asset; Source describes the input image (useful to compare dimensions).
type Result struct {
	Op     string       `json:"op"`
	Info   Info         `json:"info"`
	Source *Info        `json:"source,omitempty"`
	Asset  assets.Asset `json:"asset"`
	Path   string       `json:"path"`
	Width  int          `json:"width"`
	Height int          `json:"height"`
}

// Inspect reports image dimensions/format from a reference.
func Inspect(ref string) (Info, error) {
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return Info{}, err
	}
	raw, rerr := os.ReadFile(local.Path)
	if rerr != nil {
		return Info{}, rerr
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		if looksLikeHEIF(raw, local.Mime) {
			return Info{}, fmt.Errorf("HEIC/HEIF image %s is not supported by local image tools — convert it to JPEG or PNG first", local.Path)
		}
		return Info{}, fmt.Errorf("decode image %s: %w", local.Path, err)
	}
	orientation := 1
	if format == "jpeg" {
		orientation = jpegOrientation(raw)
	}
	w, h := orientedDimensions(cfg.Width, cfg.Height, orientation)
	mime := local.Mime
	if mime == "" || !strings.HasPrefix(mime, "image/") {
		switch format {
		case "jpeg":
			mime = "image/jpeg"
		case "png":
			mime = "image/png"
		case "gif":
			mime = "image/gif"
		}
	}
	return Info{
		Ref: local.Ref, AssetID: local.AssetID, Path: local.Path, Mime: mime, Format: format,
		Width: w, Height: h, Bytes: local.Size, MediaType: "image", Orientation: orientation,
	}, nil
}

// MarshalJSON omits the asset object when the result is a scratch/out file.
func (r Result) MarshalJSON() ([]byte, error) {
	type resultJSON struct {
		Op     string        `json:"op"`
		Info   Info          `json:"info"`
		Source *Info         `json:"source,omitempty"`
		Asset  *assets.Asset `json:"asset,omitempty"`
		Path   string        `json:"path"`
		Width  int           `json:"width"`
		Height int           `json:"height"`
	}
	out := resultJSON{Op: r.Op, Info: r.Info, Source: r.Source, Path: r.Path, Width: r.Width, Height: r.Height}
	if r.Asset.ID != "" {
		a := r.Asset
		out.Asset = &a
	}
	return json.Marshal(out)
}

// Apply runs one image operation. By default the result is a scratch file (or
// Options.OutPath when given); Options.Save stores it in the asset library.
func Apply(ref string, opts Options) (*Result, error) {
	op := strings.ToLower(strings.TrimSpace(opts.Op))
	if op == "" {
		op = "info"
	}
	info, err := Inspect(ref)
	if err != nil {
		return nil, err
	}
	if op == "info" {
		return &Result{Op: op, Info: info, Width: info.Width, Height: info.Height}, nil
	}
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(local.Path)
	if err != nil {
		return nil, err
	}
	src, srcFormat, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		if looksLikeHEIF(raw, local.Mime) {
			return nil, fmt.Errorf("HEIC/HEIF image %s is not supported by local image tools — convert it to JPEG or PNG first", local.Path)
		}
		return nil, fmt.Errorf("decode image: %w", err)
	}
	src = orientImage(src, info.Orientation)
	out := src
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if format == "jpg" {
		format = "jpeg"
	}
	if format == "" {
		format = srcFormat
	}
	switch op {
	case "resize", "thumbnail":
		w, h := opts.Width, opts.Height
		if op == "thumbnail" || opts.MaxEdge > 0 {
			maxEdge := opts.MaxEdge
			if maxEdge <= 0 {
				maxEdge = w
			}
			if maxEdge <= 0 {
				maxEdge = 512
			}
			w, h = fitMaxEdge(info.Width, info.Height, maxEdge)
		} else {
			if w <= 0 && h <= 0 {
				return nil, fmt.Errorf("resize needs width and/or height")
			}
			if w <= 0 {
				w = int(float64(info.Width)*float64(h)/float64(info.Height) + 0.5)
			}
			if h <= 0 {
				h = int(float64(info.Height)*float64(w)/float64(info.Width) + 0.5)
			}
		}
		if w < 1 || h < 1 || w > 16384 || h > 16384 {
			return nil, fmt.Errorf("invalid target size %dx%d", w, h)
		}
		out = resizeBilinear(src, w, h)
	case "crop":
		x, y, w, h := opts.X, opts.Y, opts.W, opts.H
		if w <= 0 {
			w = info.Width - x
		}
		if h <= 0 {
			h = info.Height - y
		}
		if x < 0 || y < 0 || w <= 0 || h <= 0 || x+w > info.Width || y+h > info.Height {
			return nil, fmt.Errorf("crop rectangle %d,%d %dx%d is outside the %dx%d image", x, y, w, h, info.Width, info.Height)
		}
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(dst, dst.Bounds(), src, image.Pt(x+src.Bounds().Min.X, y+src.Bounds().Min.Y), draw.Src)
		out = dst
	case "rotate":
		deg := ((opts.Degrees % 360) + 360) % 360
		switch deg {
		case 0:
		case 90, 180, 270:
			out = rotateImage(src, deg)
		default:
			return nil, fmt.Errorf("rotate needs a multiple of 90 degrees, got %d", opts.Degrees)
		}
	case "convert":
		// format-only change
	default:
		return nil, fmt.Errorf("unknown image op %q (info | resize | thumbnail | crop | rotate | convert)", opts.Op)
	}

	data, mime, err := encodeImage(out, format, opts.Quality)
	if err != nil {
		return nil, err
	}
	bounds := out.Bounds()
	outPath := strings.TrimSpace(opts.OutPath)
	if outPath != "" {
		if abs, aerr := pathx.Abs(outPath); aerr == nil {
			outPath = abs
		}
		if dir := filepath.Dir(outPath); dir != "" && dir != "." {
			if mkerr := os.MkdirAll(dir, 0o755); mkerr != nil {
				return nil, mkerr
			}
		}
	}
	var asset assets.Asset
	blob := ""
	if opts.Save {
		store := assets.NewStore(config.Home())
		a, perr := store.PutBytes(data, mime, assets.Source{Kind: "image", Name: filepath.Base(local.Path)})
		if perr != nil {
			return nil, perr
		}
		asset = a
		blob, _ = store.BlobPath(asset.ID)
		if abs, aerr := pathx.Abs(blob); aerr == nil {
			blob = abs
		}
	}
	if outPath != "" {
		if werr := os.WriteFile(outPath, data, 0o644); werr != nil {
			return nil, werr
		}
	}
	if asset.ID == "" {
		blob = outPath
		if blob == "" {
			dir, derr := config.NewScratchDir("image-" + op)
			if derr != nil {
				return nil, derr
			}
			ext := assets.ExtForMime(mime)
			if ext == "" {
				ext = ".img"
			}
			blob = filepath.Join(dir, "image-"+op+ext)
			if werr := os.WriteFile(blob, data, 0o644); werr != nil {
				return nil, werr
			}
		}
	}
	outRef := blob
	if asset.ID != "" {
		outRef = "asset:" + asset.ID
	}
	outInfo := Info{
		Ref: outRef, AssetID: asset.ID, Path: blob, Mime: mime, Format: format,
		Width: bounds.Dx(), Height: bounds.Dy(), Bytes: int64(len(data)), MediaType: "image",
	}
	return &Result{
		Op: op, Info: outInfo, Source: &info, Asset: asset, Path: blob,
		Width: bounds.Dx(), Height: bounds.Dy(),
	}, nil
}

// looksLikeHEIF detects ISO-BMFF HEIC/HEIF brands from the ftyp box or MIME.
func looksLikeHEIF(data []byte, mime string) bool {
	lower := strings.ToLower(strings.TrimSpace(mime))
	if lower == "image/heic" || lower == "image/heif" || lower == "image/heic-sequence" || lower == "image/heif-sequence" {
		return true
	}
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		brand := strings.ToLower(strings.TrimSpace(string(data[8:12])))
		switch brand {
		case "heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs", "mif1", "msf1", "heif":
			return true
		}
	}
	return false
}

func fitMaxEdge(w, h, maxEdge int) (int, int) {
	if maxEdge <= 0 {
		return w, h
	}
	if w >= h {
		nh := int(float64(h)*float64(maxEdge)/float64(w) + 0.5)
		if nh < 1 {
			nh = 1
		}
		return maxEdge, nh
	}
	nw := int(float64(w)*float64(maxEdge)/float64(h) + 0.5)
	if nw < 1 {
		nw = 1
	}
	return nw, maxEdge
}

func encodeImage(img image.Image, format string, quality int) ([]byte, string, error) {
	var buf bytes.Buffer
	switch format {
	case "png":
		if err := png.Encode(&buf, img); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), "image/png", nil
	case "jpeg":
		if quality <= 0 || quality > 100 {
			quality = 85
		}
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), "image/jpeg", nil
	case "gif":
		if err := gif.Encode(&buf, img, nil); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), "image/gif", nil
	default:
		return nil, "", fmt.Errorf("unsupported output format %q (png | jpeg | gif)", format)
	}
}

func resizeBilinear(src image.Image, w, h int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if sw <= 0 || sh <= 0 || w <= 0 || h <= 0 {
		return dst
	}
	for y := 0; y < h; y++ {
		fy := (float64(y)+0.5)*float64(sh)/float64(h) - 0.5
		y0 := int(fy)
		if y0 < 0 {
			y0 = 0
		}
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		wy := fy - float64(y0)
		if wy < 0 {
			wy = 0
		}
		for x := 0; x < w; x++ {
			fx := (float64(x)+0.5)*float64(sw)/float64(w) - 0.5
			x0 := int(fx)
			if x0 < 0 {
				x0 = 0
			}
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			wx := fx - float64(x0)
			if wx < 0 {
				wx = 0
			}
			r00, g00, b00, a00 := src.At(sb.Min.X+x0, sb.Min.Y+y0).RGBA()
			r10, g10, b10, a10 := src.At(sb.Min.X+x1, sb.Min.Y+y0).RGBA()
			r01, g01, b01, a01 := src.At(sb.Min.X+x0, sb.Min.Y+y1).RGBA()
			r11, g11, b11, a11 := src.At(sb.Min.X+x1, sb.Min.Y+y1).RGBA()
			lerp := func(v00, v10, v01, v11 uint32) uint8 {
				top := float64(v00)*(1-wx) + float64(v10)*wx
				bot := float64(v01)*(1-wx) + float64(v11)*wx
				v := top*(1-wy) + bot*wy
				return uint8(v/257 + 0.5)
			}
			o := dst.PixOffset(x, y)
			dst.Pix[o] = lerp(r00, r10, r01, r11)
			dst.Pix[o+1] = lerp(g00, g10, g01, g11)
			dst.Pix[o+2] = lerp(b00, b10, b01, b11)
			dst.Pix[o+3] = lerp(a00, a10, a01, a11)
		}
	}
	return dst
}

func rotateImage(src image.Image, deg int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	var w, h int
	if deg == 180 {
		w, h = sw, sh
	} else {
		w, h = sh, sw
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			var dx, dy int
			switch deg {
			case 90:
				dx, dy = sh-1-y, x
			case 180:
				dx, dy = sw-1-x, sh-1-y
			case 270:
				dx, dy = y, sw-1-x
			}
			dst.Set(dx, dy, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}
