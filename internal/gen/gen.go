// Package gen orchestrates a generation request: resolve the provider and
// protocol adapter, run the protocol host, store the results as assets, and
// record the job.
package gen

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/host"
	"github.com/vivat-ai/vivat/internal/indexbg"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/materialize"
	"github.com/vivat-ai/vivat/internal/modelcaps"
	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/subtitles"
	"github.com/vivat-ai/vivat/internal/trace"
)

// DefaultTimeout is the minimum default timeout for a generation request
// (paid upstream calls are allowed to run long).
const DefaultTimeout = 30 * time.Minute

// Request is one normalized generation request (already resolved to a
// provider instance and model id).
type Request struct {
	Capability   protocol.Capability
	ProviderID   string
	Model        string
	Prompt       string
	Instructions string
	// History replays earlier turns of a thread ahead of Prompt (user turns carry their media
	// exactly as sent), keeping the request prefix stable across follow-ups.
	History []protocol.RequestTurn
	Images  []protocol.MediaReference
	Videos  []protocol.MediaReference
	Audios  []protocol.MediaReference
	// Subtitles carries text-style references (SRT subtitle files). They follow
	// the same transport decisions as media: protocols that require public URLs
	// get them materialized to object storage on demand.
	Subtitles   []protocol.MediaReference
	AspectRatio string
	Resolution  string
	Quality     string
	Duration    int
	ImageCount  int
	// VideoFPS is the provider-side sampling fps for native video inputs
	// (understand --mode native-video --fps N); zero leaves it unset.
	VideoFPS      float64
	GenerateAudio *bool
	Watermark     bool
	// Mode is the task mode selected with `--mode` (auto | generate | reference |
	// edit | extend ...); protocol manifest modes declare the preset defaults
	// applied for it (see ApplyModePreset).
	Mode string
	// modeApplied records the preset values ApplyModePreset filled (dry-run notes).
	modeApplied     []string
	ProviderOptions map[string]map[string]any
	// ImageParameters carries provider-declared image options (for example
	// layerDecomposition / maxImages / sequential) mapped through the protocol
	// manifest's imageParameters bindings.
	ImageParameters map[string]any
	Extra           map[string]any
	// Meta is caller-supplied string metadata persisted on the job record
	// (jobs.Job.Meta) — never sent to the provider. Shot production tags a job
	// with shot / script / requirement so take candidates can be derived.
	Meta   map[string]string
	DryRun bool
	// MaxCostMicros, when > 0, refuses to run the request if the pre-execution
	// cost quote (high bound for estimated quotes) exceeds this amount in
	// MaxCostCurrency (or the primary currency when empty). The gate requires a
	// complete quote from an installed price pack.
	MaxCostMicros int64
	// MaxCostCurrency is the currency code of MaxCostMicros (e.g. USD or CNY);
	// empty uses the primary currency (config pricing.currency, default USD).
	// It pins the budget currency regardless of local config.
	MaxCostCurrency string
	// IdempotencyKey is sent to the provider as request.extra.idempotencyKey
	// for protocols that declare an idempotency / cache key header or field.
	// The special value "auto" derives a stable key from the request content
	// (same inputs → same key → a retry can hit the provider's cache).
	IdempotencyKey string
	// TranscriptFormat selects the artifacts stored for a transcription
	// result: "" / "both" (text asset + SRT asset, default), "text" (plain
	// text asset only) or "srt" (SRT asset only).
	TranscriptFormat string
	// NoAssets keeps the result text/transcription in memory (Result.Text /
	// Result.Transcription, job record) without writing any output into the
	// asset library. Used for internal evidence (understand's transcription
	// step), where library entries would be an implicit side effect.
	NoAssets bool
	// OutputDir, used with NoAssets, writes downloaded media outputs into this
	// directory (0600) and lists them in Result.Files instead of dropping them
	// (e.g. an online cutout that should land in a scratch file, not the library).
	OutputDir    string
	PollInterval time.Duration
	Timeout      time.Duration
	Progress     func(string)
	// Trace requests a redacted upstream HTTP trace JSONL for this job
	// ($VIVAT_HOME/traces/<job>.jsonl), same as VIVAT_TRACE=1 for one job.
	Trace bool
	// JobID lets a launcher (background helper) pre-assign the job record id.
	JobID string
}

// Plan is the dry-run description of the request that would be sent.
type Plan struct {
	Provider        string            `json:"provider"`
	Protocol        string            `json:"protocol"`
	Model           string            `json:"model"`
	Capability      string            `json:"capability"`
	Mode            string            `json:"mode,omitempty"`
	Method          string            `json:"method"`
	URL             string            `json:"url"`
	ContentType     string            `json:"contentType,omitempty"`
	Body            any               `json:"body,omitempty"`
	Headers         map[string]string `json:"headers,omitempty"`
	Notes           []string          `json:"notes,omitempty"`
	MediaTransports map[string]string `json:"mediaTransports,omitempty"`
	// Quote is the pre-execution cost quote from the installed price packs
	// (nil when no pack entry matches the request).
	Quote *pricing.QuoteResult `json:"quote,omitempty"`
}

