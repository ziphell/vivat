package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/vindex"
)

const embedUsage = `usage:
  vivat embed install [embeddinggemma-2-q4] [--json]   Download the built-in local embedding model (EmbeddingGemma 2 q4 text+vision, ~301 MiB) and the onnxruntime-web WebGPU runtime (~27 MiB) into $VIVAT_HOME/models/embed
                                                       Sources: huggingface.co → hf-mirror.com → aifasthub.com → dl.vivat-ai.com (last); runtime from jsDelivr → dl.vivat-ai.com
  vivat embed status [--json]                          Show the local embedding model and runtime install state
  vivat embed remove [embeddinggemma-2-q4] [--json]    Remove the installed local embedding model
  vivat embed query <text...> [--dim N] [--json]       Embed search-query text(s) (query prefix)
  vivat embed text <text...> [--dim N] [--json]        Embed corpus/document text(s) (document prefix)
  vivat embed image <ref...> [--dim N] [--json]        Embed image reference(s) (path or asset:<id>)
  vivat embed index [--force] [--kinds image,frame,prompt,text,transcript] [--videos] [--video <asset|name>]... [--video-sampling timeline|changes|auto] [--video-frames N] [--dim N] [--json]
                                                       Build/sync the semantic asset index ($VIVAT_HOME/vectors/assets.idx): embeds new images, prompts, text assets, transcription segments and video frames (incremental; --force re-embeds all); --videos samples frames from video assets lacking frame records into a scratch dir (never added to the asset library) as frame records carrying the video asset + timestamp (default 1 fps + tail frame, capped at 12 frames per video; --video-frames N sets a fixed count); --video limits/forces sampling to those videos (implies --videos); --video-sampling changes picks motion-only frames
  vivat embed search <query...> | --image <ref> [--limit N] [--kind image|frame|prompt|text|transcript|all] [--min-score 0-1] [--hybrid] [--json]
                                                       Semantic asset search over the index (same as vivat asset search); --image searches by a reference image (以图搜图); --min-score drops weak hits; --hybrid fuses keyword search with vector hits
  vivat embed help

The embedding model needs WebGPU in the render host (the q4 ONNX graph cannot run on the WASM EP).
The index is never built automatically: installing the model, uploading assets or generating never
indexes — the user/agent starts embedding explicitly with 'vivat embed index', MCP vivat_asset
action=index, POST /api/embed/index, or the WebUI "建立嵌入索引" button.
Opt in to server-side auto-index after uploads with: vivat config set embed.autoIndex true (default off).
Audio encoder is NOT part of this model (backup repo: ziphell/embeddinggemma-2-onnx-q4-audio).`

func cmdEmbed(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, embedUsage)
		return ExitUsage
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "install", "add":
		return embedInstall(e, args[1:])
	case "status", "models", "list", "ls":
		return embedStatus(e, args[1:])
	case "remove", "rm":
		return embedRemove(e, args[1:])
	case "query", "text", "doc", "docs":
		return embedTextCmd(e, args[1:], strings.HasPrefix(strings.ToLower(strings.TrimSpace(args[0])), "q"))
	case "image", "img":
		return embedImageCmd(e, args[1:])
	case "index", "sync":
		return embedIndexCmd(e, args[1:])
	case "search", "find":
		return cmdAssetSearch(e, args[1:])
	case "help", "-h", "--help":
		fmt.Fprintln(e.out, embedUsage)
		return ExitOK
	default:
		fmt.Fprintln(e.err, embedUsage)
		return ExitUsage
	}
}

