package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/capability"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/modelview"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/skill"
)

const capabilitiesUsage = `usage: vivat capabilities ls [--kind tool|skill|model] [--available] [--for <provider>://<model>] [--json]
       vivat capabilities show <name> [--json]

Discover what vivat can do right now: tools, skills and configured models with
their source, policy, availability and the reason a capability is unavailable.
The catalog is computed from the current config/environment on every call.`

func cmdCapabilities(e *env, args []string) int {
	if len(args) == 0 {
		return capabilitiesList(e, nil)
	}
	switch args[0] {
	case "ls", "list":
		return capabilitiesList(e, args[1:])
	case "show", "get":
		return capabilitiesShow(e, args[1:])
	default:
		fmt.Fprintln(e.err, capabilitiesUsage)
		return ExitUsage
	}
}

func capabilitiesList(e *env, args []string) int {
	fs := newFlagSet("capabilities ls")
	kind := fs.String("kind", "", "filter by kind: tool | skill | model")
	available := fs.Bool("available", false, "only available capabilities")
	forModel := fs.String("for", "", "skills applicable to <provider>://<model>")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	home := config.Home()
	reg := capability.Load(cfg, home)
	var list []capability.Descriptor
	switch {
	case strings.TrimSpace(*forModel) != "":
		ref := strings.TrimSpace(*forModel)
		provider, model := "", ref
		if p, m, ok := gen.SplitModelScheme(ref); ok {
			provider, model = p, m
		} else if before, after, found := strings.Cut(ref, "/"); found {
			provider, model = before, after
		}
		if provider == "" {
			fmt.Fprintln(e.err, "--for needs <provider>://<model>")
			return ExitUsage
		}
		protocol := ""
		if d, ok := reg.Get(capability.KindModel, provider+"://"+model); ok {
			protocol = d.Protocol
		}
		list = reg.SkillsForModel(provider, model, protocol)
	case strings.TrimSpace(*kind) != "":
		k := capability.Kind(strings.ToLower(strings.TrimSpace(*kind)))
		if k != capability.KindTool && k != capability.KindSkill && k != capability.KindModel {
			fmt.Fprintf(e.err, "unknown --kind %q (tool|skill|model)\n", *kind)
			return ExitUsage
		}
		list = reg.List(k)
	default:
		list = reg.All()
	}
	if *available {
		filtered := list[:0]
		for _, d := range list {
			if d.Available {
				filtered = append(filtered, d)
			}
		}
		list = filtered
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-capabilities@1", map[string]any{
			"facts":        reg.Facts(),
			"count":        len(list),
			"capabilities": list,
		})
		return ExitOK
	}
	facts := reg.Facts()
	fmt.Fprintf(e.out, "environment: browser=%v publicUrl=%v providers=%d models=%d tools=%d skills=%d\n",
		facts.Browser, facts.PublicURL.Ready, facts.Providers, facts.Models, facts.Tools, facts.Skills)
	for _, d := range list {
		status := "ok"
		if !d.Available {
			status = "unavailable"
		}
		extra := ""
		switch d.Kind {
		case capability.KindTool:
			extra = d.Pack
			if d.Bytes > 0 {
				extra += fmt.Sprintf(" %dB", d.Bytes)
			}
		case capability.KindSkill:
			if hint := scopeHint(d.Scope); hint != "" {
				extra = hint
			}
		case capability.KindModel:
			extra = strings.Join(d.Capabilities, ",")
			if len(d.SelectableModes) > 0 {
				extra += " modes=" + strings.Join(d.SelectableModes, ",")
			} else if len(d.Modes) > 0 {
				extra += " autoModes=" + strings.Join(d.Modes, ",")
			}
		}
		line := fmt.Sprintf("%-32s %-6s %-14s %-11s", d.Name, d.Kind, d.Source, status)
		if extra != "" {
			line += " " + extra
		}
		if !d.Available && d.Reason != "" {
			line += " — " + d.Reason
		} else if d.Description != "" {
			line += " — " + firstLine(d.Description)
		}
		fmt.Fprintln(e.out, line)
	}
	return ExitOK
}