// Result is the outcome of Run.
type Result struct {
	Status protocol.Status `json:"status,omitempty"`
	Job    *jobs.Job       `json:"job,omitempty"`
	Assets []assets.Asset  `json:"assets,omitempty"`
	// Files lists media outputs written to Request.OutputDir when NoAssets is
	// set (scratch outputs, not library assets).
	Files    []string       `json:"files,omitempty"`
	Plan     *Plan          `json:"plan,omitempty"`
	Usage    map[string]any `json:"usage,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
	DryRun   bool           `json:"dryRun,omitempty"`
	// Replayed marks a result returned from the local idempotency ledger
	// instead of a fresh generation.
	Replayed bool `json:"replayed,omitempty"`
	// Text is the model output for text capability requests (and the plain
	// transcript for transcription requests).
	Text      string `json:"text,omitempty"`
	Reasoning string `json:"reasoning,omitempty"`
	// Transcription is the timed transcript of a transcription request; its
	// segments are also stored as an SRT asset (assets.MimeSRT).
	Transcription *protocol.TranscriptionResult `json:"transcription,omitempty"`
	// Outputs annotates each stored asset with its role: the first image /
	// video / audio output is "main", any further outputs of the same kind are
	// "variant" (some providers return an extra near-identical picture when a
	// request asked for one image); text outputs are "text" / "subtitles".
	Outputs []Output `json:"outputs,omitempty"`
	// Notes carries caller-visible adjustments made after the upstream call
	// (e.g. audio trimmed locally to a requested --duration).
	Notes []string `json:"notes,omitempty"`
}

// Output is one generated asset with its role in the result.
type Output struct {
	AssetID   string `json:"assetId"`
	Role      string `json:"role"` // main | variant | text | subtitles | extra
	MediaType string `json:"mediaType,omitempty"`
	Mime      string `json:"mime,omitempty"`
	Size      int64  `json:"size,omitempty"`
	// Media is the probed metadata stored on the asset at ingest (dimensions,
	// duration, fps, codecs, audio layout, alpha) so callers reading outputs
	// get the media facts without a second probe or asset lookup.
	Media *assets.MediaInfo `json:"media,omitempty"`
}

// BuildOutputs assigns roles to stored assets in result order (first asset of
// a media kind is main, later ones of the same kind are variants).
func BuildOutputs(list []assets.Asset) []Output {
	if len(list) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]Output, 0, len(list))
	for _, a := range list {
		role := "main"
		switch a.MediaType {
		case "image", "video", "audio":
			if seen[a.MediaType] {
				role = "variant"
			} else {
				seen[a.MediaType] = true
			}
		case "text":
			low := strings.ToLower(a.Mime)
			switch {
			case strings.Contains(low, "subrip"), strings.Contains(low, "srt"):
				role = "subtitles"
			case seen["text"]:
				role = "variant"
			default:
				seen["text"] = true
				role = "text"
			}
		default:
			role = "extra"
		}
		out = append(out, Output{AssetID: a.ID, Role: role, MediaType: a.MediaType, Mime: a.Mime, Size: a.Size, Media: a.Media})
	}
	return out
}

// LoadAdapter loads the bundled protocol manifest for protocolID and returns
// an adapter that supports capability.
func LoadAdapter(protocolID string, capability protocol.Capability) (protocol.Adapter, error) {
	list, err := manifests.List()
	if err != nil {
		return nil, err
	}
	var lastErr error
	for _, m := range list {
		if m.Error != "" {
			if m.ID == protocolID {
				return nil, fmt.Errorf("protocol %q failed to load: %s", protocolID, m.Error)
			}
			continue
		}
		adapters, err := protocol.LoadInstalledProviders(m.Data, nil)
		if err != nil {
			if m.ID == protocolID {
				return nil, err
			}
			continue
		}
		for _, a := range adapters {
			md := a.Metadata()
			if md.ID != protocolID && m.ID != protocolID {
				continue
			}
			if capability != "" && !hasCapability(md.Categories, capability) {
				lastErr = fmt.Errorf("protocol %s does not support capability %s (has %s)", md.ID, capability, joinCaps(md.Categories))
				continue
			}
			return a, nil
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("protocol %q not found (see `vivat protocol list`)", protocolID)
}

// ResolveModelCaps resolves a model's input capabilities from config overrides
// and the protocol manifest's declared referenceInputs.
func ResolveModelCaps(cfg *config.Config, providerID, modelID, protocolID string) modelcaps.Caps {
	var refs []string
	if adapter, err := LoadAdapter(protocolID, ""); err == nil {
		refs = adapter.Metadata().ReferenceInputs
	}
	return modelcaps.ResolveWithInputs(cfg, providerID, modelID, protocolID, refs)
}

func hasCapability(caps []protocol.Capability, want protocol.Capability) bool {
	for _, c := range caps {
		if c == want {
			return true
		}
	}
	return false
}

func joinCaps(caps []protocol.Capability) string {
	out := make([]string, 0, len(caps))
	for _, c := range caps {
		out = append(out, string(c))
	}
	return strings.Join(out, ",")
}

// ResolveTarget resolves provider + model from flags and config.
//
// Model identity is "<provider>/<model>" (canonical reference:
// "<provider>://<model>", which stays unambiguous when the model id itself
// contains slashes). A bare model name only works when it resolves
// unambiguously: an alias, a capability default, or exactly one configured
// provider that offers it. Ambiguity is an error listing candidates.
func ResolveTarget(cfg *config.Config, capability protocol.Capability, providerFlag, modelFlag string) (providerID, modelID string, err error) {
	providerFlag = strings.TrimSpace(providerFlag)
	modelFlag = strings.TrimSpace(modelFlag)
	if cfg == nil {
		cfg = &config.Config{}
	}
	// alias expansion
	if modelFlag != "" && !strings.Contains(modelFlag, "/") {
		if alias, ok := cfg.Models.Aliases[modelFlag]; ok {
			modelFlag = strings.TrimSpace(alias)
		}
	}
	// scheme reference "<provider>://<model>" (canonical, works with slashes in model ids)
	if schemeProvider, schemeModel, ok := SplitModelScheme(modelFlag); ok {
		if providerFlag != "" && providerFlag != schemeProvider {
			return "", "", fmt.Errorf("model reference provider %q does not match --provider %q", schemeProvider, providerFlag)
		}
		providerFlag, modelFlag = schemeProvider, schemeModel
	}
	// When --provider is explicit, --model is the provider's model id verbatim;
	// gateway model ids commonly contain "/" (e.g. "volcengine/doubao-seed-1-6").
	// Without --provider, a leading "<id>/" names a provider only when that
	// provider is configured; otherwise the whole string is tried as a model id.
	if providerFlag == "" && strings.Contains(modelFlag, "/") {
		parts := strings.SplitN(modelFlag, "/", 2)
		_, configured := cfg.Providers[parts[0]]
		if configured || (capability == protocol.CapabilityTranscription && IsLocalASRProvider(parts[0])) {
			providerFlag = parts[0]
			modelFlag = parts[1]
		}
	}
	if providerFlag == "" {
		if def := strings.TrimSpace(cfg.Models.Defaults[string(capability)]); def != "" {
			defProvider, defModel := splitTarget(def)
			if defProvider != "" {
				providerFlag = defProvider
				if modelFlag == "" {
					modelFlag = defModel
				}
			} else if modelFlag == "" {
				modelFlag = defModel
			}
		}
	}
	// Built-in local ASR: provider "local" (explicit flag, <local>://<model>
	// scheme, or models.defaults.transcription). It is not a configured provider.
	if providerFlag != "" && capability == protocol.CapabilityTranscription && IsLocalASRProvider(providerFlag) {
		if modelFlag == "" {
			modelFlag = localASRModelID
		}
		if !strings.EqualFold(modelFlag, localASRModelID) {
			return "", "", fmt.Errorf("unknown local ASR model %q (available: %s)", modelFlag, localASRModelID)
		}
		if !LocalASRAvailable() {
			return "", "", localASRNotInstalledErr()
		}
		return localASRProvider, localASRModelID, nil
	}
	if providerFlag != "" {
		p, ok := cfg.Providers[providerFlag]
		if !ok {
			return "", "", fmt.Errorf("provider %q is not configured (add it with `vivat provider add %s --protocol <protocol> --key <key>`)", providerFlag, providerFlag)
		}
		if p.Disabled {
			return "", "", fmt.Errorf("provider %q is disabled (re-enable with `vivat provider enable %s`)", providerFlag, providerFlag)
		}
		if modelFlag == "" {
			modelFlag = strings.TrimSpace(p.Defaults[string(capability)])
		}
		if modelFlag == "" && len(p.Models) == 1 {
			modelFlag = p.Models[0]
		}
		if modelFlag == "" {
			return "", "", fmt.Errorf("model is required: pass --model <id> (or <provider>://<model>, or set models.defaults.%s)", capability)
		}
		if p.ModelDisabled(modelFlag) {
			return "", "", fmt.Errorf("model %q is disabled on provider %q (re-enable with `vivat models enable %s://%s`)", modelFlag, providerFlag, providerFlag, modelFlag)
		}
		// A non-empty provider model allowlist also constrains explicit targets
		// (previously only bare-model discovery honoured it). An empty list means
		// the provider accepts any model id.
		if len(p.Models) > 0 {
			allowed := false
			for _, m := range p.Models {
				if m == modelFlag {
					allowed = true
					break
				}
			}
			if !allowed {
				return "", "", fmt.Errorf("model %q is not in provider %q's model list (%s) — add it with `vivat provider add %s --add-model %s` or clear the list with `--model`", modelFlag, providerFlag, strings.Join(p.Models, ", "), providerFlag, modelFlag)
			}
		}
		return providerFlag, modelFlag, nil
	}
	// No provider given: find providers that offer the model.
	if modelFlag == "" {
		// No default was configured. Built-in local ASR wins for transcription
		// when it is installed ("local default, cloud on request").
		if capability == protocol.CapabilityTranscription && LocalASRAvailable() {
			return localASRProvider, localASRModelID, nil
		}
		// Pick an unambiguous configured model for
		// this capability (provider default, or the provider's only model).
		type candidate struct{ provider, model string }
		var candidates []candidate
		ids := make([]string, 0, len(cfg.Providers))
		for id := range cfg.Providers {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			p := cfg.Providers[id]
			if p.Disabled {
				continue
			}
			proto := strings.TrimSpace(p.Protocol)
			if proto == "" {
				proto = id
			}
			if adapter, aerr := LoadAdapter(proto, capability); aerr != nil || adapter == nil {
				continue
			}
			model := strings.TrimSpace(p.Defaults[string(capability)])
			if model == "" && len(p.Models) == 1 {
				model = strings.TrimSpace(p.Models[0])
			}
			if model != "" && !p.ModelDisabled(model) {
				candidates = append(candidates, candidate{provider: id, model: model})
			}
		}
		switch len(candidates) {
		case 1:
			return candidates[0].provider, candidates[0].model, nil
		case 0:
			return "", "", fmt.Errorf("no %s model selected: pass --provider/--model or set models.defaults.%s%s", capability, capability, noModelHint(capability))
		default:
			options := make([]string, 0, len(candidates))
			for _, c := range candidates {
				options = append(options, c.provider+"/"+c.model)
			}
			return "", "", fmt.Errorf("no %s model selected: pass --provider/--model (available: %s) or set models.defaults.%s%s", capability, strings.Join(options, ", "), capability, noModelHint(capability))
		}
	}
	if capability == protocol.CapabilityTranscription && strings.EqualFold(modelFlag, localASRModelID) && LocalASRAvailable() {
		return localASRProvider, localASRModelID, nil
	}
	var candidates []string
	var disabledCandidates []string
	for id, p := range cfg.Providers {
		if len(p.Models) == 0 {
			continue
		}
		for _, m := range p.Models {
			if m == modelFlag {
				if p.Disabled || p.ModelDisabled(m) {
					disabledCandidates = append(disabledCandidates, id)
				} else {
					candidates = append(candidates, id)
				}
				break
			}
		}
	}
	sort.Strings(candidates)
	sort.Strings(disabledCandidates)
	switch len(candidates) {
	case 0:
		if len(disabledCandidates) > 0 {
			return "", "", fmt.Errorf("model %q is disabled on provider(s) %s (re-enable with `vivat models enable <provider>://%s`)", modelFlag, strings.Join(disabledCandidates, ", "), modelFlag)
		}
		return "", "", fmt.Errorf("no configured provider offers model %q for %s — use <provider>://<model> or add it to a provider's model list", modelFlag, capability)
	case 1:
		return candidates[0], modelFlag, nil
	default:
		return "", "", fmt.Errorf("ambiguous model %q: offered by %s — use <provider>://<model>", modelFlag, strings.Join(candidates, ", "))
	}
}