func embedInstall(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) > 1 {
		fmt.Fprintln(e.err, embedUsage)
		return ExitUsage
	}
	modelID := embed.DefaultModel
	if len(rest) == 1 {
		modelID = strings.TrimSpace(rest[0])
	}
	home := config.Home()
	lastLine := ""
	progress := func(label string, done, total int64) {
		if asJSON {
			return
		}
		line := fmt.Sprintf("downloading %s", label)
		if total > 0 {
			line = fmt.Sprintf("downloading %s  %d/%d MiB (%d%%)", label, done>>20, total>>20, done*100/total)
		}
		if line != lastLine {
			fmt.Fprintf(e.out, "\r%s", line)
			lastLine = line
		}
	}
	spec, ierr := embed.InstallModel(context.Background(), home, modelID, progress)
	if !asJSON && lastLine != "" {
		fmt.Fprintln(e.out)
	}
	if ierr != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-embed-install@1", map[string]any{"ok": false, "error": ierr.Error()})
		} else {
			fmt.Fprintln(e.err, ierr)
		}
		return ExitError
	}
	dir := embed.ModelDir(home, spec.ID)
	if asJSON {
		files := make([]map[string]any, 0, len(spec.Files))
		for _, f := range spec.Files {
			files = append(files, map[string]any{"name": f.Name, "bytes": f.Bytes, "sha256": f.SHA256})
		}
		st := embed.NativeStatus()
		payload := map[string]any{
			"ok": true, "model": spec.ID, "path": dir, "bytes": spec.TotalBytes, "files": files,
			"license": spec.License, "dimNative": spec.DimNative, "dimDefault": spec.DimDefault, "maxTokens": spec.MaxTokens,
			"backend": st,
		}
		if st.Backend != "native" {
			payload["runtimeDir"] = embed.RuntimeDir(home)
			payload["runtimeVersion"] = embed.RuntimeVersion
		}
		_ = writeJSON(e.out, "vivat.cli-embed-install@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "installed local embedding model %s (%d MiB, %s) at %s\n", spec.ID, spec.TotalBytes>>20, spec.License, dir)
	fmt.Fprintf(e.out, "dims: %d native / %d default (MRL); context: %d tokens\n", spec.DimNative, spec.DimDefault, spec.MaxTokens)
	if st := embed.NativeStatus(); st.Backend == "native" {
		fmt.Fprintf(e.out, "runtime: native ONNX Runtime %s at %s (onnxruntime-web not needed)\n", st.ORT, st.LibPath)
	} else {
		fmt.Fprintf(e.out, "runtime: onnxruntime-web %s WebGPU at %s\n", embed.RuntimeVersion, embed.RuntimeDir(home))
	}
	fmt.Fprintln(e.out, "indexing is off by default — installing the model does not index anything; run `vivat embed index` (or MCP vivat_asset action=index / POST /api/embed/index) when you want semantic search; opt in to automatic syncs after HTTP uploads, CLI gen outputs and asset add with `vivat config set embed.autoIndex true`")
	return ExitOK
}

func embedStatus(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	home := config.Home()
	models := embed.Status(home)
	runtimeOK := embed.RuntimeInstalled(home)
	autoIndex := false
	if cfg, cerr := config.Load(); cerr == nil {
		autoIndex = cfg.Embed.AutoIndex
	}
	native := embed.NativeStatus()
	backendReady := runtimeOK || native.Backend == "native"
	if asJSON {
		idx, _ := vindex.Inspect(home)
		_ = writeJSON(e.out, "vivat.cli-embed-status@1", map[string]any{
			"models": models, "dir": embed.Dir(home), "runtimeInstalled": runtimeOK, "runtimeRequired": native.Backend != "native", "runtimeDir": embed.RuntimeDir(home),
			"backend": native,
			"default": embed.DefaultModel, "available": embed.ModelInstalled(home, embed.DefaultModel) && backendReady, "index": idx,
			"autoIndex": autoIndex,
		})
		return ExitOK
	}
	idx, _ := vindex.Inspect(home)
	if native.Backend == "native" {
		fmt.Fprintf(e.out, "local embedding models (%s)  runtime=native\n", embed.Dir(home))
	} else {
		fmt.Fprintf(e.out, "local embedding models (%s)  runtime=%v\n", embed.Dir(home), runtimeOK)
	}
	switch native.Backend {
	case "native":
		ep := native.Provider
		if ep == "" {
			ep = "CPUExecutionProvider"
		}
		dev := ""
		if native.Device != "" {
			dev = " device=" + native.Device
		}
		fmt.Fprintf(e.out, "backend: native ONNX Runtime %s (%s%s, %d threads) lib=%s\n", native.ORT, ep, dev, native.Threads, native.LibPath)
		if native.Fallback && native.Reason != "" {
			fmt.Fprintf(e.out, "         %s\n", native.Reason)
		}
	default:
		fmt.Fprintf(e.out, "backend: browser (onnxruntime-web WebGPU) — %s\n", native.Reason)
	}
	for _, m := range models {
		state := "not installed"
		if m.Installed {
			state = "installed"
		} else if len(embed.MissingFiles(home, m.ID)) < len(m.Files) {
			state = "incomplete"
		}
		fmt.Fprintf(e.out, "  %-24s %-13s %6d MiB  dim=%d/%d  license=%s\n", m.ID, state, m.Size>>20, m.DimNative, m.DimDefault, m.License)
		fmt.Fprintf(e.out, "                           %s\n", m.Description)
		if !m.Installed {
			fmt.Fprintf(e.out, "                           missing: %s — run `vivat embed install`\n", strings.Join(embed.MissingFiles(home, m.ID), ", "))
		}
	}
	if autoIndex {
		fmt.Fprintln(e.out, "auto-index: on (embed.autoIndex=true — HTTP uploads, CLI gen outputs and asset add start an index sync)")
	} else {
		fmt.Fprintln(e.out, "auto-index: off (explicit only — `vivat embed index`; opt in with `vivat config set embed.autoIndex true`)")
	}
	if idx.Exists {
		extra := ""
		if idx.Pending > 0 {
			extra += fmt.Sprintf(", pending %d", idx.Pending)
		}
		if idx.Orphaned > 0 {
			extra += fmt.Sprintf(", orphaned %d", idx.Orphaned)
		}
		fmt.Fprintf(e.out, "asset index: %d records (dim %d, model %s%s) at %s\n", idx.Records, idx.Dim, idx.Model, extra, idx.Path)
	} else {
		if idx.Pending > 0 {
			fmt.Fprintf(e.out, "asset index: not built — %d item(s) waiting; run `vivat embed index`\n", idx.Pending)
		} else {
			fmt.Fprintf(e.out, "asset index: not built — run `vivat embed index`\n")
		}
	}
	return ExitOK
}

func embedRemove(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) > 1 {
		fmt.Fprintln(e.err, "usage: vivat embed remove [embeddinggemma-2-q4] [--json]")
		return ExitUsage
	}
	modelID := embed.DefaultModel
	if len(rest) == 1 {
		modelID = strings.TrimSpace(rest[0])
	}
	home := config.Home()
	if err := embed.RemoveModel(home, modelID); err != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-embed-remove@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	indexPath := vindex.IndexPath(home)
	indexKept := false
	if _, sterr := os.Stat(indexPath); sterr == nil {
		indexKept = true
	}
	if asJSON {
		payload := map[string]any{"ok": true, "removed": modelID, "indexKept": indexPath}
		if indexKept {
			payload["note"] = "the existing vector index was left in place but needs the model to search — reinstall the model, or rebuild with `vivat embed index --force` after reinstalling"
		}
		_ = writeJSON(e.out, "vivat.cli-embed-remove@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed local embedding model %s\n", modelID)
	if indexKept {
		fmt.Fprintf(e.out, "note: existing vector index left at %s — semantic search needs the model; reinstall it or rebuild with `vivat embed index --force`\n", indexPath)
	}
	return ExitOK
}

func embedTextCmd(e *env, args []string, asQuery bool) int {
	fs := newFlagSet("embed text")
	dim := fs.Int("dim", 0, "MRL truncation dim: 768|512|256|128 (default 256)")
	timeout := fs.Duration("timeout", 0, "timeout for one embedding run (default 5m)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil || len(rest) == 0 {
		fmt.Fprintln(e.err, "usage: vivat embed query|text <text...> [--dim N] [--timeout 5m] [--json]")
		return ExitUsage
	}
	texts := make([]string, len(rest))
	for i, s := range rest {
		if asQuery {
			texts[i] = embed.QueryText(s)
		} else {
			texts[i] = embed.DocText("", s)
		}
	}
	return runEmbedCLI(e, embed.Job{Texts: texts}, embed.Options{Dim: *dim, Timeout: *timeout}, *asJSON)
}

func embedImageCmd(e *env, args []string) int {
	fs := newFlagSet("embed image")
	dim := fs.Int("dim", 0, "MRL truncation dim: 768|512|256|128 (default 256)")
	timeout := fs.Duration("timeout", 0, "timeout for one embedding run (default 5m)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil || len(rest) == 0 {
		fmt.Fprintln(e.err, "usage: vivat embed image <ref...> [--dim N] [--timeout 5m] [--json]")
		return ExitUsage
	}
	return runEmbedCLI(e, embed.Job{Images: rest}, embed.Options{Dim: *dim, Timeout: *timeout}, *asJSON)
}

// runEmbedCLI runs one local embedding job: through the warm render daemon
// when available, otherwise in-process through a throwaway render host.
func runEmbedCLI(e *env, job embed.Job, opts embed.Options, asJSON bool) int {
	ctx := context.Background()
	var res *embed.Result
	var err error
	// Native ONNX Runtime engine first (no Chromium needed); otherwise the
	// warm render daemon, otherwise a throwaway render host.
	if out, handled, derr := embed.TryNative(ctx, job, opts); handled {
		res, err = out, derr
	} else if out, handled, derr := renderhost.TryEmbed(ctx, job, opts); handled {
		res, err = out, derr
	} else {
		var host *render.Host
		host, err = render.New()
		if err == nil {
			res, err = embed.RunLocal(ctx, host, job, opts)
			host.Close()
		}
	}
	if err != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-embed@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-embed@1", map[string]any{
			"ok": true, "engine": res.Engine, "model": res.Model, "dim": res.Dim, "count": len(res.Vectors),
			"vectors": res.Vectors, "timings": res.Timings, "queuedMs": res.QueuedMs,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "dim=%d vectors=%d (model %s, load %dms, infer %dms)\n", res.Dim, len(res.Vectors), res.Model, res.Timings.LoadMs, res.Timings.InferMs)
	for i, v := range res.Vectors {
		parts := make([]string, len(v))
		for j, x := range v {
			parts[j] = fmt.Sprintf("%.4f", x)
		}
		fmt.Fprintf(e.out, "vector[%d]: [%s]\n", i, strings.Join(parts, ", "))
	}
	return ExitOK
}

