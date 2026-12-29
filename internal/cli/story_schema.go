package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/vivat-ai/vivat/internal/story"
)

const storySchemaUsage = `usage: vivat story schema [--set script|shots|kernel|series|all] [--op <name>] [--json]
       vivat story apply --help [--json]
       vivat story shots apply --help [--json]
       vivat story kernel apply --help [--json]
       vivat story series apply --help [--json]

Prints the atomic op vocabulary of the story documents: every op with its fields,
types, required flags and enums. --set picks the document kind (default script =
script.xml / «story apply»; shots = shots.xml / «story shots apply»; kernel = ip.xml /
«story kernel apply»; series = series.xml / «story series apply»). --op narrows to one
op with each field on its own line. --json emits the same schema as
vivat.cli-story-schema@1. The same ops list is appended to every «apply --help».`

// hasHelpFlag reports whether -h/--help appears before a "--" separator.
func hasHelpFlag(args []string) bool {
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "-h" || a == "--help" || a == "-help" {
			return true
		}
	}
	return false
}

// emitStoryApplyHelp prints a rich --help for an apply subcommand: usage, flags
// and the full op list with field summaries. With --json it prints the same
// schema as vivat.cli-story-apply-help@1.
func emitStoryApplyHelp(e *env, fs *flag.FlagSet, set, usage string, args []string) int {
	schema, _ := story.OpSchemaFor(set)
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
		}
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-apply-help@1", map[string]any{
			"set":         schema.Set,
			"document":    schema.Document,
			"description": schema.Description,
			"docPointer":  schema.DocPointer,
			"usage":       usage,
			"flags":       flagDocs(fs),
			"ops":         schema.Ops,
		})
		return ExitOK
	}
	fmt.Fprintln(e.out, usage)
	fmt.Fprintln(e.out)
	fmt.Fprintln(e.out, "Flags:")
	var b strings.Builder
	fs.SetOutput(&b)
	fs.PrintDefaults()
	fs.SetOutput(io.Discard)
	fmt.Fprint(e.out, b.String())
	fmt.Fprintln(e.out)
	fmt.Fprintf(e.out, "ops (%s; pass {\"op\":\"<name>\",...}, a batch array, or {\"ops\":[...]}):\n", schema.Document)
	fmt.Fprintln(e.out, formatOpList(schema.Ops))
	fmt.Fprintf(e.out, "\nFull field types/enums: vivat story schema --set %s --json (or --help --json)\n", schema.Set)
	fmt.Fprintf(e.out, "Workflows and examples: %s\n", schema.DocPointer)
	return ExitOK
}

type flagDoc struct {
	Name  string `json:"name"`
	Usage string `json:"usage"`
}

func flagDocs(fs *flag.FlagSet) []flagDoc {
	out := []flagDoc{}
	fs.VisitAll(func(f *flag.Flag) {
		out = append(out, flagDoc{Name: f.Name, Usage: f.Usage})
	})
	return out
}