// SplitModelScheme parses a "<provider>://<model>" reference. The model id
// may contain slashes; the provider is everything before "://".
func SplitModelScheme(value string) (providerID, modelID string, ok bool) {
	s := strings.TrimSpace(value)
	i := strings.Index(s, "://")
	if i <= 0 || i+3 >= len(s) {
		return "", s, false
	}
	providerID = strings.TrimSpace(s[:i])
	modelID = strings.TrimSpace(s[i+3:])
	if providerID == "" || modelID == "" || strings.ContainsAny(providerID, `/\`) {
		return "", s, false
	}
	return providerID, modelID, true
}

func splitTarget(value string) (providerID, modelID string) {
	value = strings.TrimSpace(value)
	if p, m, ok := SplitModelScheme(value); ok {
		return p, m
	}
	if parts := strings.SplitN(value, "/", 2); len(parts) == 2 {
		return parts[0], parts[1]
	}
	return "", value
}

func providerFromConfig(cfg *config.Config, providerID string) (config.Provider, error) {
	p, ok := cfg.Providers[providerID]
	if !ok {
		return config.Provider{}, fmt.Errorf("provider %q is not configured", providerID)
	}
	return p, nil
}

// buildGenerationRequest maps the normalized request onto the protocol contract.
func buildGenerationRequest(req Request, adapter protocol.Adapter, baseURL string) protocol.GenerationRequest {
	gr := protocol.GenerationRequest{
		Capability:      req.Capability,
		Model:           req.Model,
		Prompt:          req.Prompt,
		Instructions:    req.Instructions,
		Images:          withKind(req.Images, "image"),
		Videos:          withKind(req.Videos, "video"),
		Audios:          withKind(req.Audios, "audio"),
		Subtitles:       withKind(req.Subtitles, "subtitle"),
		AspectRatio:     req.AspectRatio,
		Resolution:      req.Resolution,
		Quality:         req.Quality,
		Duration:        req.Duration,
		ImageCount:      req.ImageCount,
		VideoFPS:        req.VideoFPS,
		GenerateAudio:   req.GenerateAudio,
		Watermark:       req.Watermark,
		Operation:       req.Mode,
		ProviderOptions: req.ProviderOptions,
		ImageParameters: req.ImageParameters,
		Extra:           req.Extra,
		BaseURL:         baseURL,
		InterfaceType:   adapter.Metadata().ID,
		DryRun:          req.DryRun,
		Output: protocol.OutputOptions{
			Count:         req.ImageCount,
			Duration:      req.Duration,
			AspectRatio:   req.AspectRatio,
			Resolution:    req.Resolution,
			Quality:       req.Quality,
			GenerateAudio: req.GenerateAudio,
			Watermark:     req.Watermark,
		},
	}
	gr.Inputs = append(gr.Inputs, gr.Images...)
	gr.Inputs = append(gr.Inputs, gr.Videos...)
	gr.Inputs = append(gr.Inputs, gr.Audios...)
	gr.History = append(gr.History, withKindHistory(req.History)...)
	return gr
}

func withKindHistory(turns []protocol.RequestTurn) []protocol.RequestTurn {
	if len(turns) == 0 {
		return nil
	}
	out := make([]protocol.RequestTurn, len(turns))
	for i, turn := range turns {
		turn.Images = withKind(turn.Images, "image")
		turn.Videos = withKind(turn.Videos, "video")
		turn.Audios = withKind(turn.Audios, "audio")
		out[i] = turn
	}
	return out
}

func withKind(items []protocol.MediaReference, kind string) []protocol.MediaReference {
	out := make([]protocol.MediaReference, len(items))
	for i, item := range items {
		if item.Kind == "" {
			item.Kind = kind
		}
		if item.Order == 0 {
			item.Order = i
		}
		out[i] = item
	}
	return out
}

// normalizeTranscriptFormat validates Request.TranscriptFormat for the
// transcription capability: "" means both artifacts.
func normalizeTranscriptFormat(capability protocol.Capability, raw string) (string, error) {
	if capability != protocol.CapabilityTranscription {
		return "", nil
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "both", "all":
		return "both", nil
	case "text", "txt", "plain", "transcript":
		return "text", nil
	case "srt", "subtitle", "subtitles":
		return "srt", nil
	default:
		return "", fmt.Errorf("unsupported transcript format %q (use both | text | srt)", raw)
	}
}

// Run executes the request (or just plans it when DryRun is set).
//
// Every real (non-dry-run) generation attempt is recorded as a job before any
// provider call, including attempts that fail local preflight checks, so paid
// upstream work is never started without a durable record.
// collectInputAssets lists the local asset ids referenced as inputs (images,
// videos, audios, subtitles) so the job record can attribute results to the
// source media (transcript segments point at the source audio/video asset).
func collectInputAssets(req Request) []string {
	var out []string
	seen := map[string]bool{}
	add := func(refs []protocol.MediaReference) {
		for _, ref := range refs {
			if ref.Metadata == nil {
				continue
			}
			if id, _ := ref.Metadata[protocol.MediaAssetIDKey].(string); id != "" && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	add(req.Images)
	add(req.Videos)
	add(req.Audios)
	add(req.Subtitles)
	return out
}

func isVivatGatewayProtocol(protocolID string) bool {
	id := strings.ToLower(strings.TrimSpace(protocolID))
	return id == "vivat-api" || strings.HasPrefix(id, "vivat-api-")
}

func Run(ctx context.Context, cfg *config.Config, req Request) (*Result, error) {
	if err := ApplyRequestDefaults(cfg, &req); err != nil {
		return nil, err
	}
	home := config.Home()
	jobStore := jobs.NewStore(home)
	assetStore := assets.NewStore(home)
	var job jobs.Job
	fail := func(err error) (*Result, error) {
		if req.DryRun {
			return nil, err
		}
		finishJob(jobStore, &job, jobs.StatusFailed, err.Error(), nil, nil)
		return &Result{Job: &job, Status: protocol.StatusFailed}, err
	}
	if !req.DryRun {
		key := resolveIdempotencyKey(&req)
		jobID := strings.TrimSpace(req.JobID)
		if jobID == "" {
			jobID = jobs.NewID()
		}
		job = jobs.Job{
			ID:             jobID,
			Kind:           "generate",
			Capability:     string(req.Capability),
			Status:         jobs.StatusRunning,
			Provider:       req.ProviderID,
			Model:          req.Model,
			PromptChars:    len([]rune(req.Prompt)),
			Prompt:         truncatePrompt(req.Prompt),
			InputAssets:    collectInputAssets(req),
			CreatedAt:      time.Now().UTC(),
			PID:            os.Getpid(),
			Helper:         os.Getenv("VIVAT_GEN_HELPER") == "1",
			Trace:          req.Trace || trace.Enabled(),
			IdempotencyKey: key,
			Meta:           cloneMetaMap(req.Meta),
		}
		_ = jobStore.Save(job)
	}
	transcriptFormat, err := normalizeTranscriptFormat(req.Capability, req.TranscriptFormat)
	if err != nil {
		return fail(err)
	}
	// Built-in local ASR (SenseVoice-Small in the render host): resolved as
	// provider "local" — it has no adapter/config entry of its own.
	if req.Capability == protocol.CapabilityTranscription && IsLocalASRProvider(req.ProviderID) {
		return runLocalTranscription(ctx, req, transcriptFormat, jobStore, assetStore, &job)
	}
	p, err := providerFromConfig(cfg, req.ProviderID)
	if err != nil {
		return fail(err)
	}
	if p.Disabled {
		return fail(fmt.Errorf("provider %q is disabled (re-enable with `vivat provider enable %s`)", req.ProviderID, req.ProviderID))
	}
	if p.ModelDisabled(req.Model) {
		return fail(fmt.Errorf("model %q is disabled on provider %q (re-enable with `vivat models enable %s://%s`)", req.Model, req.ProviderID, req.ProviderID, req.Model))
	}
	protocolID := strings.TrimSpace(p.Protocol)
	if protocolID == "" {
		protocolID = req.ProviderID
	}
	adapter, err := LoadAdapter(protocolID, req.Capability)
	if err != nil {
		return fail(err)
	}
	md := adapter.Metadata()
	if !req.DryRun {
		job.Protocol = md.ID
		// Protocols that dedupe create on a host idempotency key always need
		// one; derive a stable per-job key when the caller did not supply one
		// so safe create retries and duplicate-submit protection work.
		if md.IdempotentCreate && strings.TrimSpace(job.IdempotencyKey) == "" {
			key := "vivat-" + job.ID
			job.IdempotencyKey = key
			if req.Extra == nil {
				req.Extra = map[string]any{}
			}
			req.Extra["idempotencyKey"] = key
		}
		_ = jobStore.Save(job)
	}
	baseURL := strings.TrimSpace(p.BaseURL)
	if baseURL == "" {
		baseURL = manifests.DefaultBaseURL(adapter.Metadata().ID)
	}
	if baseURL == "" {
		return fail(fmt.Errorf("provider %q has no base URL (set --base-url)", req.ProviderID))
	}
	provider := host.Provider{
		ID:         req.ProviderID,
		ProtocolID: adapter.Metadata().ID,
		BaseURL:    baseURL,
		APIKey:     p.APIKey,
		SecretKey:  p.SecretKey,
		Headers:    p.Headers,
	}
	// Existing Files API references carry server-side metadata; fetch it so
	// dry-run/quote can use width/height/duration for selector tiers without
	// re-uploading. Best-effort (remote/unavailable metadata stays unknown).
	annotateVivatFileMetadata(ctx, &req, baseURL, p.APIKey, md.ID)
	// Probe local/inline input references once and cache media metadata
	// (duration/resolution/aspect/fps/hasAudio) before materialization replaces
	// data URLs; pricing and manifest limit validation reuse it.
	annotateInputMediaMetadata(&req)
	if err := validateReferenceLimits(req, md); err != nil {
		return fail(err)
	}
	// Optional host-level preprocessing: strip audio tracks from inline video
	// references before building the request (SeedAudio TV2A/TAV2A otherwise
	// reproduces the original speech).
	if err := muteVideoRefs(ctx, &req); err != nil {
		return fail(err)
	}
	gr := buildGenerationRequest(req, adapter, baseURL)
	h := host.New()
	if job.Trace && !req.DryRun && job.ID != "" {
		if tl, terr := trace.New(trace.Path(home, job.ID)); terr == nil {
			h.SetTrace(tl)
			defer tl.Close()
		}
	}

	// Decide how reference media reaches the provider, per media kind.
	//
	// Protocol default (protocol.DefaultMediaTransport):
	//   1. native upload when the protocol declares an upload for that kind
	//      (Files API / asset library — no object storage involved);
	//   2. object-storage URL when the protocol requires public media URLs;
	//   3. inline data URL otherwise.
	// A provider instance may override it in providers.<id>.transport (keys
	// <kind> or "media"; values protocol | inline | url | upload) — e.g. a
	// third-party gateway that lacks the upstream's Files API is pinned to url
	// or inline. Every reference is annotated with its resolved transport so
	// host.uploadMedia only runs the native upload for "upload" references.
	transports := make(map[string]string, len(protocol.MediaKinds))
	for _, kind := range protocol.MediaKinds {
		decision, derr := protocol.ResolveMediaTransport(p.Transport, md, kind)
		if derr != nil {
			return fail(fmt.Errorf("provider %s: %w", req.ProviderID, derr))
		}
		transports[kind] = decision
	}
	for _, group := range []struct {
		kind string
		refs []protocol.MediaReference
	}{
		{"image", req.Images}, {"video", req.Videos}, {"audio", req.Audios}, {"subtitle", req.Subtitles},
	} {
		for i := range group.refs {
			ref := &group.refs[i]
			if ref.Kind == "" {
				ref.Kind = group.kind
			}
			if ref.Metadata == nil {
				ref.Metadata = map[string]any{}
			}
			ref.Metadata[protocol.MediaTransportKey] = transports[group.kind]
		}
	}
	inlineByKind := map[string]int{
		"image":    countInlineRefs(req.Images),
		"video":    countInlineRefs(req.Videos),
		"audio":    countInlineRefs(req.Audios),
		"subtitle": countInlineRefs(req.Subtitles),
	}
	urlInline := 0
	for _, kind := range protocol.MediaKinds {
		if transports[kind] == protocol.MediaTransportURL {
			urlInline += inlineByKind[kind]
		}
	}
	materializeNote := ""
	if urlInline > 0 {
		if req.DryRun {
			materializeNote = fmt.Sprintf("media transport url (%s): %d inline reference(s) would be uploaded to object storage on demand before sending", md.ID, urlInline)
		} else {
			// Route by provider type, independent of storage.backend:
			//   official vivat-api gateway → Files API file id (vivat_file://)
			//   third-party provider       → the USER's own OSS URL (storage.oss)
			up, throughGateway, merr := materialize.NewForProvider(cfg, md.ID, baseURL, p.APIKey)
			if merr != nil {
				if materialize.IsOfficialGatewayProvider(md.ID) {
					return fail(fmt.Errorf("media transport url (%s) needs the official Files API file id for %d inline reference(s) but %w", md.ID, urlInline, merr))
				}
				if protocol.SeedAudioVideoRequiresPublicURL(md.ID) {
					return fail(fmt.Errorf("media transport url (%s): Seed Audio video input only accepts public URLs for %d inline reference(s) but %w — third-party providers need your own storage.oss; pass an http(s) URL as the video reference", md.ID, urlInline, merr))
				}
				return fail(fmt.Errorf("media transport url (%s) needs your own object storage (storage.oss) for %d inline reference(s) but %w — official providers use file ids; alternatively pin the provider to another transport: vivat config set providers.%s.transport.<kind> upload|inline", md.ID, urlInline, merr, req.ProviderID))
			}
			if err := materializeRefs(ctx, up, &req, throughGateway); err != nil {
				return fail(fmt.Errorf("media transport url (%s): %w", md.ID, err))
			}
			gr = buildGenerationRequest(req, adapter, baseURL)
		}
	}

	// Inline payloads travel base64-encoded inside the request body; check the
	// budget before any upload or send so an oversized reference fails locally
	// instead of as a provider 413/400. --dry-run only reports it as a note.
	inlineProblem := inlineBudgetProblem(req, md, transports)
	if inlineProblem != "" && !req.DryRun {
		return fail(fmt.Errorf("%s", inlineProblem))
	}

	if req.DryRun {
		spec, err := adapter.BuildCreate(ctx, protocol.RequestContext{BaseURL: baseURL, Request: gr})
		if err != nil {
			return nil, err
		}
		url, err := host.ResolveRequestURL(baseURL, spec)
		if err != nil {
			return nil, err
		}
		plan := &Plan{
			Provider:        req.ProviderID,
			Protocol:        md.ID,
			Model:           req.Model,
			Capability:      string(req.Capability),
			Mode:            req.Mode,
			Method:          spec.Method,
			URL:             host.MaskURL(url),
			ContentType:     spec.ContentType,
			Body:            summarizeValue(spec.Body),
			Headers:         spec.Headers,
			MediaTransports: transports,
		}
		if req.Mode != "" {
			note := "mode " + req.Mode
			if len(req.modeApplied) > 0 {
				note += " applied: " + strings.Join(req.modeApplied, ", ")
			}
			plan.Notes = append(plan.Notes, note)
		}
		if materializeNote != "" {
			plan.Notes = append(plan.Notes, materializeNote)
		}
		if inlineProblem != "" {
			plan.Notes = append(plan.Notes, inlineProblem)
		}
		if req.Capability == protocol.CapabilityAudio && req.Duration > 0 && !protocolSupportsDuration(md) {
			plan.Notes = append(plan.Notes, fmt.Sprintf("protocol %s has no duration field: the upstream output length is model-decided; --duration %ds will be applied by trimming the returned audio locally (mp3) after generation", md.ID, req.Duration))
		}
		if len(req.ProviderOptions) > 0 {
			namespaces := make([]string, 0, len(req.ProviderOptions))
			for ns := range req.ProviderOptions {
				namespaces = append(namespaces, ns)
			}
			sort.Strings(namespaces)
			for _, ns := range namespaces {
				if ns != md.ID {
					plan.Notes = append(plan.Notes, fmt.Sprintf("providerOptions namespace %q does not match protocol %q and will be ignored (use --opt %s.<key>=<value>)", ns, md.ID, md.ID))
				}
			}
		}
		for _, group := range []struct {
			kind string
			refs []protocol.MediaReference
		}{
			{"image", req.Images}, {"video", req.Videos}, {"audio", req.Audios}, {"subtitle", req.Subtitles},
		} {
			if transports[group.kind] != protocol.MediaTransportUpload || len(group.refs) == 0 {
				continue
			}
			note := fmt.Sprintf("%s references (%d) use the protocol's native upload", group.kind, len(group.refs))
			if flow := md.UploadFlow(); flow != "" {
				note += " (flow " + flow + ")"
			} else if uploader, ok := adapter.(protocol.MediaUploadAdapter); ok {
				if uspec, uerr := uploader.BuildUpload(ctx, protocol.RequestContext{BaseURL: baseURL, Request: gr}, group.refs[0]); uerr == nil {
					note += " → " + uspec.Method + " " + uspec.Path
				}
			}
			plan.Notes = append(plan.Notes, note)
		}
		plan.Quote = computeQuote(req, adapter, time.Now())
		return &Result{DryRun: true, Plan: plan}, nil
	}

	// Pre-execution quote: record it on the job and enforce --max-cost before
	// any upstream call is made.
	quote, priceSnapshot := computeQuoteWithSnapshot(req, adapter, time.Now())
	if err := checkBudget(quote, req.MaxCostMicros, req.MaxCostCurrency, pricing.LoadRates(config.Home())); err != nil {
		return fail(err)
	}
	if quote != nil {
		job.Quote = quote
		if priceSnapshot != nil {
			job.PriceSnapshot = priceSnapshot
		}
		_ = jobStore.Save(job)
	}

	finish := func(status, errMsg string, assetList []assets.Asset, usage map[string]any) {
		finishJob(jobStore, &job, status, errMsg, assetList, usage)
	}
	progress := stageProgress(jobStore, &job, req.Progress)
	onTaskID := func(taskID, resultID string) {
		job.RemoteTaskID = taskID
		job.ResultID = resultID
		env := resumeData{
			ProviderID: req.ProviderID, Protocol: adapter.Metadata().ID,
			Capability: string(req.Capability), Model: req.Model,
			TranscriptFormat: transcriptFormat, Request: sanitizeGenerationRequest(gr),
		}
		if data, merr := json.Marshal(env); merr == nil {
			job.Resume = data
		}
		_ = jobStore.Save(job)
	}

	outcome, err := h.Execute(ctx, provider, adapter, gr, host.Options{
		PollInterval: req.PollInterval,
		Timeout:      req.Timeout,
		Progress:     progress,
		OnTaskID:     onTaskID,
	})
	if err != nil {
		finish(jobs.StatusFailed, err.Error(), nil, nil)
		return &Result{Job: &job, Status: protocol.StatusFailed}, err
	}
	return completeOutcome(ctx, h, assetStore, jobStore, &job, req, adapter, outcome, transcriptFormat)
}