func splitKindsList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// embedIndexCmd builds or syncs the semantic asset index.
func embedIndexCmd(e *env, args []string) int {
	fs := newFlagSet("embed index")
	force := fs.Bool("force", false, "re-embed every record (ignore existing vectors)")
	kinds := fs.String("kinds", "", "comma-separated record kinds to embed this run: image,frame,prompt,text,transcript (default: all)")
	dim := fs.Int("dim", 0, "MRL truncation dim for a new/rebuild index: 768|512|256|128 (default 256)")
	timeout := fs.Duration("timeout", 0, "per-embedding-batch timeout (default 5m)")
	videos := fs.Bool("videos", false, "also sample frames from video assets lacking frame records (scratch files, never added to the library) as frame records carrying the video asset + timestamp")
	var videoSel stringList
	fs.Var(&videoSel, "video", "with --videos: only sample these videos (asset id or source name; repeatable; implies --videos and re-samples even if frame records exist)")
	videoSampling := fs.String("video-sampling", "timeline", "with --videos: frame sampler timeline | changes (motion-only frames) | auto")
	videoFrames := fs.Int("video-frames", 0, "with --videos: fixed frames sampled per video (default 0 = 1 fps + tail frame, capped at 12 frames)")
	videoMaxEdge := fs.Int("video-max-edge", 768, "with --videos: max frame edge in px (default 768)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil || len(rest) > 0 {
		fmt.Fprintln(e.err, "usage: vivat embed index [--force] [--kinds image,frame,prompt,text,transcript] [--videos [--video-frames N] [--video-max-edge N]] [--dim N] [--json]")
		return ExitUsage
	}
	home := config.Home()
	opts := vindex.SyncOptions{Force: *force, Kinds: splitKindsList(*kinds), Dim: *dim, Timeout: *timeout,
		Videos: *videos || len(videoSel) > 0, VideoFrames: *videoFrames, VideoMaxEdge: *videoMaxEdge,
		VideoRefs: videoSel, VideoSampling: *videoSampling}
	if !*asJSON {
		opts.Progress = func(stage string, done, total int) {
			fmt.Fprintf(e.out, "\rembedding %s %d/%d", stage, done, total)
		}
	}
	stats, jobID, serr := vindex.RunJob(context.Background(), home, vindex.Embed, opts)
	if !*asJSON {
		fmt.Fprintln(e.out)
	}
	if serr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-embed-index@1", map[string]any{"ok": false, "error": serr.Error()})
		} else {
			fmt.Fprintln(e.err, serr)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-embed-index@1", map[string]any{
			"ok": true, "jobId": jobID, "model": stats.Model, "dim": stats.Dim, "index": vindex.IndexPath(home),
			"records": stats.Records, "desired": stats.Desired, "added": stats.Added, "updated": stats.Updated,
			"removed": stats.Removed, "skipped": stats.Skipped,
			"embeddedTexts": stats.EmbeddedTexts, "embeddedImages": stats.EmbeddedImages, "durationMs": stats.DurationMs,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "asset index %s: %d records (dim %d, model %s) — added %d, updated %d, removed %d, skipped %d, embedded %d texts + %d images in %dms (task %s)\n",
		vindex.IndexPath(home), stats.Records, stats.Dim, stats.Model, stats.Added, stats.Updated, stats.Removed, stats.Skipped,
		stats.EmbeddedTexts, stats.EmbeddedImages, stats.DurationMs, jobID)
	return ExitOK
}

