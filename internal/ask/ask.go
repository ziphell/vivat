// Package ask implements vivat's cloud-only secondary-model subtask door:
// text prompts over text files and images with
// optional immutable thread continuation shared with understand (internal/
// llmthread). No local models and no masking; results are text + refs only.
package ask

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/llmthread"
	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/modelcaps"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/surface"
)

const (
	maxTextPerFile = 120_000
	maxTextTotal   = 300_000
)

// FileSpec is a text attachment, optionally limited to a 1-based line range.
type FileSpec struct {
	Path      string
	StartLine int
	EndLine   int
}

// Options configures one ask call.
type Options struct {
	Prompt   string
	System   string
	Thread   string
	Provider string
	Model    string
	Images   []string
	Files    []FileSpec
	Timeout  time.Duration
	// Temperature is sent as the request's temperature (protocol Extra). nil
	// keeps the provider's default; 0 asks for the most deterministic sampling
	// the provider offers (used by the story leak / persona scans so a gate
	// does not flip between runs).
	Temperature *float64
	Progress    func(stage string)
}

// Result is the outcome of one ask call.
type Result struct {
	Text         string         `json:"text"`
	Facts        string         `json:"facts,omitempty"`
	Thread       string         `json:"thread,omitempty"`
	ParentThread string         `json:"parentThread,omitempty"`
	Provider     string         `json:"provider,omitempty"`
	Model        string         `json:"model,omitempty"`
	Assets       []assets.Asset `json:"assets,omitempty"`
	Job          *jobs.Job      `json:"job,omitempty"`
	Usage        map[string]any `json:"usage,omitempty"`
	// Reused is true when the result content matched an existing content-addressed
	// asset (assets[0].source then points at the earlier job); ReusedAssets lists
	// those asset ids so callers do not mistake them for this job's output.
	Reused       bool     `json:"reused,omitempty"`
	ReusedAssets []string `json:"reusedAssets,omitempty"`
}

// Run executes one ask call (fresh or thread follow-up).
func Run(ctx context.Context, cfg *config.Config, opts Options) (*Result, error) {
	if cfg == nil {
		cfg = &config.Config{}
	}
	progress := func(stage string) {
		if opts.Progress != nil {
			opts.Progress(stage)
		}
	}
	if strings.TrimSpace(opts.Thread) != "" {
		return runThread(ctx, cfg, opts, progress)
	}
	if strings.TrimSpace(opts.Prompt) == "" {
		return nil, fmt.Errorf("prompt is required")
	}
	providerID, modelID, err := resolveTarget(cfg, protocol.CapabilityText, opts.Provider, opts.Model)
	if err != nil {
		return nil, err
	}
	proto := cfg.Providers[providerID].Protocol
	if proto == "" {
		proto = providerID
	}
	caps := gen.ResolveModelCaps(cfg, providerID, modelID, proto)
	attachments, err := buildAttachments(opts, caps)
	if err != nil {
		return nil, err
	}
	images := imageRefsOf(attachments)
	res, err := callModel(ctx, cfg, providerID, modelID, opts.System, opts.Prompt, attachments, images, opts.Timeout, opts.Temperature, progress)
	if err != nil {
		return res, err
	}
	id := llmthread.NewID("llm")
	m := &llmthread.Manifest{
		ID: id, Prefix: "llm", Engine: "vivat-ask",
		Provider: providerID, Model: modelID, SystemPrompt: opts.System,
		History: []llmthread.Turn{{Question: opts.Prompt, Answer: res.Text, Attachments: attachments}},
	}
	if serr := llmthread.Save(m); serr == nil {
		res.Thread = id
	}
	return res, nil
}