// resolveIdempotencyKey normalizes Request.IdempotencyKey (and an explicit
// Extra["idempotencyKey"]) into the value carried by the request. "auto"
// derives a stable key from the request content so a retry of the same inputs
// reuses the same provider cache / idempotency key.
func resolveIdempotencyKey(req *Request) string {
	key := strings.TrimSpace(req.IdempotencyKey)
	if key == "" && req.Extra != nil {
		if s, ok := req.Extra["idempotencyKey"].(string); ok {
			key = strings.TrimSpace(s)
		}
	}
	if strings.EqualFold(key, "auto") {
		key = requestContentKey(*req)
	}
	if key != "" {
		if req.Extra == nil {
			req.Extra = map[string]any{}
		}
		req.Extra["idempotencyKey"] = key
	}
	return key
}

// requestContentKey hashes the semantic request inputs into a stable
// idempotency/cache key. Media references are hashed by identity and payload;
// the idempotencyKey field itself is excluded.
func requestContentKey(req Request) string {
	refDigests := func(refs []protocol.MediaReference) []string {
		out := make([]string, 0, len(refs))
		for _, r := range refs {
			h := sha256.New()
			fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%d\x00%v\x00%v",
				r.ID, r.URL, r.DataURL, r.Kind, r.Role, r.MIMEType, r.Name, r.Order, r.Weight, r.Ephemeral)
			for k, v := range r.Metadata {
				if k == protocol.MediaTransportKey {
					continue
				}
				fmt.Fprintf(h, "\x00%s=%v", k, v)
			}
			out = append(out, hex.EncodeToString(h.Sum(nil)))
		}
		return out
	}
	historyDigests := func(turns []protocol.RequestTurn) []string {
		out := make([]string, 0, len(turns))
		for _, turn := range turns {
			h := sha256.New()
			fmt.Fprintf(h, "%s\x00%s", turn.Role, turn.Prompt)
			for _, group := range [][]string{
				refDigests(turn.Images), refDigests(turn.Videos), refDigests(turn.Audios),
			} {
				fmt.Fprintf(h, "\x00%s", strings.Join(group, ","))
			}
			out = append(out, hex.EncodeToString(h.Sum(nil)))
		}
		return out
	}
	extra := make(map[string]any, len(req.Extra))
	for k, v := range req.Extra {
		if k == "idempotencyKey" {
			continue
		}
		extra[k] = v
	}
	canonical := struct {
		Capability      string
		ProviderID      string
		Model           string
		Prompt          string
		Instructions    string
		History         []string
		Images          []string
		Videos          []string
		Audios          []string
		Subtitles       []string
		AspectRatio     string
		Resolution      string
		Quality         string
		Duration        int
		ImageCount      int
		VideoFPS        float64
		GenerateAudio   *bool
		Watermark       bool
		Mode            string
		ProviderOptions map[string]map[string]any
		ImageParameters map[string]any
		Extra           map[string]any
	}{
		Capability: string(req.Capability), ProviderID: req.ProviderID, Model: req.Model,
		Prompt: req.Prompt, Instructions: req.Instructions, History: historyDigests(req.History),
		Images: refDigests(req.Images), Videos: refDigests(req.Videos),
		Audios: refDigests(req.Audios), Subtitles: refDigests(req.Subtitles),
		AspectRatio: req.AspectRatio, Resolution: req.Resolution, Quality: req.Quality,
		Duration: req.Duration, ImageCount: req.ImageCount, VideoFPS: req.VideoFPS,
		GenerateAudio: req.GenerateAudio, Watermark: req.Watermark, Mode: req.Mode,
		ProviderOptions: req.ProviderOptions, ImageParameters: req.ImageParameters, Extra: extra,
	}
	data, _ := json.Marshal(canonical)
	sum := sha256.Sum256(data)
	return "vivat-" + hex.EncodeToString(sum[:16])
}