// cmdAssetSearch is `vivat asset search <query...>` / `vivat embed search`.
func cmdAssetSearch(e *env, args []string) int {
	fs := newFlagSet("asset search")
	limit := fs.Int("limit", 10, "max hits (default 10)")
	kind := fs.String("kind", "", "record kind filter: image|frame|prompt|text|transcript|all (comma-separated)")
	image := fs.String("image", "", "search by a reference image (asset:<id> or local path) instead of text — nearest assets first (以图搜图)")
	minScore := fs.Float64("min-score", 0, "drop hits with similarity below this value (0-1)")
	hybrid := fs.Bool("hybrid", false, "fuse keyword search with vector hits (keyword boosts + keyword-only matches)")
	timeout := fs.Duration("timeout", 0, "query embedding timeout (default 5m)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	imageRef := strings.TrimSpace(*image)
	if err != nil || (len(rest) == 0 && imageRef == "") || (len(rest) > 0 && imageRef != "") || *minScore < 0 || *minScore > 1 {
		fmt.Fprintln(e.err, "usage: vivat asset search (<query...> | --image <ref>) [--limit N] [--kind image|frame|prompt|text|transcript] [--min-score 0-1] [--hybrid] [--json]")
		return ExitUsage
	}
	query := strings.Join(rest, " ")
	searchOpts := vindex.SearchOptions{Limit: *limit, Kinds: splitKindsList(*kind), Timeout: *timeout,
		MinScore: float32(*minScore), Hybrid: *hybrid}
	var hits []vindex.Hit
	var serr error
	if imageRef != "" {
		hits, serr = vindex.SearchByImage(context.Background(), config.Home(), vindex.Embed, imageRef, searchOpts)
	} else {
		hits, serr = vindex.Search(context.Background(), config.Home(), vindex.Embed, query, searchOpts)
	}
	if serr != nil {
		if *asJSON {
			payload := map[string]any{"ok": false, "query": query, "error": serr.Error()}
			if imageRef != "" {
				payload["image"] = imageRef
			}
			_ = writeJSON(e.out, "vivat.cli-asset-search@1", payload)
		} else {
			fmt.Fprintln(e.err, serr)
		}
		return ExitError
	}
	if *asJSON {
		payload := map[string]any{"ok": true, "query": query, "count": len(hits), "hits": hits}
		if imageRef != "" {
			payload["image"] = imageRef
		}
		if *hybrid {
			payload["hybrid"] = true
		}
		if *minScore > 0 {
			payload["minScore"] = *minScore
		}
		_ = writeJSON(e.out, "vivat.cli-asset-search@1", payload)
		return ExitOK
	}
	if len(hits) == 0 {
		fmt.Fprintln(e.out, "no matching assets")
		return ExitOK
	}
	for _, h := range hits {
		at := ""
		if h.AtSec > 0 {
			at = fmt.Sprintf(" @%.1fs", h.AtSec)
		}
		asset := h.AssetID
		if asset == "" {
			asset = "-"
		}
		snippet := strings.ReplaceAll(h.Text, "\n", " ")
		kindLabel := h.Kind
		if h.Kind == "transcript" && h.Engine != "" {
			kindLabel = "transcript/" + h.Engine
		}
		fmt.Fprintf(e.out, "%2d. %.3f  %-16s %s%s  %s\n", h.Rank, h.Score, kindLabel, asset, at, snippet)
	}
	return ExitOK
}
