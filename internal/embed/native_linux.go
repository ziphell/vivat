//go:build linux && cgo

package embed

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/embed/ortc"
)

// The native engine runs the same q4 ONNX model files the browser page uses
// (onnx/model_q4.onnx + onnx/vision_encoder_q4.onnx) through libonnxruntime
// directly: no Chromium, no WebGPU requirement. The runtime library is found
// at runtime (VIVAT_ORT_LIB / VIVAT_ORT_LIB_DIR, or a fixed system location)
// so one binary works with the CPU, OpenVINO (Intel iGPU) and CUDA builds.

type nativeRuntime struct {
	mu        sync.Mutex
	libPath   string
	libReason string // why native is unavailable ("" = available)
	libTried  bool
	initErr   error
	initTried bool

	tokenizers       map[string]*bpeTokenizer
	sessions         map[string]*ortc.Session
	epDisabled       bool
	epNote           string
	pluginRegistered map[string]bool
}

var nativeState = &nativeRuntime{}

// Native engine environment keys can also be shipped in a small file next to
// libonnxruntime (VIVAT_EMBED_CONF, default /opt/vivat/ort/embed.conf) so the
// Docker image variants (cpu / openvino / cuda) pick their execution provider
// without extra container env. Real environment variables win over the file.
var (
	embedConfOnce sync.Once
	embedConf     map[string]string
)