// finishJob records a terminal state on the job and persists it.
func finishJob(jobStore *jobs.Store, job *jobs.Job, status, errMsg string, assetList []assets.Asset, usage map[string]any) {
	job.Status = status
	job.Error = errMsg
	job.Usage = usage
	for _, a := range assetList {
		job.Assets = append(job.Assets, a.ID)
	}
	now := time.Now().UTC()
	job.FinishedAt = &now
	_ = jobStore.Save(*job)
}

// stageProgress returns a host progress callback that persists the stage on the
// job (throttled for repeated stages) and forwards to the caller's callback.
func stageProgress(jobStore *jobs.Store, job *jobs.Job, forward func(string)) func(string) {
	lastStage := ""
	var lastAt time.Time
	return func(stage string) {
		if stage == lastStage && time.Since(lastAt) < 3*time.Second {
			return
		}
		lastStage, lastAt = stage, time.Now()
		job.Stage = stage
		_ = jobStore.Save(*job)
		if forward != nil {
			forward(stage)
		}
	}
}

// completeOutcome stores a successful outcome's media/text into the asset
// library and finishes the job. Shared by Run and Resume.
func completeOutcome(ctx context.Context, h *host.Host, assetStore *assets.Store, jobStore *jobs.Store, job *jobs.Job, req Request, adapter protocol.Adapter, outcome *host.Outcome, transcriptFormat string) (*Result, error) {
	src := assets.Source{Kind: "generate", Provider: req.ProviderID, Protocol: adapter.Metadata().ID, Model: req.Model, JobID: job.ID, Prompt: truncatePrompt(req.Prompt)}
	finish := func(status, errMsg string, assetList []assets.Asset, usage map[string]any) {
		if status == jobs.StatusSucceeded {
			job.Billing = computeBilling(req, adapter, job, usage, assetList)
		}
		finishJob(jobStore, job, status, errMsg, assetList, usage)
	}
	stored := make([]assets.Asset, 0, 4)
	// store downloads one media group into the asset library. preferDeclared
	// makes ref.MIMEType win over the HTTP Content-Type — subtitle downloads
	// often come back as text/plain while the protocol mapping already knows
	// the file is an SRT (application/x-subrip).
	var files []string
	var notes []string
	// Music models (e.g. minimax-music) have no duration field upstream; when the
	// caller asked for --duration we trim the returned audio locally and say so.
	trimAudioTo := 0
	if req.Capability == protocol.CapabilityAudio && req.Duration > 0 && !protocolSupportsDuration(adapter.Metadata()) {
		trimAudioTo = req.Duration
	}
	storeWith := func(refs []protocol.MediaReference, preferDeclared bool, source assets.Source) error {
		for _, ref := range refs {
			data, mimeType, err := h.ReferenceBytes(ctx, ref)
			if err != nil {
				return err
			}
			if (preferDeclared && ref.MIMEType != "") || mimeType == "" {
				mimeType = ref.MIMEType
			}
			if trimAudioTo > 0 && ref.Kind == "audio" {
				trimmed, outMime, original, did, terr := trimAudioBytes(ctx, data, mimeType, trimAudioTo)
				if terr != nil {
					notes = append(notes, fmt.Sprintf("requested %ds but protocol %s has no duration field and the local trim failed: %v (kept the full output)", trimAudioTo, adapter.Metadata().ID, terr))
				} else if did {
					data, mimeType = trimmed, outMime
					notes = append(notes, fmt.Sprintf("requested %ds: protocol %s has no duration field — upstream returned %.1fs, trimmed locally to %ds (mp3)", trimAudioTo, adapter.Metadata().ID, original, trimAudioTo))
				}
			}
			if req.NoAssets {
				outDir := strings.TrimSpace(req.OutputDir)
				if outDir == "" {
					continue
				}
				if mkerr := os.MkdirAll(outDir, 0o700); mkerr != nil {
					return mkerr
				}
				ext := assets.ExtForMime(mimeType)
				if ext == "" {
					ext = ".bin"
				}
				dst := filepath.Join(outDir, fmt.Sprintf("output-%d%s", len(files), ext))
				if werr := os.WriteFile(dst, data, 0o600); werr != nil {
					return werr
				}
				files = append(files, dst)
				continue
			}
			refSource := source
			if ref.Kind == "audio" && refSource.Name == "" && ref.Metadata != nil {
				if trackType, _ := ref.Metadata["type"].(string); strings.TrimSpace(trackType) != "" {
					refSource.Name = strings.TrimSpace(trackType)
				}
			}
			asset, err := assetStore.PutBytes(data, mimeType, refSource)
			if err != nil {
				return err
			}
			stored = append(stored, asset)
		}
		return nil
	}
	store := func(refs []protocol.MediaReference, preferDeclared bool) error {
		return storeWith(refs, preferDeclared, src)
	}
	var transcription *protocol.TranscriptionResult
	transcriptText := ""
	if outcome.Result != nil {
		for _, group := range [][]protocol.MediaReference{outcome.Result.Images, outcome.Result.Videos, outcome.Result.Audios} {
			if err := store(group, false); err != nil {
				finish(jobs.StatusFailed, err.Error(), stored, outcome.Usage)
				return &Result{Job: job, Assets: stored, Status: protocol.StatusFailed}, err
			}
		}
		if err := store(outcome.Result.Subtitles, true); err != nil {
			finish(jobs.StatusFailed, err.Error(), stored, outcome.Usage)
			return &Result{Job: job, Assets: stored, Status: protocol.StatusFailed}, err
		}
		if len(outcome.Result.SubtitlesSource) > 0 {
			sourceSrc := src
			sourceSrc.Name = "subtitles_source"
			if err := storeWith(outcome.Result.SubtitlesSource, true, sourceSrc); err != nil {
				finish(jobs.StatusFailed, err.Error(), stored, outcome.Usage)
				return &Result{Job: job, Assets: stored, Status: protocol.StatusFailed}, err
			}
		}
		// A transcription manifest may expose both response.text and timed segments
		// (e.g. response.segments + textPaths). The transcription block
		// below writes the text and SRT assets, so storing Result.Text here would
		// duplicate the transcript (and ignore --format srt).
		if outcome.Result.Text != "" && outcome.Result.Transcription == nil && !req.NoAssets {
			asset, err := assetStore.PutBytes([]byte(outcome.Result.Text), "text/plain; charset=utf-8", src)
			if err != nil {
				finish(jobs.StatusFailed, err.Error(), stored, outcome.Usage)
				return &Result{Job: job, Assets: stored, Status: protocol.StatusFailed}, err
			}
			stored = append(stored, asset)
		}
		if tr := outcome.Result.Transcription; tr != nil {
			transcription = tr
			cues := make([]subtitles.Cue, 0, len(tr.Segments))
			for _, seg := range tr.Segments {
				cues = append(cues, subtitles.Cue{StartMs: seg.StartMs, EndMs: seg.EndMs, Text: seg.Text})
			}
			transcriptText = subtitles.PlainText(cues)
			if transcriptFormat != "srt" && transcriptText != "" && !req.NoAssets {
				asset, err := assetStore.PutBytes([]byte(transcriptText), "text/plain; charset=utf-8", src)
				if err != nil {
					finish(jobs.StatusFailed, err.Error(), stored, outcome.Usage)
					return &Result{Job: job, Assets: stored, Status: protocol.StatusFailed}, err
				}
				stored = append(stored, asset)
			}
			if transcriptFormat != "text" {
				if srt := subtitles.FormatSRT(cues); srt != "" && !req.NoAssets {
					asset, err := assetStore.PutBytes([]byte(srt), assets.MimeSRT, src)
					if err != nil {
						finish(jobs.StatusFailed, err.Error(), stored, outcome.Usage)
						return &Result{Job: job, Assets: stored, Status: protocol.StatusFailed}, err
					}
					stored = append(stored, asset)
				}
			}
		}
	}
	out := &Result{Status: outcome.Status, Assets: stored, Files: files, Usage: outcome.Usage, Transcription: transcription, Outputs: BuildOutputs(stored), Notes: notes}
	if outcome.Result != nil {
		out.Text = outcome.Result.Text
		out.Reasoning = outcome.Result.Reasoning
		out.Metadata = outcome.Result.Metadata
	}
	if out.Text == "" {
		out.Text = transcriptText
	}
	// Persist the result payload in the same job save that marks the job
	// succeeded, so a waiter never observes succeeded with an empty Result.
	if data, merr := json.Marshal(map[string]any{
		"status":        out.Status,
		"text":          out.Text,
		"reasoning":     out.Reasoning,
		"transcription": out.Transcription,
		"usage":         out.Usage,
		"metadata":      out.Metadata,
		"notes":         out.Notes,
		"outputs":       out.Outputs,
		"files":         out.Files,
	}); merr == nil {
		job.Result = data
	}
	finish(jobs.StatusSucceeded, "", stored, outcome.Usage)
	out.Job = job
	if !req.NoAssets && out.Status == protocol.StatusSucceeded && len(stored) > 0 {
		indexbg.TriggerIfEnabled(config.Home())
	}
	return out, nil
}