func runThread(ctx context.Context, cfg *config.Config, opts Options, progress func(string)) (*Result, error) {
	if strings.TrimSpace(opts.Prompt) == "" {
		return nil, fmt.Errorf("prompt is required on a thread follow-up")
	}
	m, err := llmthread.Load(opts.Thread)
	if err != nil {
		return nil, err
	}
	if extra := strings.TrimSpace(opts.System); extra != "" && extra != strings.TrimSpace(m.SystemPrompt) {
		return nil, fmt.Errorf("system prompt is fixed for a thread and cannot change mid-thread; leave system out on the follow-up, or start a new call without thread")
	}
	providerFlag, modelFlag := opts.Provider, opts.Model
	if strings.TrimSpace(providerFlag) == "" && strings.TrimSpace(modelFlag) == "" {
		providerFlag, modelFlag = m.Provider, m.Model
	}
	providerID, modelID, err := resolveTarget(cfg, protocol.CapabilityText, providerFlag, modelFlag)
	if err != nil {
		return nil, err
	}
	if m.Provider != "" && m.Model != "" && (providerID != m.Provider || modelID != m.Model) {
		return nil, fmt.Errorf("model is fixed for a thread (%s/%s) and cannot change mid-thread; leave provider/model out on the follow-up, or start a new call without thread", m.Provider, m.Model)
	}
	proto := cfg.Providers[providerID].Protocol
	if proto == "" {
		proto = providerID
	}
	caps := gen.ResolveModelCaps(cfg, providerID, modelID, proto)
	newAttachments, err := buildAttachments(opts, caps)
	if err != nil {
		return nil, err
	}
	allAttachments := make([]llmthread.Attachment, 0)
	for _, turn := range m.History {
		allAttachments = append(allAttachments, turn.Attachments...)
	}
	allAttachments = append(allAttachments, newAttachments...)
	if caps.MaxImages > 0 && len(imageRefsOf(allAttachments)) > caps.MaxImages {
		return nil, fmt.Errorf("too many images in this thread: %d (model accepts at most %d)", len(imageRefsOf(allAttachments)), caps.MaxImages)
	}
	history := m.History
	question := buildThreadQuestion(opts.Prompt, history, allAttachments)
	res, err := callModel(ctx, cfg, providerID, modelID, m.SystemPrompt, question, allAttachments, imageRefsOf(allAttachments), opts.Timeout, opts.Temperature, progress)
	if err != nil {
		return res, err
	}
	id := llmthread.NewID("llm")
	next := &llmthread.Manifest{
		ID: id, ParentID: m.ID, Prefix: "llm", Engine: "vivat-ask",
		Provider: providerID, Model: modelID, SystemPrompt: m.SystemPrompt,
		History: append(append([]llmthread.Turn{}, m.History...), llmthread.Turn{Question: opts.Prompt, Answer: res.Text, Attachments: newAttachments}),
	}
	if serr := llmthread.Save(next); serr == nil {
		res.Thread = id
		res.ParentThread = m.ID
	}
	return res, nil
}

func callModel(ctx context.Context, cfg *config.Config, providerID, modelID, system, question string, attachments []llmthread.Attachment, images []string, timeout time.Duration, temperature *float64, progress func(string)) (*Result, error) {
	progress("ask")
	proto := cfg.Providers[providerID].Protocol
	if proto == "" {
		proto = providerID
	}
	target := providerID + "/" + modelID
	res := &Result{Provider: providerID, Model: modelID}
	prompt := question
	if ctxText := textAttachmentContext(attachments); ctxText != "" && !strings.Contains(prompt, "Attached files:") {
		prompt = ctxText + "\n\n" + prompt
	}
	refs, err := gen.ResolveMediaRefs(images, "image")
	if err != nil {
		return res, err
	}
	req := gen.Request{
		Capability:   protocol.CapabilityText,
		ProviderID:   providerID,
		Model:        modelID,
		Prompt:       prompt,
		Instructions: system,
		Images:       refs,
		NoAssets:     true,
		Timeout:      timeout,
	}
	if temperature != nil {
		req.Extra = map[string]any{"temperature": *temperature}
	}
	vl, verr := gen.Run(ctx, cfg, req)
	if vl != nil {
		res.Job = vl.Job
		res.Text = vl.Text
		res.Assets = append(res.Assets, vl.Assets...)
		res.Usage = vl.Usage
		if res.Job != nil {
			for _, a := range res.Assets {
				if a.Source.JobID != "" && a.Source.JobID != res.Job.ID {
					res.Reused = true
					res.ReusedAssets = append(res.ReusedAssets, a.ID)
				}
			}
		}
	}
	if verr != nil {
		return res, verr
	}
	parts := make([]string, 0, 4)
	imgCount := len(images)
	fileCount := 0
	for _, a := range attachments {
		if a.Kind == "text" {
			fileCount++
		}
	}
	if imgCount > 0 {
		noun := "images"
		if imgCount == 1 {
			noun = "image"
		}
		parts = append(parts, fmt.Sprintf("looked at %d %s", imgCount, noun))
	}
	if fileCount > 0 {
		noun := "files"
		if fileCount == 1 {
			noun = "file"
		}
		parts = append(parts, fmt.Sprintf("read %d %s", fileCount, noun))
	}
	parts = append(parts, "via ask", "model "+modelID)
	_ = target
	res.Facts = strings.Join(parts, ", ")
	return res, nil
}

