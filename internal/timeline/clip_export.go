package timeline

import (
	"context"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

// ClipExportOptions describes a single-clip render: one media source placed at
// 0 on a one-track document. It is the shared primitive behind atomic media
// operations (video trim/compress/crop and audio extraction).
type ClipExportOptions struct {
	Src               string
	TrackKind         string // "video" (default) or "audio"
	In                float64
	For               float64
	Crop              map[string]any
	CanvasWidth       int
	CanvasHeight      int
	FPS               float64
	Container         string // mp4 (default) | webm | mp3
	Settings          ExportSettings
	AudioOnly         bool
	Timeout           time.Duration
	DocumentPath      string // base path/dir for relative resolution; defaults to the resolved source
	AllowFontFallback bool
}

// BuildClipExport turns ClipExportOptions into ExportOptions with an in-memory
// one-clip document. Callers that render through another host (e.g. the warm
// render daemon) can pass the result straight to timeline.Export.
func BuildClipExport(opts ClipExportOptions) ExportOptions {
	kind := opts.TrackKind
	if kind == "" {
		kind = "video"
	}
	docW, docH := opts.CanvasWidth, opts.CanvasHeight
	if docW <= 0 {
		docW = 1280
	}
	if docH <= 0 {
		docH = 720
	}
	fps := opts.FPS
	if fps <= 0 {
		fps = 30
	}
	doc := &Document{
		Width: docW, Height: docH, FPS: fps, Revision: 1,
		Tracks: []Track{{
			ID: "media", Kind: kind,
			Clips: []Clip{{ID: "source", Src: opts.Src, At: 0, In: opts.In, For: opts.For, Crop: opts.Crop}},
		}},
	}
	documentPath := opts.DocumentPath
	if documentPath == "" && opts.Src != "" {
		documentPath = ResolveSrc("", opts.Src)
	}
	return ExportOptions{
		Doc: doc, DocumentPath: documentPath, Container: opts.Container, Settings: opts.Settings,
		AudioOnly: opts.AudioOnly, Timeout: opts.Timeout, AllowFontFallback: opts.AllowFontFallback,
	}
}

// ExportClip builds a temporary in-memory one-clip document and renders it
// through Export. The source can be an absolute path, asset:<id>, or relative
// to ResolveSource("", Src).
func ExportClip(ctx context.Context, host *render.Host, opts ClipExportOptions) (*ExportResult, error) {
	return Export(ctx, host, BuildClipExport(opts))
}