// summarizeValue produces a compact, secret-free preview of a request body:
// data URLs and long strings are truncated.
func summarizeValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for k, v := range typed {
			out[k] = summarizeValue(v)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, v := range typed {
			out[i] = summarizeValue(v)
		}
		return out
	case string:
		if strings.HasPrefix(typed, "data:") {
			if header, body, ok := strings.Cut(typed, ","); ok {
				return fmt.Sprintf("%s,…(%d base64 chars)", header, len(body))
			}
		}
		if len([]rune(typed)) > 200 {
			runes := []rune(typed)
			return string(runes[:200]) + "…"
		}
		return typed
	default:
		return typed
	}
}

// decodeDataURLBytes is kept here for tests that need to inspect a data URL.
func decodeDataURLBytes(value string) ([]byte, error) {
	_, body, ok := strings.Cut(value, ",")
	if !ok {
		return nil, errors.New("not a data URL")
	}
	return base64.StdEncoding.DecodeString(body)
}

var _ = json.Marshal

type resumeData struct {
	ProviderID       string                     `json:"providerId"`
	Protocol         string                     `json:"protocol"`
	Capability       string                     `json:"capability"`
	Model            string                     `json:"model"`
	TranscriptFormat string                     `json:"transcriptFormat,omitempty"`
	Request          protocol.GenerationRequest `json:"request"`
}