func nativeEnv(key string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	embedConfOnce.Do(func() {
		p := strings.TrimSpace(os.Getenv("VIVAT_EMBED_CONF"))
		if p == "" {
			p = "/opt/vivat/ort/embed.conf"
		}
		embedConf = map[string]string{}
		data, err := os.ReadFile(p)
		if err != nil {
			return
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if ok && strings.TrimSpace(k) != "" {
				embedConf[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	})
	return strings.TrimSpace(embedConf[key])
}

// nativeLibCandidates lists where libonnxruntime.so is looked for, in order.
func nativeLibCandidates() []string {
	if p := nativeEnv("VIVAT_ORT_LIB"); p != "" {
		return []string{p}
	}
	cands := []string{}
	if d := nativeEnv("VIVAT_ORT_LIB_DIR"); d != "" {
		cands = append(cands, filepath.Join(d, "libonnxruntime.so"))
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		cands = append(cands,
			filepath.Join(dir, "libonnxruntime.so"),
			filepath.Join(dir, "ort", "libonnxruntime.so"),
		)
	}
	cands = append(cands,
		"/usr/lib/vivat/libonnxruntime.so",
		"/usr/local/lib/vivat/libonnxruntime.so",
		filepath.Join(config.Home(), "lib", "libonnxruntime.so"),
	)
	return cands
}

// resolveNativeLib returns the libonnxruntime path, or "" + reason.
func resolveNativeLib() (string, string) {
	nativeState.mu.Lock()
	defer nativeState.mu.Unlock()
	if nativeState.libTried {
		return nativeState.libPath, nativeState.libReason
	}
	nativeState.libTried = true
	var reasons []string
	for _, p := range nativeLibCandidates() {
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			reasons = append(reasons, p+": not found")
			continue
		}
		nativeState.libPath = p
		return p, ""
	}
	nativeState.libReason = "libonnxruntime not found (" + strings.Join(reasons, "; ") + ")"
	return "", nativeState.libReason
}

// nativeEPConfig returns the execution provider name and options from the
// environment: VIVAT_EMBED_EP (e.g. CUDAExecutionProvider,
// OpenVINOExecutionProvider; empty = CPU) and VIVAT_EMBED_EP_OPTIONS
// ("device_type=AUTO;num_of_threads=4").
func nativeEPConfig() (string, map[string]string) {
	return parseEPEnv("VIVAT_EMBED_EP", "VIVAT_EMBED_EP_OPTIONS")
}

func parseEPEnv(epEnv, optsEnv string) (string, map[string]string) {
	ep := nativeEnv(epEnv)
	if ep == "" {
		return "", nil
	}
	opts := map[string]string{}
	for _, kv := range strings.Split(nativeEnv(optsEnv), ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(kv), "=")
		if ok && strings.TrimSpace(k) != "" {
			opts[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	if len(opts) == 0 {
		opts = nil
	}
	return ep, opts
}

// isOpenVINOProvider reports whether ep names the OpenVINO execution provider.
func isOpenVINOProvider(ep string) bool {
	return ep == "OpenVINOExecutionProvider" || ep == "OpenVINO"
}

// isOpenVINOPluginProvider reports whether ep selects the standalone OpenVINO
// plugin execution provider (onnxruntime-ep-openvino, loaded through ORT's
// plugin EP API) instead of the deprecated built-in OpenVINO EP.
func isOpenVINOPluginProvider(ep string) bool {
	switch strings.ToLower(strings.TrimSpace(ep)) {
	case "openvinoplugin", "openvino-plugin", "openvino_plugin", "openvinoexecutionprovider.plugin":
		return true
	}
	return false
}

// nativePluginPath resolves the OpenVINO plugin shared library: explicit
// VIVAT_EMBED_PLUGIN, else libonnxruntime_providers_openvino_plugin.so next to
// libonnxruntime.so.
func nativePluginPath() string {
	if p := nativeEnv("VIVAT_EMBED_PLUGIN"); p != "" {
		return p
	}
	lib, _ := resolveNativeLib()
	if lib == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(lib), "libonnxruntime_providers_openvino_plugin.so")
}

// nativePluginOptions resolves the plugin device (AUTO | CPU | GPU | GPU.N)
// and provider options (load_config). Device comes from
// VIVAT_EMBED_EP_OPTIONS keys "device" / legacy "device_type"; a JSON
// load_config can be given as "load_config=..." option or
// VIVAT_EMBED_OV_LOAD_CONFIG.
func nativePluginOptions(kind string) (string, map[string]string) {
	_, opts := nativeEPConfigFor(kind)
	device := "AUTO"
	var provOpts map[string]string
	setOpt := func(k, v string) {
		if provOpts == nil {
			provOpts = map[string]string{}
		}
		provOpts[k] = v
	}
	for k, v := range opts {
		switch strings.ToLower(k) {
		case "device", "device_type":
			if up := strings.ToUpper(strings.TrimSpace(v)); up != "" {
				device = up
			}
		case "load_config":
			setOpt("load_config", v)
		}
	}
	if lc := nativeEnv("VIVAT_EMBED_OV_LOAD_CONFIG"); lc != "" {
		setOpt("load_config", lc)
	}
	return device, provOpts
}

func (st *nativeRuntime) openPluginSession(modelPath, kind string, threads int, device string) (*ortc.Session, error) {
	plugin := nativePluginPath()
	if plugin == "" {
		return nil, errors.New("openvino plugin: library path not configured (VIVAT_EMBED_PLUGIN)")
	}
	const regName = "vivat_openvino"
	st.mu.Lock()
	registered := st.pluginRegistered != nil && st.pluginRegistered[regName]
	st.mu.Unlock()
	if !registered {
		if _, err := os.Stat(plugin); err != nil {
			return nil, fmt.Errorf("openvino plugin %s: %w", plugin, err)
		}
		if err := ortc.RegisterEPPlugin(regName, plugin); err != nil {
			return nil, err
		}
		st.mu.Lock()
		if st.pluginRegistered == nil {
			st.pluginRegistered = map[string]bool{}
		}
		st.pluginRegistered[regName] = true
		st.mu.Unlock()
	}
	_, provOpts := nativePluginOptions(kind)
	return ortc.OpenSessionPlugin(modelPath, threads, device, provOpts)
}

// nativeEPConfigFor returns the execution provider for one tower.
//
// Per-tower policy for the OpenVINO providers (both are measured against the
// ORT CPU reference on the same inputs):
//   - Legacy built-in OpenVINO EP (onnxruntime-openvino 1.24.1, deprecated):
//     text tower matches exactly, vision tower output shape is wrong → vision
//     stays on CPU.
//   - OpenVINO plugin EP (onnxruntime-ep-openvino 1.8+/1.9, OpenVINO 2026.x):
//     vision tower matches exactly, text tower differs numerically (cosine
//     ~0.83; the q4 text model's GatherBlockQuantized/MatMulNBits path in
//     OpenVINO 2026) → text stays on CPU.
//
// VIVAT_EMBED_TEXT_EP / VIVAT_EMBED_VISION_EP (+ *_OPTIONS) override either
// tower explicitly, including VIVAT_EMBED_TEXT_EP=OpenVINOPlugin.
func nativeEPConfigFor(kind string) (string, map[string]string) {
	if kind == "vision" {
		if v, vopts := parseEPEnv("VIVAT_EMBED_VISION_EP", "VIVAT_EMBED_VISION_EP_OPTIONS"); v != "" {
			return v, vopts
		}
	} else {
		if v, vopts := parseEPEnv("VIVAT_EMBED_TEXT_EP", "VIVAT_EMBED_TEXT_EP_OPTIONS"); v != "" {
			return v, vopts
		}
	}
	ep, opts := nativeEPConfig()
	if isOpenVINOProvider(ep) && kind == "vision" {
		return "", nil
	}
	if isOpenVINOPluginProvider(ep) && kind != "vision" {
		return "", nil
	}
	return ep, opts
}

func nativeThreads() int {
	if v := nativeEnv("VIVAT_EMBED_THREADS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	// GOMAXPROCS honours cgroup CPU quotas (Docker --cpus), unlike NumCPU.
	n := runtime.GOMAXPROCS(0)
	if n < 1 {
		n = 1
	}
	if n > 8 {
		n = 8
	}
	return n
}

// initNative loads libonnxruntime once.
func initNative() error {
	lib, reason := resolveNativeLib()
	if lib == "" {
		return errors.New(reason)
	}
	nativeState.mu.Lock()
	defer nativeState.mu.Unlock()
	if nativeState.initTried {
		return nativeState.initErr
	}
	nativeState.initTried = true
	if err := ortc.Init(lib); err != nil {
		nativeState.initErr = err
		nativeState.libReason = err.Error()
		return err
	}
	return nil
}

// nativeBackendResolved decides which engine runs local embedding:
// VIVAT_EMBED_BACKEND (auto|native|browser) > config embed.backend > auto.
// auto picks native when libonnxruntime is present, else the browser page.
func nativeBackendResolved() (engine string, reason string) {
	mode := strings.ToLower(strings.TrimSpace(nativeEnv("VIVAT_EMBED_BACKEND")))
	if mode == "" {
		if cfg, err := config.Load(); err == nil {
			mode = strings.ToLower(strings.TrimSpace(cfg.Embed.Backend))
		}
	}
	if mode == "" {
		mode = "auto"
	}
	switch mode {
	case "browser", "webgpu":
		return "browser", "VIVAT_EMBED_BACKEND=+config says browser"
	case "native", "cpu", "cuda", "openvino":
		return "native", mode
	}
	lib, why := resolveNativeLib()
	if lib == "" {
		return "browser", why
	}
	return "native", "auto"
}

// NativeStatus describes the native runtime for `vivat embed status` and
// doctor output.
type NativeInfo struct {
	Backend  string `json:"backend"` // native | browser
	Reason   string `json:"reason,omitempty"`
	LibPath  string `json:"libPath,omitempty"`
	ORT      string `json:"ortVersion,omitempty"`
	Provider string `json:"provider,omitempty"` // "" = CPU
	Device   string `json:"device,omitempty"`   // plugin EP device: AUTO | CPU | GPU...
	Fallback bool   `json:"providerFallback,omitempty"`
	Threads  int    `json:"threads,omitempty"`
}

// NativeStatus reports the resolved local-embedding backend.
func NativeStatus() NativeInfo {
	engine, reason := nativeBackendResolved()
	st := NativeInfo{Backend: engine, Reason: reason}
	if engine != "native" {
		return st
	}
	if err := initNative(); err != nil {
		st.Backend = "browser"
		st.Reason = "native init failed: " + err.Error()
		return st
	}
	lib, _ := resolveNativeLib()
	st.LibPath = lib
	st.ORT = ortc.Version()
	ep := nativeEnv("VIVAT_EMBED_EP")
	st.Provider = ep
	if isOpenVINOPluginProvider(ep) {
		st.Device, _ = nativePluginOptions("vision")
	}
	st.Threads = nativeThreads()
	nativeState.mu.Lock()
	st.Fallback = nativeState.epDisabled
	st.Reason = nativeState.epNote
	nativeState.mu.Unlock()
	return st
}

// TryNative runs one embedding job through the native ONNX Runtime engine
// when the resolved backend is native. handled=false means the caller should
// use the browser (WebGPU) path instead.
func TryNative(ctx context.Context, job Job, opts Options) (res *Result, handled bool, err error) {
	engine, _ := nativeBackendResolved()
	if engine != "native" {
		return nil, false, nil
	}
	res, err = runNative(ctx, job, opts)
	return res, true, err
}

// localEmbedModel resolves the model spec, dim and inputs shared by both
// engines.
type localEmbedPlan struct {
	spec     ModelSpec
	modelDir string
	dim      int
	images   []string // resolved absolute paths
}

func planLocalEmbed(job Job, opts Options) (*localEmbedPlan, error) {
	home := config.Home()
	modelID := strings.TrimSpace(opts.Model)
	if modelID == "" {
		modelID = DefaultModel
	}
	spec, ok := LookupModel(modelID)
	if !ok {
		return nil, fmt.Errorf("unknown local embedding model %q (available: %s)", modelID, ModelIDs())
	}
	if !ModelInstalled(home, spec.ID) {
		return nil, fmt.Errorf("local embedding model %q is not installed (missing: %s) — run `vivat embed install`", spec.ID, strings.Join(MissingFiles(home, spec.ID), ", "))
	}
	dimReq := opts.Dim
	if job.Dim != 0 {
		dimReq = job.Dim
	}
	dim, err := NormalizeDim(dimReq)
	if err != nil {
		return nil, err
	}
	if len(job.Texts)+len(job.Images) == 0 {
		return nil, errors.New("embedding needs at least one text or image input")
	}
	images, err := resolveImageRefs(job.Images)
	if err != nil {
		return nil, err
	}
	return &localEmbedPlan{spec: spec, modelDir: filepath.Join(home, "models", "embed", spec.ID), dim: dim, images: images}, nil
}

func (st *nativeRuntime) tokenizer(modelDir string) (*bpeTokenizer, error) {
	st.mu.Lock()
	tok := st.tokenizers[modelDir]
	st.mu.Unlock()
	if tok != nil {
		return tok, nil
	}
	t0 := time.Now()
	tok, err := loadBPETokenizer(filepath.Join(modelDir, "tokenizer.json"))
	if err != nil {
		return nil, err
	}
	_ = t0
	st.mu.Lock()
	if st.tokenizers == nil {
		st.tokenizers = map[string]*bpeTokenizer{}
	}
	st.tokenizers[modelDir] = tok
	st.mu.Unlock()
	return tok, nil
}

func (st *nativeRuntime) session(modelDir, kind, onnxRel string) (*ortc.Session, error) {
	ep, epOpts := nativeEPConfigFor(kind)
	st.mu.Lock()
	epDisabled := st.epDisabled
	if epDisabled {
		ep = ""
	}
	st.mu.Unlock()
	threads := nativeThreads()
	device := ""
	if isOpenVINOPluginProvider(ep) {
		device, _ = nativePluginOptions(kind)
	}
	key := fmt.Sprintf("%s|%s|%s|%s|%d", modelDir, kind, ep, device, threads)
	st.mu.Lock()
	sess := st.sessions[key]
	st.mu.Unlock()
	if sess != nil {
		return sess, nil
	}
	modelPath := filepath.Join(modelDir, onnxRel)
	if ep != "" {
		var s *ortc.Session
		var err error
		if isOpenVINOPluginProvider(ep) {
			s, err = st.openPluginSession(modelPath, kind, threads, device)
		} else {
			s, err = ortc.OpenSession(modelPath, threads, ep, epOpts)
		}
		if err == nil {
			st.storeSession(key, s)
			return s, nil
		}
		// GPU/accelerator provider unavailable or rejected this model: fall
		// back to CPU once and remember it.
		st.mu.Lock()
		st.epDisabled = true
		st.epNote = fmt.Sprintf("%s unavailable, using CPU: %v", ep, err)
		st.mu.Unlock()
		key = fmt.Sprintf("%s|%s|||%d", modelDir, kind, threads)
		st.mu.Lock()
		sess = st.sessions[key]
		st.mu.Unlock()
		if sess != nil {
			return sess, nil
		}
	}
	s, err := ortc.OpenSession(modelPath, threads, "", nil)
	if err != nil {
		return nil, err
	}
	st.storeSession(key, s)
	return s, nil
}

func (st *nativeRuntime) storeSession(key string, s *ortc.Session) {
	st.mu.Lock()
	if st.sessions == nil {
		st.sessions = map[string]*ortc.Session{}
	}
	if old := st.sessions[key]; old != nil {
		old.Close()
	}
	st.sessions[key] = s
	st.mu.Unlock()
}

func emptyFeatures() ortc.Input {
	return ortc.Input{Name: "image_features", Kind: ortc.KindFloat32, Dims: []int64{0, 512}}
}

func emptyVideoFeatures() ortc.Input {
	return ortc.Input{Name: "video_features", Kind: ortc.KindFloat32, Dims: []int64{0, 512}}
}

func emptyAudioFeatures() ortc.Input {
	return ortc.Input{Name: "audio_features", Kind: ortc.KindFloat32, Dims: []int64{0, 512}}
}

// normalizeVec truncates row to dim and L2-normalizes it (same as the page).
func normalizeVec(row []float32, dim int) []float32 {
	n := dim
	if n > len(row) {
		n = len(row)
	}
	v := make([]float32, n)
	var s float64
	for i := 0; i < n; i++ {
		v[i] = row[i]
		s += float64(row[i]) * float64(row[i])
	}
	inv := 1.0 / math.Sqrt(s)
	if s == 0 {
		inv = 1
	}
	for i := 0; i < n; i++ {
		v[i] = float32(float64(v[i]) * inv)
	}
	return v
}

// runNative executes one embedding job with the native ORT engine.
func runNative(ctx context.Context, job Job, opts Options) (*Result, error) {
	if err := initNative(); err != nil {
		return nil, err
	}
	plan, err := planLocalEmbed(job, opts)
	if err != nil {
		return nil, err
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	release, queued, qerr := acquireLocal(rctx, config.Home())
	if qerr != nil {
		if errors.Is(rctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("local embedding timed out after %s while waiting in the embedding queue (model %s)", timeout, plan.spec.ID)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("local embedding queue: %w", qerr)
	}
	defer release()

	t0 := time.Now()
	tok, err := nativeState.tokenizer(plan.modelDir)
	if err != nil {
		return nil, err
	}
	textSess, err := nativeState.session(plan.modelDir, "text", filepath.Join("onnx", "model_q4.onnx"))
	if err != nil {
		return nil, fmt.Errorf("text tower: %w", err)
	}
	loadMs := int(time.Since(t0).Milliseconds())

	inferStart := time.Now()
	vectors := make([][]float32, 0, len(job.Texts)+len(plan.images))
	// 1) Text inputs: one batch, right-padded with attention mask.
	if len(job.Texts) > 0 {
		batch, mask := tok.padBatch(job.Texts)
		rows := len(batch)
		seq := len(batch[0])
		flatIDs := make([]int64, rows*seq)
		flatMask := make([]int64, rows*seq)
		for i := 0; i < rows; i++ {
			copy(flatIDs[i*seq:], batch[i])
			copy(flatMask[i*seq:], mask[i])
		}
		out, err := textSess.Run([]ortc.Input{
			{Name: "input_ids", Kind: ortc.KindInt64, Dims: []int64{int64(rows), int64(seq)}, I64: flatIDs},
			{Name: "attention_mask", Kind: ortc.KindInt64, Dims: []int64{int64(rows), int64(seq)}, I64: flatMask},
			emptyFeatures(), emptyVideoFeatures(), emptyAudioFeatures(),
		}, []string{"sentence_embedding"})
		if err != nil {
			return nil, err
		}
		if len(out) != 1 || len(out[0].Dims) != 2 || int(out[0].Dims[0]) != rows {
			return nil, fmt.Errorf("unexpected sentence_embedding shape: %v", dimsOf(out))
		}
		hidden := int(out[0].Dims[1])
		for i := 0; i < rows; i++ {
			vectors = append(vectors, normalizeVec(out[0].F32[i*hidden:(i+1)*hidden], plan.dim))
		}
	}
	// 2) Image inputs: vision encoder → image features → text tower.
	if len(plan.images) > 0 {
		visSess, err := nativeState.session(plan.modelDir, "vision", filepath.Join("onnx", "vision_encoder_q4.onnx"))
		if err != nil {
			return nil, fmt.Errorf("vision tower: %w", err)
		}
		boiID := int64(255999)
		imageID := int64(258880)
		eoiID := int64(258882)
		if v, ok := tok.vocab["<|image>"]; ok {
			boiID = int64(v)
		}
		if v, ok := tok.vocab["<|image|>"]; ok {
			imageID = int64(v)
		}
		if v, ok := tok.vocab["<image|>"]; ok {
			eoiID = int64(v)
		}
		for _, img := range plan.images {
			prep, err := preprocessGemmaImage(img)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", img, err)
			}
			vout, err := visSess.Run([]ortc.Input{
				{Name: "pixel_values", Kind: ortc.KindFloat32, Dims: []int64{1, int64(prep.patches), 768}, F32: prep.pixels},
				{Name: "pixel_position_ids", Kind: ortc.KindInt64, Dims: []int64{1, int64(prep.patches), 2}, I64: prep.positions},
			}, []string{"image_features"})
			if err != nil {
				return nil, err
			}
			if len(vout) != 1 || len(vout[0].Dims) != 2 || int(vout[0].Dims[1]) != 512 {
				return nil, fmt.Errorf("unexpected image_features shape: %v", dimsOf(vout))
			}
			feat := vout[0].F32
			soft := int(vout[0].Dims[0])
			ids := make([]int64, 0, soft+4)
			ids = append(ids, int64(tok.bosID), boiID)
			for i := 0; i < soft; i++ {
				ids = append(ids, imageID)
			}
			ids = append(ids, eoiID, int64(tok.eosID))
			mask := make([]int64, len(ids))
			for i := range mask {
				mask[i] = 1
			}
			tout, err := textSess.Run([]ortc.Input{
				{Name: "input_ids", Kind: ortc.KindInt64, Dims: []int64{1, int64(len(ids))}, I64: ids},
				{Name: "attention_mask", Kind: ortc.KindInt64, Dims: []int64{1, int64(len(ids))}, I64: mask},
				{Name: "image_features", Kind: ortc.KindFloat32, Dims: []int64{int64(soft), 512}, F32: feat},
				emptyVideoFeatures(), emptyAudioFeatures(),
			}, []string{"sentence_embedding"})
			if err != nil {
				return nil, err
			}
			if len(tout) != 1 || len(tout[0].Dims) != 2 || int(tout[0].Dims[0]) != 1 {
				return nil, fmt.Errorf("unexpected sentence_embedding shape: %v", dimsOf(tout))
			}
			hidden := int(tout[0].Dims[1])
			vectors = append(vectors, normalizeVec(tout[0].F32[:hidden], plan.dim))
		}
	}
	inferMs := int(time.Since(inferStart).Milliseconds())
	return &Result{
		Engine:   "local",
		Model:    plan.spec.ID,
		Dim:      plan.dim,
		Vectors:  vectors,
		Timings:  Timings{LoadMs: loadMs, InferMs: inferMs, TotalMs: loadMs + inferMs},
		QueuedMs: int(queued.Milliseconds()),
	}, nil
}

func dimsOf(outs []ortc.Output) [][]int64 {
	out := make([][]int64, len(outs))
	for i := range outs {
		out[i] = outs[i].Dims
	}
	return out
}
