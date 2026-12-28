package agent

import (
	"fmt"
	"strings"
	"time"
)

// PromptOptions carries everything that shapes the system prompt for one
// prompt turn. The composition-owned content (identity, instructions, skills,
// memory) comes from Definition.Prompt; the volatile facts come from the run.
type PromptOptions struct {
	Identity     string
	Instructions string
	Skills       []SkillRef
	Preloaded    []SkillRef
	Memory       string
	User         string
	Model        string
	Provider     string
	Surface      string
	MaxSteps     int
	MaxCost      float64 // primary-currency units; 0 = no cap
	Now          time.Time
}

const defaultIdentity = "You are vivat's built-in media agent. You work only through the vivat tools provided in this session and you operate on this machine's local asset library."

// BuildSystemPrompt assembles the stable → context → volatile sections.
func BuildSystemPrompt(opts PromptOptions) string {
	var b strings.Builder
	identity := strings.TrimSpace(opts.Identity)
	if identity == "" {
		identity = defaultIdentity
	}
	b.WriteString(identity)
	b.WriteString("\n\n")

	b.WriteString("## Rules\n")
	b.WriteString("- Assets are the currency: every generated or imported media item is an asset id (asset_<hex>). Pass media as `asset:<id>` (never paste bytes or URLs).\n")
	b.WriteString("- Use the tools to check before you act: `vivat_models` for configured `<provider>://<model>` refs (including `usageSkills` and `limitations`), `vivat_asset` list/show for existing assets, `vivat_task` for background jobs.\n")
	b.WriteString("- Paid generation (vivat_generate, vivat_understand, vivat_ask) and writes (timeline apply, config changes) may need approval. Respect `max_cost`; do not try to route around a budget or a refusal.\n")
	b.WriteString("- Money: price packs keep their own currency; quote/billing fields carry the native `currency` (quotes also carry `usdCost` and `baseCurrency`/`baseCost` in the user's primary currency). `max_cost`, the run max cost and usage totals default to the primary currency; read `baseCurrency` from tool results (no restart needed when the user changes it; exchange rates are USD-based).\n")
	b.WriteString("- For long jobs (video generation, long transcription) pass `background: true` to `vivat_generate` and follow the job with `vivat_task` action `wait` or `show` instead of blocking; always reuse asset/job ids from tool results.\n")
	b.WriteString("- Never invent asset ids, job ids, costs, durations or tool output. If a tool fails, read the error and adjust.\n")
	b.WriteString("- Before using a model whose `vivat_models` entry names `usageSkills`, load that skill with the `skill` tool — it carries model/provider-specific usage (modes, prompt conventions, required inputs).\n")
	b.WriteString("- When the task is done call the `report` tool with status + summary (or answer directly for a short reply).\n")
	b.WriteString("- Skills: the catalog below lists optional instruction packs. Load one with the `skill` tool when its description matches the task.\n")
	b.WriteString("- Memory: MEMORY.md / USER.md are loaded below. Use the `memory` tool to record durable preferences or facts (keep entries short; files have character limits).\n")
	b.WriteString("- Vivat projects: a project folder holds vivat.project.json with timelines and shared media. When the context names a vivat_project, its notes are in notes/MEMORY.md (excerpt shown in the context); manage timelines with `vivat_project` and pass the project name/id + timeline id to `vivat_timeline`.\n")
	if extra := strings.TrimSpace(opts.Instructions); extra != "" {
		b.WriteString("\n## Instructions\n")
		b.WriteString(extra)
		b.WriteString("\n")
	}
	b.WriteString("\n")

	if len(opts.Preloaded) > 0 {
		b.WriteString("## Preloaded skills\n")
		for _, s := range opts.Preloaded {
			b.WriteString("### " + s.Name + "\n")
			b.WriteString(strings.TrimSpace(s.Body))
			b.WriteString("\n\n")
		}
	}

	if len(opts.Skills) > 0 {
		b.WriteString("## Skills (catalog)\n")
		for _, s := range opts.Skills {
			line := "- " + s.Name + " — " + s.Description
			if s.WhenToUse != "" {
				line += " (when: " + s.WhenToUse + ")"
			}
			if s.AppliesTo != "" {
				line += " [" + s.AppliesTo + "]"
			}
			b.WriteString(line + "\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("## Context\n")
	if strings.TrimSpace(opts.Memory) != "" {
		b.WriteString("### MEMORY.md\n")
		b.WriteString(strings.TrimSpace(opts.Memory))
		b.WriteString("\n\n")
	}
	if strings.TrimSpace(opts.User) != "" {
		b.WriteString("### USER.md\n")
		b.WriteString(strings.TrimSpace(opts.User))
		b.WriteString("\n\n")
	}

	b.WriteString("## Session\n")
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	fmt.Fprintf(&b, "time: %s\n", now.Format(time.RFC3339))
	if opts.Provider != "" || opts.Model != "" {
		fmt.Fprintf(&b, "model: %s/%s\n", opts.Provider, opts.Model)
	}
	if opts.Surface != "" {
		fmt.Fprintf(&b, "surface: %s\n", opts.Surface)
	}
	if opts.MaxSteps > 0 {
		fmt.Fprintf(&b, "max steps: %d\n", opts.MaxSteps)
	}
	if opts.MaxCost > 0 {
		// The currency code is deliberately not baked into the prompt: the
		// system prompt stays stable across base-currency switches (prompt-cache
		// friendly); the active baseCurrency is reported in tool results and the
		// final event.
		fmt.Fprintf(&b, "max cost: %.4f (primary currency; see baseCurrency in tool results)\n", opts.MaxCost)
	}
	return b.String()
}