// sanitizeGenerationRequest returns a copy of the request safe to persist for
// resume: media payloads (paths, data URLs, remote URLs) are dropped — poll
// builders only read roles, counts and request options — while prompt,
// provider options and extra fields are kept.
func sanitizeGenerationRequest(gr protocol.GenerationRequest) protocol.GenerationRequest {
	out := gr
	out.Images = sanitizeRefs(gr.Images)
	out.Videos = sanitizeRefs(gr.Videos)
	out.Audios = sanitizeRefs(gr.Audios)
	out.Subtitles = sanitizeRefs(gr.Subtitles)
	out.Inputs = sanitizeRefs(gr.Inputs)
	out.Messages = nil
	out.History = nil
	return out
}

func sanitizeRefs(refs []protocol.MediaReference) []protocol.MediaReference {
	if len(refs) == 0 {
		return nil
	}
	out := make([]protocol.MediaReference, len(refs))
	for i, ref := range refs {
		ref.URL = ""
		ref.DataURL = ""
		out[i] = ref
	}
	return out
}

// ResumeOptions configures Resume.
type ResumeOptions struct {
	PollInterval time.Duration
	Timeout      time.Duration
	Progress     func(string)
}

// Resume continues polling a generation job after a restart (or after the
// original process timed out): it uses the recorded upstream task id and the
// persisted resume context, never sends a new create request, stores whatever
// the task returns into the asset library and finishes the job record.
func Resume(ctx context.Context, cfg *config.Config, jobID string, opts ResumeOptions) (*Result, error) {
	home := config.Home()
	jobStore := jobs.NewStore(home)
	assetStore := assets.NewStore(home)
	job, err := jobStore.Load(jobID)
	if err != nil {
		return nil, err
	}
	switch job.Status {
	case jobs.StatusSucceeded:
		return nil, fmt.Errorf("job %s already succeeded", jobID)
	case jobs.StatusCanceled:
		return nil, fmt.Errorf("job %s was canceled", jobID)
	}
	if strings.TrimSpace(job.RemoteTaskID) == "" || len(job.Resume) == 0 {
		return nil, fmt.Errorf("job %s has no remote task to resume (it never reached the provider, or predates resume tracking)", jobID)
	}
	var env resumeData
	if err := json.Unmarshal(job.Resume, &env); err != nil {
		return nil, fmt.Errorf("job %s: resume context is invalid: %w", jobID, err)
	}
	p, err := providerFromConfig(cfg, env.ProviderID)
	if err != nil {
		return nil, fmt.Errorf("job %s: %w", jobID, err)
	}
	capability := protocol.Capability(env.Capability)
	if capability == "" {
		capability = protocol.Capability(job.Capability)
	}
	protocolID := strings.TrimSpace(env.Protocol)
	if protocolID == "" {
		protocolID = strings.TrimSpace(p.Protocol)
	}
	if protocolID == "" {
		protocolID = env.ProviderID
	}
	adapter, err := LoadAdapter(protocolID, capability)
	if err != nil {
		return nil, fmt.Errorf("job %s: %w", jobID, err)
	}
	baseURL := strings.TrimSpace(p.BaseURL)
	if baseURL == "" {
		baseURL = manifests.DefaultBaseURL(adapter.Metadata().ID)
	}
	if baseURL == "" {
		return nil, fmt.Errorf("provider %q has no base URL (set --base-url)", env.ProviderID)
	}
	provider := host.Provider{
		ID: env.ProviderID, ProtocolID: adapter.Metadata().ID, BaseURL: baseURL,
		APIKey: p.APIKey, SecretKey: p.SecretKey, Headers: p.Headers,
	}
	request := env.Request
	request.Capability = capability
	if env.Model != "" {
		request.Model = env.Model
	}
	if request.Model == "" {
		request.Model = job.Model
	}
	transcriptFormat, nerr := normalizeTranscriptFormat(capability, env.TranscriptFormat)
	if nerr != nil {
		return nil, nerr
	}
	job.Status = jobs.StatusRunning
	job.PID = os.Getpid()
	job.Helper = false // resume runs in the calling process, not the original helper
	job.Error = ""
	job.FinishedAt = nil
	if serr := jobStore.Save(job); serr != nil {
		if errors.Is(serr, jobs.ErrJobCanceled) {
			return nil, fmt.Errorf("job %s was canceled", jobID)
		}
		return nil, serr
	}
	progress := stageProgress(jobStore, &job, opts.Progress)
	onTaskID := func(taskID, resultID string) {
		if taskID != "" {
			job.RemoteTaskID = taskID
		}
		job.ResultID = resultID
		_ = jobStore.Save(job)
	}
	h := host.New()
	if (job.Trace || trace.Enabled()) && job.ID != "" {
		if tl, terr := trace.Append(trace.Path(home, job.ID)); terr == nil {
			h.SetTrace(tl)
			defer tl.Close()
		}
	}
	outcome, err := h.Resume(ctx, provider, adapter, request, job.RemoteTaskID, job.ResultID, host.Options{
		PollInterval: opts.PollInterval, Timeout: opts.Timeout, Progress: progress, OnTaskID: onTaskID,
	})
	if err != nil {
		finishJob(jobStore, &job, jobs.StatusFailed, err.Error(), nil, nil)
		return &Result{Job: &job, Status: protocol.StatusFailed}, err
	}
	return completeOutcome(ctx, h, assetStore, jobStore, &job, Request{
		Capability: capability, ProviderID: env.ProviderID, Model: request.Model,
		TranscriptFormat: transcriptFormat,
	}, adapter, outcome, transcriptFormat)
}