func scopeHint(s skill.Scope) string {
	var parts []string
	add := func(label string, vals []string) {
		if len(vals) > 0 {
			parts = append(parts, label+"="+strings.Join(vals, ","))
		}
	}
	add("protocols", s.Protocols)
	add("models", s.Models)
	add("providers", s.Providers)
	add("capabilities", s.Capabilities)
	add("modes", s.Modes)
	return strings.Join(parts, " ")
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if r := []rune(s); len(r) > 110 {
		return string(r[:110]) + "…"
	}
	return s
}

func capabilitiesShow(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat capabilities show <name> [--json]")
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	home := config.Home()
	reg := capability.Load(cfg, home)
	desc, ok := reg.Find(rest[0])
	if !ok {
		fmt.Fprintf(e.err, "unknown capability %q (see `vivat capabilities ls`)\n", rest[0])
		return ExitError
	}
	payload := map[string]any{"capability": desc, "facts": reg.Facts()}
	switch desc.Kind {
	case capability.KindSkill:
		matched := matchedModelsForScope(cfg, home, desc.Scope)
		if len(matched) > 0 {
			payload["matchedModels"] = matched
		}
	case capability.KindModel:
		provider, model, _ := strings.Cut(desc.Name, "/")
		var usage []string
		for _, sd := range reg.SkillsForModel(provider, model, desc.Protocol) {
			usage = append(usage, sd.Name)
		}
		if len(usage) > 0 {
			payload["usageSkills"] = usage
		}
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-capability-show@1", payload)
		return ExitOK
	}
	status := "available"
	if !desc.Available {
		status = "unavailable: " + desc.Reason
	}
	fmt.Fprintf(e.out, "%s (%s, %s) — %s\n", desc.Name, desc.Kind, desc.Source, status)
	if desc.Title != "" {
		fmt.Fprintf(e.out, "title: %s\n", desc.Title)
	}
	if desc.Description != "" {
		fmt.Fprintf(e.out, "description: %s\n", desc.Description)
	}
	if desc.Pack != "" {
		fmt.Fprintf(e.out, "pack: %s · policy: %s · bytes: %d\n", desc.Pack, desc.Policy, desc.Bytes)
	}
	if hint := scopeHint(desc.Scope); hint != "" {
		fmt.Fprintf(e.out, "appliesTo: %s\n", hint)
	}
	if m, _ := payload["matchedModels"].([]string); len(m) > 0 {
		fmt.Fprintf(e.out, "matched configured models: %s\n", strings.Join(m, ", "))
	}
	if u, _ := payload["usageSkills"].([]string); len(u) > 0 {
		fmt.Fprintf(e.out, "usageSkills: %s\n", strings.Join(u, ", "))
	}
	if len(desc.Requires) > 0 {
		fmt.Fprintf(e.out, "requires: %s\n", strings.Join(desc.Requires, ", "))
	}
	if len(desc.Capabilities) > 0 {
		fmt.Fprintf(e.out, "capabilities: %s\n", strings.Join(desc.Capabilities, ","))
	}
	if len(desc.Modes) > 0 {
		fmt.Fprintf(e.out, "modes: %s\n", strings.Join(desc.Modes, ","))
	}
	if desc.DefaultMode != "" {
		fmt.Fprintf(e.out, "defaultMode: %s\n", desc.DefaultMode)
	}
	for _, md := range desc.ModeDetails {
		line := "  " + md.ID
		if protocol.ModeSelectable(md) {
			line += " [selectable]"
		} else {
			line += " [auto]"
		}
		if md.Label != "" {
			line += " — " + md.Label
		}
		if md.Description != "" {
			line += " (" + md.Description + ")"
		}
		if md.Preset != nil {
			line += describeModePreset(md.Preset)
		}
		if len(md.Constraints) > 0 {
			line += " [requires: " + strings.Join(md.Constraints, "; ") + "]"
		}
		fmt.Fprintln(e.out, line)
	}
	if len(desc.ReferenceInputs) > 0 {
		fmt.Fprintf(e.out, "referenceInputs: %s\n", strings.Join(desc.ReferenceInputs, ","))
	}
	if lim := desc.ReferenceLimits; lim != nil {
		if line := describeReferenceLimits(lim); line != "" {
			fmt.Fprintf(e.out, "referenceLimits: %s\n", line)
		}
	}
	if len(desc.SlotNaming) > 0 {
		var parts []string
		for _, k := range []string{"image", "video", "audio"} {
			if v := desc.SlotNaming[k]; v != "" {
				parts = append(parts, k+"="+v)
			}
		}
		if len(parts) > 0 {
			fmt.Fprintf(e.out, "slotNaming: %s\n", strings.Join(parts, " "))
		}
	}
	if len(desc.ReferenceRoles) > 0 {
		fmt.Fprintf(e.out, "referenceRoles: %s\n", strings.Join(desc.ReferenceRoles, ","))
	}
	for _, lim := range desc.Limitations {
		fmt.Fprintf(e.out, "limitation: %s\n", lim)
	}
	if desc.WhenToUse != "" {
		fmt.Fprintf(e.out, "whenToUse: %s\n", desc.WhenToUse)
	}
	return ExitOK
}