func buildAttachments(opts Options, caps modelcaps.Caps) ([]llmthread.Attachment, error) {
	out := make([]llmthread.Attachment, 0, len(opts.Images)+len(opts.Files))
	for _, raw := range opts.Images {
		ref := strings.TrimSpace(raw)
		if ref == "" {
			continue
		}
		local, err := mediaref.Resolve(ref)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(strings.ToLower(local.Mime), "image/") && local.MediaType != "image" {
			return nil, fmt.Errorf("%s is not an image (use files for text)", ref)
		}
		if local.AssetID != "" {
			out = append(out, llmthread.Attachment{Kind: "image", Ref: "asset:" + local.AssetID, Name: filepath.Base(local.Path)})
			continue
		}
		// A local image is referenced by its own path, never imported into the
		// asset library as a side effect of asking about it.
		abs := local.Path
		if a, aerr := pathx.Abs(abs); aerr == nil {
			abs = a
		}
		out = append(out, llmthread.Attachment{Kind: "image", Ref: abs, Name: filepath.Base(abs)})
	}
	totalText := 0
	for _, f := range opts.Files {
		path := strings.TrimSpace(f.Path)
		if path == "" {
			continue
		}
		// Paths resolve like media references: asset:<id> (e.g. a file uploaded
		// through a remote MCP upload_required hint) or a local path.
		local, lerr := mediaref.Resolve(path)
		if lerr != nil {
			return nil, lerr
		}
		abs := local.Path
		data, err := os.ReadFile(abs)
		if err != nil {
			return nil, err
		}
		if !utf8.Valid(data) {
			return nil, fmt.Errorf("%s is not UTF-8 text; pass images via images", abs)
		}
		name := filepath.Base(abs)
		if local.Asset != nil && strings.TrimSpace(local.Asset.Source.Name) != "" {
			name = local.Asset.Source.Name
		}
		text := string(data)
		if f.StartLine > 0 || f.EndLine > 0 {
			lines := strings.Split(text, "\n")
			start := f.StartLine
			if start <= 0 {
				start = 1
			}
			end := f.EndLine
			if end <= 0 || end > len(lines) {
				end = len(lines)
			}
			if start > len(lines) || start > end {
				return nil, fmt.Errorf("line range %d-%d is outside %s (%d lines)", f.StartLine, f.EndLine, abs, len(lines))
			}
			text = strings.Join(lines[start-1:end], "\n")
		}
		if len(text) > maxTextPerFile {
			runes := []rune(text)
			text = string(runes[:maxTextPerFile]) + "\n…(truncated; use start_line/end_line)"
		}
		totalText += len(text)
		if totalText > maxTextTotal {
			return nil, fmt.Errorf("text attachments exceed %d characters; use start_line/end_line or fewer files", maxTextTotal)
		}
		out = append(out, llmthread.Attachment{Kind: "text", Name: name, Text: text})
	}
	if caps.MaxImages > 0 && len(imageRefsOf(out)) > caps.MaxImages {
		return nil, fmt.Errorf("too many images: %d (model accepts at most %d)", len(imageRefsOf(out)), caps.MaxImages)
	}
	return out, nil
}

func imageRefsOf(attachments []llmthread.Attachment) []string {
	out := make([]string, 0, len(attachments))
	seen := map[string]bool{}
	for _, a := range attachments {
		if a.Kind != "image" || a.Ref == "" || seen[a.Ref] {
			continue
		}
		seen[a.Ref] = true
		out = append(out, a.Ref)
	}
	return out
}

func textAttachmentContext(attachments []llmthread.Attachment) string {
	var parts []string
	for _, a := range attachments {
		if a.Kind != "text" {
			continue
		}
		name := a.Name
		if name == "" {
			name = "file"
		}
		parts = append(parts, fmt.Sprintf("--- %s ---\n%s", name, a.Text))
	}
	if len(parts) == 0 {
		return ""
	}
	return "Attached files:\n" + strings.Join(parts, "\n")
}

func buildThreadQuestion(question string, history []llmthread.Turn, attachments []llmthread.Attachment) string {
	var b strings.Builder
	if ctxText := textAttachmentContext(attachments); ctxText != "" {
		b.WriteString(ctxText)
		b.WriteString("\n\n")
	}
	b.WriteString("Earlier in this thread:\n")
	for _, turn := range history {
		fmt.Fprintf(&b, "Q: %s\nA: %s\n\n", strings.TrimSpace(turn.Question), strings.TrimSpace(turn.Answer))
	}
	b.WriteString("Question:\n")
	b.WriteString(strings.TrimSpace(question))
	return b.String()
}

// resolveTarget picks a provider/model for capability (flags → models.defaults →
// provider defaults), never guessing an arbitrary model.
// ResolveTextTarget resolves the provider and model an ask call would use for
// the given flags (empty flags fall back to models.defaults.text). On error the
// raw flag values are returned, so callers can still build a cache key and let
// the real call report the failure.
func ResolveTextTarget(providerFlag, modelFlag string) (string, string) {
	cfg, err := config.Load()
	if err != nil {
		return providerFlag, modelFlag
	}
	p, m, err := resolveTarget(cfg, protocol.CapabilityText, providerFlag, modelFlag)
	if err != nil {
		return providerFlag, modelFlag
	}
	return p, m
}

func resolveTarget(cfg *config.Config, capability protocol.Capability, providerFlag, modelFlag string) (string, string, error) {
	providerFlag = strings.TrimSpace(providerFlag)
	modelFlag = strings.TrimSpace(modelFlag)
	if providerFlag != "" || modelFlag != "" {
		return surface.ResolveTarget(cfg, capability, providerFlag, modelFlag)
	}
	if def := strings.TrimSpace(cfg.Models.Defaults[string(capability)]); def != "" {
		return surface.ResolveTarget(cfg, capability, "", def)
	}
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
		if def := strings.TrimSpace(p.Defaults[string(capability)]); def != "" && !p.ModelDisabled(def) {
			return surface.ResolveTarget(cfg, capability, id, def)
		}
	}
	return gen.ResolveTarget(cfg, capability, "", "")
}
