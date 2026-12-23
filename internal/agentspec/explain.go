package agentspec

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/agent"
	"github.com/vivat-ai/vivat/internal/capability"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/modelview"
	"github.com/vivat-ai/vivat/internal/skill"
	"github.com/vivat-ai/vivat/internal/surface"
)

// ExplainResult is the inspectable resolution of one agent definition: the
// merged spec, the resolved composition (model/tools/skills/limits/policy),
// non-fatal warnings, the environment facts that gated it, which configured
// models each scoped skill matches, and prompt/tool-schema sizes.
type ExplainResult struct {
	Spec         Spec                   `json:"spec"`
	Source       string                 `json:"source"`
	Path         string                 `json:"path,omitempty"`
	SpecDigest   string                 `json:"specDigest,omitempty"`
	Composition  agent.Composition      `json:"composition"`
	Warnings     []string               `json:"warnings,omitempty"`
	Facts        capability.Environment `json:"facts"`
	SkillMatches map[string][]string    `json:"skillMatches,omitempty"`
	PromptBytes  int                    `json:"promptBytes"`
	ToolBytes    int                    `json:"toolBytes"`
	ToolCount    int                    `json:"toolCount"`
}

// ExplainSpec loads ref, resolves it under opts (scope/overrides) and returns
// the full explanation without running anything.
func ExplainSpec(cfg *config.Config, home, ref string, opts ResolveOptions) (*ExplainResult, error) {
	if strings.TrimSpace(home) == "" {
		home = opts.home()
	}
	spec, source, path, digest, err := LoadMerged(home, ref)
	if err != nil {
		return nil, err
	}
	opts.SpecSource = source
	def, err := Resolve(cfg, home, spec, opts)
	if err != nil {
		return nil, err
	}
	promptText := agent.BuildSystemPrompt(agent.PromptOptions{
		Identity:     def.Prompt.Identity,
		Instructions: def.Prompt.Instructions,
		Skills:       def.Prompt.Skills,
		Preloaded:    def.Prompt.Preloaded,
		Memory:       def.Prompt.Memory,
		User:         def.Prompt.User,
		Model:        def.Model,
		Provider:     def.Provider,
		Surface:      def.Surface,
		MaxSteps:     def.Limits.MaxSteps,
		MaxCost:      def.Limits.MaxCost,
		Now:          time.Now(),
	})
	toolBytes := 0
	for _, b := range def.Tools {
		if data, merr := json.Marshal(b.Tool); merr == nil {
			toolBytes += len(data)
		}
	}
	facts := capability.Load(cfg, home).Facts()

	// Scoped skill → configured, in-scope model ids it applies to (only skills
	// that are part of this composition's catalog/preloads, so the report
	// matches what the agent can actually load).
	active := map[string]bool{}
	for _, n := range def.Summary.Skills {
		active[n] = true
	}
	for _, n := range def.Summary.Preloaded {
		active[n] = true
	}
	matches := map[string][]string{}
	modelCfg := cfg
	if modelCfg == nil {
		modelCfg = &config.Config{}
	}
	if def.Surface != "" {
		if narrow, nerr := surface.NarrowConfig(cfg, def.Surface); nerr == nil {
			modelCfg = narrow
		}
	}
	skills := skill.List(home)
	for _, m := range modelview.Describe(modelCfg, modelview.Options{Home: home}) {
		modes := make([]string, 0, len(m.Modes))
		for _, mode := range m.Modes {
			modes = append(modes, mode.ID)
		}
		factsM := skill.ModelFacts{
			Provider: m.Provider, Model: m.Model, Protocol: m.Protocol,
			Capabilities: m.Capabilities, Modes: modes,
		}
		for _, s := range skills {
			if active[s.Name] && s.AppliesTo.Scoped() && s.AppliesTo.Matches(factsM) {
				matches[s.Name] = append(matches[s.Name], m.ID)
			}
		}
	}
	return &ExplainResult{
		Spec:         *spec,
		Source:       source,
		Path:         path,
		SpecDigest:   digest,
		Composition:  def.Summary,
		Warnings:     def.Warnings,
		Facts:        facts,
		SkillMatches: matches,
		PromptBytes:  len(promptText),
		ToolBytes:    toolBytes,
		ToolCount:    len(def.Tools),
	}, nil
}