func describeModePreset(preset *protocol.ManifestModePreset) string {
	var parts []string
	if preset.Duration != nil {
		parts = append(parts, fmt.Sprintf("duration=%d", *preset.Duration))
	}
	if preset.AspectRatio != "" {
		parts = append(parts, "aspectRatio="+preset.AspectRatio)
	}
	if preset.Resolution != "" {
		parts = append(parts, "resolution="+preset.Resolution)
	}
	if preset.Quality != "" {
		parts = append(parts, "quality="+preset.Quality)
	}
	if preset.GenerateAudio != nil {
		parts = append(parts, fmt.Sprintf("generateAudio=%v", *preset.GenerateAudio))
	}
	if preset.Watermark != nil {
		parts = append(parts, fmt.Sprintf("watermark=%v", *preset.Watermark))
	}
	var keys []string
	for k := range preset.ProviderOptions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("providerOptions.%s=%v", k, preset.ProviderOptions[k]))
	}
	keys = keys[:0]
	for k := range preset.Extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("extra.%s=%v", k, preset.Extra[k]))
	}
	if len(parts) == 0 {
		return ""
	}
	return " { preset: " + strings.Join(parts, ", ") + " }"
}

func describeReferenceLimits(lim *protocol.ManifestReferenceLimits) string {
	if lim == nil {
		return ""
	}
	var parts []string
	add := func(format string, value int64) {
		if value > 0 {
			parts = append(parts, fmt.Sprintf(format, value))
		}
	}
	add("promptMaxChars=%d", int64(lim.PromptMaxChars))
	add("maxImages=%d", int64(lim.MaxImages))
	add("maxImageBytes=%d", lim.MaxImageBytes)
	add("maxVideos=%d", int64(lim.MaxVideos))
	add("maxVideoBytes=%d", lim.MaxVideoBytes)
	add("maxVideoDurationSeconds=%d", int64(lim.MaxVideoDurationSeconds))
	add("maxAudios=%d", int64(lim.MaxAudios))
	add("maxAudioBytes=%d", lim.MaxAudioBytes)
	add("maxAudioDurationSeconds=%d", int64(lim.MaxAudioDurationSeconds))
	if len(lim.RoleLimits) > 0 {
		keys := make([]string, 0, len(lim.RoleLimits))
		for k := range lim.RoleLimits {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("role.%s<=%d", k, lim.RoleLimits[k]))
		}
	}
	return strings.Join(parts, " ")
}

// matchedModelsForScope lists configured models a skill scope applies to.
func matchedModelsForScope(cfg *config.Config, home string, scope skill.Scope) []string {
	if !scope.Scoped() {
		return nil
	}
	var out []string
	for _, m := range modelview.Describe(cfg, modelview.Options{Home: home}) {
		modes := make([]string, 0, len(m.Modes))
		for _, mode := range m.Modes {
			modes = append(modes, mode.ID)
		}
		facts := skill.ModelFacts{
			Provider: m.Provider, Model: m.Model, Protocol: m.Protocol,
			Capabilities: m.Capabilities, Modes: modes,
		}
		if scope.Matches(facts) {
			out = append(out, m.ID)
		}
	}
	return out
}

// marshalJSON is a small helper for tests/debug output.
func marshalJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}