// Cancel cancels a generation job: it asks the provider to cancel the remote
// task when the protocol supports it (best effort) and marks the job canceled.
func Cancel(ctx context.Context, cfg *config.Config, jobID string) (*jobs.Job, error) {
	home := config.Home()
	jobStore := jobs.NewStore(home)
	jobID = strings.TrimSpace(jobID)
	already := false
	var target jobs.Job
	job, err := jobStore.Update(jobID, func(j *jobs.Job) error {
		switch j.Status {
		case jobs.StatusSucceeded:
			return fmt.Errorf("job %s already succeeded", jobID)
		case jobs.StatusCanceled:
			already = true
			target = *j
			return nil
		}
		now := time.Now().UTC()
		j.Status = jobs.StatusCanceled
		j.FinishedAt = &now
		target = *j
		return nil
	})
	if err != nil {
		return nil, err
	}
	if already {
		return &job, nil
	}
	// The record is canceled under the job lock first, so a helper that
	// finishes later can no longer turn it back into succeeded/failed. Ask the
	// provider to stop the remote task when the protocol supports it.
	if target.RemoteTaskID != "" && len(target.Resume) > 0 {
		var env resumeData
		if json.Unmarshal(target.Resume, &env) == nil {
			if p, perr := providerFromConfig(cfg, env.ProviderID); perr == nil {
				capability := protocol.Capability(env.Capability)
				if capability == "" {
					capability = protocol.Capability(target.Capability)
				}
				protocolID := strings.TrimSpace(env.Protocol)
				if protocolID == "" {
					protocolID = strings.TrimSpace(p.Protocol)
				}
				if protocolID == "" {
					protocolID = env.ProviderID
				}
				if adapter, aerr := LoadAdapter(protocolID, capability); aerr == nil {
					baseURL := strings.TrimSpace(p.BaseURL)
					if baseURL == "" {
						baseURL = manifests.DefaultBaseURL(adapter.Metadata().ID)
					}
					if baseURL != "" {
						provider := host.Provider{
							ID: env.ProviderID, ProtocolID: adapter.Metadata().ID, BaseURL: baseURL,
							APIKey: p.APIKey, SecretKey: p.SecretKey, Headers: p.Headers,
						}
						h := host.New()
						_, _ = h.Cancel(ctx, provider, adapter, env.Request, target.RemoteTaskID, target.ResultID)
					}
				}
			}
		}
	}
	// A non-stream vivat gateway request is detached from the client
	// connection: canceling the local helper only stops local waiting; the
	// gateway may still complete the in-flight request and charge actual usage.
	// Record that honestly instead of claiming a free cancel.
	if target.RemoteTaskID == "" && target.Provider != "" {
		protocolID := strings.TrimSpace(target.Protocol)
		if protocolID == "" {
			if p, ok := cfg.Providers[target.Provider]; ok {
				protocolID = strings.TrimSpace(p.Protocol)
				if protocolID == "" {
					protocolID = target.Provider
				}
			}
		}
		if isVivatGatewayProtocol(protocolID) {
			note := "gateway request is detached: local cancel stops only the helper/wait; the gateway may still complete the in-flight non-stream request and charge actual usage"
			if updated, uerr := jobStore.Update(jobID, func(j *jobs.Job) error {
				j.CancelNote = note
				return nil
			}); uerr == nil {
				job = updated
			}
		}
	}
	// Stop the detached helper still running the request (only helper jobs
	// carry helper=true; an in-process MCP/serve job must not be killed).
	// The canceled record stays canceled regardless of what the helper writes.
	if target.Helper && target.PID > 0 && target.PID != os.Getpid() {
		if p, perr := os.FindProcess(target.PID); perr == nil {
			_ = p.Kill()
		}
	}
	return &job, nil
}

// cloneMetaMap copies a job metadata map so a request and its job record do
// not share storage.
func cloneMetaMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
