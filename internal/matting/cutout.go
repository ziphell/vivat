package matting

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/render"
)

// Local model preference order when the caller/config did not pin one.
var localPreference = []string{"birefnet-lite"}

// Options selects how Cutout runs.
type Options struct {
	// Engine is auto | local | online ("" uses cfg.Cutout.Engine, default auto).
	Engine string
	// LocalModel names an installed local model (birefnet-lite, the 45.7 MB mix model).
	LocalModel string
	// Provider / Model optionally pin the online cutout provider.
	Provider string
	Model    string
	// Timeout bounds one cutout run (default 5m).
	Timeout time.Duration
	// Contour draws a solid outline around the subject's alpha silhouette
	// (local engine): ContourColor defaults to #FFFFFF and ContourSize to 10px.
	Contour      bool
	ContourColor string
	ContourSize  int
	// CropBackground trims fully transparent margins to the alpha bounding box.
	CropBackground bool
	// Save stores the cutout PNG in the asset library. Default writes a scratch
	// file (or OutPath when given) — cutout does not enter the library implicitly.
	Save    bool
	OutPath string
}

// MarshalJSON omits the asset object when the cutout is a scratch/out file.
func (r Result) MarshalJSON() ([]byte, error) {
	type resultJSON struct {
		Engine      string        `json:"engine"`
		Model       string        `json:"model,omitempty"`
		Provider    string        `json:"provider,omitempty"`
		Kind        string        `json:"kind,omitempty"`
		Asset       *assets.Asset `json:"asset,omitempty"`
		Path        string        `json:"path"`
		Mime        string        `json:"mime"`
		Width       int           `json:"width"`
		Height      int           `json:"height"`
		Bytes       int64         `json:"bytes"`
		InputWidth  int           `json:"inputWidth,omitempty"`
		InputHeight int           `json:"inputHeight,omitempty"`
		InferMs     int           `json:"inferMs,omitempty"`
		SessionMs   int           `json:"sessionMs,omitempty"`
		LoadMs      int           `json:"loadMs,omitempty"`
		TotalMs     int           `json:"totalMs,omitempty"`
		QueuedMs    int           `json:"queuedMs,omitempty"`
	}
	out := resultJSON{
		Engine: r.Engine, Model: r.Model, Provider: r.Provider, Kind: r.Kind, Path: r.Path,
		Mime: r.Mime, Width: r.Width, Height: r.Height, Bytes: r.Bytes,
		InputWidth: r.InputWidth, InputHeight: r.InputHeight,
		InferMs: r.InferMs, SessionMs: r.SessionMs, LoadMs: r.LoadMs, TotalMs: r.TotalMs, QueuedMs: r.QueuedMs,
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

// Result is one finished cutout (library asset when Save is set, otherwise a
// scratch/out PNG file).
type Result struct {
	Engine      string       `json:"engine"` // local | online
	Model       string       `json:"model,omitempty"`
	Provider    string       `json:"provider,omitempty"`
	Kind        string       `json:"kind,omitempty"` // local profile: birefnet
	Asset       assets.Asset `json:"asset"`
	Path        string       `json:"path"`
	Mime        string       `json:"mime"`
	Width       int          `json:"width"`
	Height      int          `json:"height"`
	Bytes       int64        `json:"bytes"`
	InputWidth  int          `json:"inputWidth,omitempty"`
	InputHeight int          `json:"inputHeight,omitempty"`
	InferMs     int          `json:"inferMs,omitempty"`
	SessionMs   int          `json:"sessionMs,omitempty"`
	LoadMs      int          `json:"loadMs,omitempty"`
	TotalMs     int          `json:"totalMs,omitempty"`
	QueuedMs    int          `json:"queuedMs,omitempty"`
}

// EffectiveEngine normalizes the engine choice from options and config.
func EffectiveEngine(cfg *config.Config, opts Options) string {
	engine := strings.ToLower(strings.TrimSpace(opts.Engine))
	if engine == "" && cfg != nil && cfg.Cutout != nil {
		engine = strings.ToLower(strings.TrimSpace(cfg.Cutout.Engine))
	}
	if engine == "" {
		engine = "auto"
	}
	return engine
}

// SelectLocalModel picks the local model to run: explicit option/config model
// (must be installed), otherwise the first installed model in preference order.
func SelectLocalModel(cfg *config.Config, explicit, home string) (ModelSpec, error) {
	modelID := strings.ToLower(strings.TrimSpace(explicit))
	if modelID == "" && cfg != nil && cfg.Cutout != nil {
		modelID = strings.ToLower(strings.TrimSpace(cfg.Cutout.LocalModel))
	}
	if modelID != "" {
		spec, ok := LookupModel(modelID)
		if !ok {
			return ModelSpec{}, fmt.Errorf("unknown local cutout model %q (available: %s)", modelID, ModelIDs())
		}
		if !ModelInstalled(home, spec.ID) {
			return ModelSpec{}, fmt.Errorf("local cutout model %q is not installed — run `vivat cutout install %s`", spec.ID, spec.ID)
		}
		return spec, nil
	}
	for _, id := range localPreference {
		if ModelInstalled(home, id) {
			if spec, ok := LookupModel(id); ok {
				return spec, nil
			}
		}
	}
	return ModelSpec{}, fmt.Errorf("no local cutout model installed — run `vivat cutout install` (or `vivat cutout install birefnet-lite`) to download BiRefNet-lite 512 mix (45.7 MB)")
}

// HasLocalModel reports whether any preferred local model is installed.
func HasLocalModel(cfg *config.Config, home string) bool {
	_, err := SelectLocalModel(cfg, "", home)
	return err == nil
}

// UsesLocal reports whether Cutout would take the local-model path with these
// options/config: explicit local engine, or auto with a local model installed
// (or an explicit local model that is missing, which is an error rather than
// an online fallback).
func UsesLocal(cfg *config.Config, opts Options) bool {
	switch EffectiveEngine(cfg, opts) {
	case "local":
		return true
	case "auto":
		if _, err := SelectLocalModel(cfg, opts.LocalModel, config.Home()); err == nil {
			return true
		}
		if strings.TrimSpace(opts.LocalModel) != "" || (cfg != nil && cfg.Cutout != nil && strings.TrimSpace(cfg.Cutout.LocalModel) != "") {
			return true
		}
	}
	return false
}

// Cutout removes the background of ref according to the configured engine:
// auto (local model when installed, otherwise online), local, or online.
func Cutout(ctx context.Context, host *render.Host, cfg *config.Config, ref string, opts Options) (*Result, error) {
	if cfg == nil {
		cfg = &config.Config{}
	}
	engine := EffectiveEngine(cfg, opts)
	localOnlyEffects := opts.Contour || opts.CropBackground
	switch engine {
	case "local":
		return CutoutLocal(ctx, host, cfg, ref, opts)
	case "online":
		if localOnlyEffects {
			return nil, errCutoutEffectsNeedLocal
		}
		return CutoutOnline(ctx, cfg, ref, opts)
	case "auto":
		if _, err := SelectLocalModel(cfg, opts.LocalModel, config.Home()); err == nil {
			return CutoutLocal(ctx, host, cfg, ref, opts)
		} else if opts.LocalModel != "" || (cfg.Cutout != nil && cfg.Cutout.LocalModel != "") {
			// An explicitly requested local model is missing: say so rather than
			// silently falling back to a paid online provider.
			return nil, err
		}
		if localOnlyEffects {
			return nil, fmt.Errorf("no local cutout model installed (run `vivat cutout install`): %w", errCutoutEffectsNeedLocal)
		}
		res, oerr := CutoutOnline(ctx, cfg, ref, opts)
		if oerr != nil {
			return nil, fmt.Errorf("no local cutout model installed (run `vivat cutout install`) and online cutout failed: %w", oerr)
		}
		return res, nil
	default:
		return nil, fmt.Errorf("unknown cutout engine %q (use auto | local | online)", engine)
	}
}

var errCutoutEffectsNeedLocal = errors.New("contour/crop-background are only supported by the local cutout engine")

// CutoutOnline runs the configured online provider that serves action "cutout"
// (or the explicitly pinned provider/model).
func CutoutOnline(ctx context.Context, cfg *config.Config, ref string, opts Options) (*Result, error) {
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

type localPageResult struct {
	png   []byte
	infer int
	sess  int
	load  int
	total int
}

// CutoutLocal runs the installed local model inside the render host browser
// (onnxruntime-web WASM, no GPU, no network) and stores the transparent PNG
// as a local asset.
func CutoutLocal(ctx context.Context, host *render.Host, cfg *config.Config, ref string, opts Options) (*Result, error) {
	if host == nil {
		return nil, errors.New("local cutout needs the system Chromium render host (run `vivat browser install` or set VIVAT_BROWSER_BIN)")
	}
	home := config.Home()
	spec, err := SelectLocalModel(cfg, opts.LocalModel, home)
	if err != nil {
		return nil, err
	}
	if !RuntimeInstalled(home) {
		return nil, fmt.Errorf("local cutout runtime is missing — run `vivat cutout install %s`", spec.ID)
	}
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return nil, err
	}
	input, err := os.ReadFile(local.Path)
	if err != nil {
		return nil, err
	}
	if len(input) == 0 {
		return nil, fmt.Errorf("input image %s is empty", local.Path)
	}
	inW, inH, _ := decodeDimensions(input)
	fx, err := normalizeCutoutEffects(opts)
	if err != nil {
		return nil, err
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// A local cutout page holds ~2 GB while the model runs: serialize local
	// cutouts (FIFO in-process, plus a lock file across processes) and let
	// queued callers drop out on cancellation/timeout.
	release, queued, _, qerr := acquireLocalCutout(rctx, home)
	if qerr != nil {
		if errors.Is(rctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("local cutout timed out after %s while waiting in the cutout queue (model %s)", timeout, spec.ID)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("local cutout queue: %w", qerr)
	}
	defer release()

	modelPath := filepath.Join(Dir(home), spec.File)
	rtDir := RuntimeDir(home)
	allowedRuntime := make(map[string]bool, len(RuntimeFiles))
	for _, rf := range RuntimeFiles {
		allowedRuntime[rf.Name] = true
	}

	results := make(chan localPageResult, 1)
	pageErrs := make(chan string, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
		w.Header().Set("Cache-Control", "no-store")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(indexHTML)
		case r.Method == http.MethodGet && r.URL.Path == "/app.js":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = w.Write(appJS)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/ort/"):
			name := strings.TrimPrefix(r.URL.Path, "/ort/")
			if !allowedRuntime[name] {
				http.NotFound(w, r)
				return
			}
			http.ServeFile(w, r, filepath.Join(rtDir, name))
		case r.Method == http.MethodGet && r.URL.Path == "/model":
			w.Header().Set("Content-Type", "application/octet-stream")
			http.ServeFile(w, r, modelPath)
		case r.Method == http.MethodGet && r.URL.Path == "/input":
			ct := strings.TrimSpace(local.Mime)
			if ct == "" {
				ct = mime.TypeByExtension(strings.ToLower(filepath.Ext(local.Path)))
			}
			if ct == "" {
				ct = http.DetectContentType(input)
			}
			w.Header().Set("Content-Type", ct)
			_, _ = w.Write(input)
		case r.Method == http.MethodPost && r.URL.Path == "/result":
			body, rerr := io.ReadAll(io.LimitReader(r.Body, 512<<20))
			if rerr != nil {
				http.Error(w, rerr.Error(), http.StatusBadRequest)
				return
			}
			q := r.URL.Query()
			atoiSafe := func(key string) int {
				v, _ := strconv.Atoi(q.Get(key))
				return v
			}
			results <- localPageResult{png: body, infer: atoiSafe("infer"), sess: atoiSafe("session"), load: atoiSafe("load"), total: atoiSafe("total")}
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/error":
			body, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
			select {
			case pageErrs <- strings.TrimSpace(string(body)):
			default:
			}
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	srv := &http.Server{Handler: handler}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	sess, err := host.Session(rctx)
	if err != nil {
		return nil, err
	}
	page, err := sess.NewPage(rctx)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	pageURL := "http://" + ln.Addr().String() + "/?kind=" + url.QueryEscape(spec.Kind)
	if err := page.Navigate(rctx, pageURL); err != nil {
		return nil, err
	}
	if err := page.WaitReady(rctx); err != nil {
		return nil, err
	}

	var pageRes localPageResult
	select {
	case pageRes = <-results:
	case msg := <-pageErrs:
		return nil, fmt.Errorf("local cutout page failed: %s", msg)
	case <-rctx.Done():
		if errors.Is(rctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("local cutout timed out after %s (model %s)", timeout, spec.ID)
		}
		return nil, rctx.Err()
	}
	if len(pageRes.png) == 0 {
		return nil, errors.New("local cutout produced an empty image")
	}
	outPNG := pageRes.png
	if fx.active() {
		outPNG, err = fx.apply(outPNG)
		if err != nil {
			return nil, err
		}
	}
	outW, outH, err := decodeDimensions(outPNG)
	if err != nil {
		return nil, fmt.Errorf("local cutout returned an invalid PNG: %w", err)
	}

	asset, path, err := storeCutout(outPNG, "image/png", opts, assets.Source{
		Kind: "cutout", Provider: "local", Protocol: "local-matting", Model: spec.ID, Name: "cutout.png",
	})
	if err != nil {
		return nil, err
	}
	return &Result{
		Engine: "local", Model: spec.ID, Kind: spec.Kind,
		Asset: asset, Path: path, Mime: "image/png",
		Width: outW, Height: outH, Bytes: int64(len(outPNG)),
		InputWidth: inW, InputHeight: inH,
		InferMs: pageRes.infer, SessionMs: pageRes.sess, LoadMs: pageRes.load, TotalMs: pageRes.total,
		QueuedMs: int(queued / time.Millisecond),
	}, nil
}

func decodeDimensions(data []byte) (int, int, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}