// formatOpList renders one line per op: fields in (), required marked *,
// enums as {a|b}.
func formatOpList(ops []story.OpDef) string {
	lines := make([]string, 0, len(ops))
	for _, op := range ops {
		fields := make([]string, 0, len(op.Fields))
		for _, f := range op.Fields {
			part := f.Name
			if f.Required {
				part += "*"
			}
			if len(f.Enum) > 0 {
				part += "{" + strings.Join(f.Enum, "|") + "}"
			}
			fields = append(fields, part)
		}
		line := fmt.Sprintf("  %s(%s) — %s", op.Name, strings.Join(fields, ", "), op.Summary)
		if op.Notes != "" {
			line += " [" + op.Notes + "]"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// formatOpDetail renders one op with a field table.
func formatOpDetail(schema story.OpSchema, op story.OpDef) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s — %s\n", op.Name, op.Summary)
	fmt.Fprintf(&b, "  set: %s (%s)\n", schema.Set, schema.Document)
	if op.Notes != "" {
		fmt.Fprintf(&b, "  notes: %s\n", op.Notes)
	}
	if len(op.Fields) == 0 {
		b.WriteString("  fields: none\n")
		return b.String()
	}
	b.WriteString("  fields:\n")
	for _, f := range op.Fields {
		name := f.Name
		if f.Required {
			name += " *"
		}
		line := fmt.Sprintf("    %-20s %-10s", name, f.Type)
		if len(f.Enum) > 0 {
			line = fmt.Sprintf("    %-20s %-10s enum: %s", name, f.Type, strings.Join(f.Enum, "|"))
		}
		if f.Required {
			line += " required"
		}
		if f.Description != "" {
			line += " — " + f.Description
		}
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	return b.String()
}

func storySchemaCommand(e *env, args []string) int {
	fs := newFlagSet("story schema")
	setFlag := fs.String("set", "script", "op set: script|shots|kernel|series|all")
	opFlag := fs.String("op", "", "describe one op (all its fields in detail)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) > 1 {
		fmt.Fprintln(e.err, storySchemaUsage)
		return ExitUsage
	}
	set := strings.ToLower(strings.TrimSpace(*setFlag))
	if len(rest) == 1 {
		arg := strings.ToLower(strings.TrimSpace(rest[0]))
		if set != "script" && set != arg {
			fmt.Fprintln(e.err, "give the op set once (--set or positional, not both)")
			return ExitUsage
		}
		set = arg
	}
	var schemas []story.OpSchema
	if set == "all" {
		schemas = story.AllOpSchemas()
	} else {
		schema, ok := story.OpSchemaFor(set)
		if !ok {
			fmt.Fprintf(e.err, "unknown schema set %q (want %s|all)\n", *setFlag, strings.Join(story.OpSchemaNames(), "|"))
			return ExitUsage
		}
		schemas = []story.OpSchema{schema}
	}

	// --op filters to one op (searched across every selected set).
	if name := strings.TrimSpace(*opFlag); name != "" {
		filtered := make([]story.OpSchema, 0, len(schemas))
		suggestName, suggestSet := "", ""
		for _, schema := range schemas {
			if op, ok := schema.FindOp(name); ok {
				ns := schema
				ns.Ops = []story.OpDef{op}
				filtered = append(filtered, ns)
				continue
			}
			if hint := schema.SuggestOpName(name); hint != "" && suggestName == "" {
				suggestName, suggestSet = hint, schema.Set
			}
		}
		if len(filtered) == 0 {
			msg := fmt.Sprintf("unknown op %q", name)
			if suggestName != "" {
				msg += fmt.Sprintf(" (did you mean %q in set %s?)", suggestName, suggestSet)
			}
			if len(schemas) == 1 {
				fmt.Fprintln(e.err, story.UnknownOpError(schemas[0].Set, name))
			} else {
				names := make([]string, 0, len(story.AllOpSchemas()))
				for _, s := range story.AllOpSchemas() {
					names = append(names, s.OpNames()...)
				}
				fmt.Fprintf(e.err, "%s\nvalid ops (all sets): %s\nsee `vivat story schema --set <script|shots|kernel|series>`\n", msg, strings.Join(names, ", "))
			}
			return ExitUsage
		}
		schemas = filtered
	}

	if *asJSON {
		if set == "all" || len(schemas) > 1 {
			_ = writeJSON(e.out, "vivat.cli-story-schema@1", map[string]any{"sets": schemas})
			return ExitOK
		}
		schema := schemas[0]
		_ = writeJSON(e.out, "vivat.cli-story-schema@1", map[string]any{
			"set":         schema.Set,
			"document":    schema.Document,
			"description": schema.Description,
			"docPointer":  schema.DocPointer,
			"ops":         schema.Ops,
		})
		return ExitOK
	}
	for i, schema := range schemas {
		if i > 0 {
			fmt.Fprintln(e.out)
		}
		if strings.TrimSpace(*opFlag) != "" && len(schema.Ops) == 1 {
			fmt.Fprint(e.out, formatOpDetail(schema, schema.Ops[0]))
			continue
		}
		fmt.Fprintf(e.out, "%s — %d ops (set %s)\n", schema.Document, len(schema.Ops), schema.Set)
		if schema.Description != "" {
			fmt.Fprintf(e.out, "  %s\n", schema.Description)
		}
		fmt.Fprintln(e.out, "  * required field; {a|b} enum")
		fmt.Fprintln(e.out, formatOpList(schema.Ops))
		fmt.Fprintf(e.out, "  fields: vivat story schema --set %s --op <name> (add --json for machine-readable)\n", schema.Set)
		fmt.Fprintf(e.out, "  workflows: %s\n", schema.DocPointer)
	}
	return ExitOK
}
