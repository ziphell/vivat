package toolbox

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/manifests"
)

// PluginTool is one declarative tool contributed by an installed plugin
// manifest (`contributes.tools`). It wraps a builtin catalog tool: `fixed`
// arguments are merged with caller arguments mapped through `map` (dotted
// target paths in the base tool's argument object), then the base tool handler
// executes the merged arguments. No plugin code runs in this process.
type PluginTool struct {
	Name        string            `json:"name"`
	Plugin      string            `json:"plugin"`
	Pack        string            `json:"pack,omitempty"`
	Title       string            `json:"title,omitempty"`
	Description string            `json:"description,omitempty"`
	Policy      Kind              `json:"policy,omitempty"`
	BaseTool    string            `json:"baseTool"`
	Fixed       map[string]any    `json:"fixed,omitempty"`
	Map         map[string]string `json:"map,omitempty"`
	InputSchema map[string]any    `json:"inputSchema,omitempty"`
}

var (
	pluginToolNameRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	pluginPathSegRE  = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// ValidPluginToolName reports whether name is a safe contributed tool name.
func ValidPluginToolName(name string) bool {
	return pluginToolNameRE.MatchString(strings.TrimSpace(name))
}

// ValidPluginToolPath reports whether s is a safe dotted argument path
// (e.g. "prompt", "extra.audioVoice", "provider_options.ns.key").
func ValidPluginToolPath(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	parts := strings.Split(s, ".")
	if len(parts) > 6 {
		return false
	}
	for _, p := range parts {
		if !pluginPathSegRE.MatchString(p) {
			return false
		}
	}
	return true
}

type pluginToolManifest struct {
	Name        string            `json:"name"`
	Pack        string            `json:"pack"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Policy      string            `json:"policy"`
	BaseTool    string            `json:"baseTool"`
	Fixed       map[string]any    `json:"fixed"`
	Map         map[string]string `json:"map"`
	InputSchema map[string]any    `json:"inputSchema"`
}

// pluginTools reads contributes.tools from installed plugins. Invalid entries
// (bad name, unknown base tool, policy relaxation, unsafe map path, duplicate
// name) are skipped here; `vivat plugin validate` rejects them loudly at
// install time. The scan is fresh on every call (plugin add/remove is dynamic).
func pluginTools() []PluginTool {
	list, err := manifests.Installed()
	if err != nil || len(list) == 0 {
		return nil
	}
	builtin := make(map[string]Tool, 16)
	for _, t := range builtinCatalog() {
		builtin[t.Name] = t
	}
	seen := map[string]bool{}
	var out []PluginTool
	for _, m := range list {
		if m.Error != "" {
			continue
		}
		var shape struct {
			Contributes struct {
				Tools []pluginToolManifest `json:"tools"`
			} `json:"contributes"`
		}
		if json.Unmarshal(m.Data, &shape) != nil {
			continue
		}
		for _, pt := range shape.Contributes.Tools {
			name := strings.TrimSpace(pt.Name)
			baseName := strings.TrimSpace(pt.BaseTool)
			if !ValidPluginToolName(name) || seen[name] {
				continue
			}
			if _, collision := builtin[name]; collision {
				continue
			}
			base, ok := builtin[baseName]
			if !ok {
				continue
			}
			baseKind := KindRead
			if pol, ok := staticPolicyOf(base.Name); ok && pol.Kind != "" {
				baseKind = pol.Kind
			}
			effective := baseKind
			if raw := strings.ToLower(strings.TrimSpace(pt.Policy)); raw != "" {
				// A contributed tool may declare the base policy kind; it can
				// never relax it (e.g. a spend wrapper cannot claim read).
				if Kind(raw) != baseKind {
					continue
				}
				effective = Kind(raw)
			}
			badPath := false
			for _, target := range pt.Map {
				if !ValidPluginToolPath(target) {
					badPath = true
					break
				}
			}
			if badPath {
				continue
			}
			pack := strings.TrimSpace(pt.Pack)
			if pack == "" {
				pack = "plugin:" + m.ID
			}
			schema := pt.InputSchema
			if schema == nil {
				schema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			title := strings.TrimSpace(pt.Title)
			if title == "" {
				title = name
			}
			out = append(out, PluginTool{
				Name: name, Plugin: m.ID, Pack: pack, Title: title,
				Description: strings.TrimSpace(pt.Description), Policy: effective,
				BaseTool: baseName, Fixed: pt.Fixed, Map: pt.Map, InputSchema: schema,
			})
			seen[name] = true
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func pluginToolCatalog() []Tool {
	defs := pluginTools()
	out := make([]Tool, 0, len(defs))
	for _, d := range defs {
		out = append(out, Tool{
			Name: d.Name, Pack: d.Pack, Title: d.Title, Description: d.Description,
			InputSchema: d.InputSchema, Source: "plugin",
		})
	}
	return out
}

// PluginTools returns every valid contributed plugin tool (sorted by name).
func PluginTools() []PluginTool { return pluginTools() }

// PluginToolByName returns one contributed plugin tool by name.
func PluginToolByName(name string) (PluginTool, bool) {
	name = strings.TrimSpace(name)
	for _, pt := range pluginTools() {
		if pt.Name == name {
			return pt, true
		}
	}
	return PluginTool{}, false
}

// IsBuiltinTool reports whether name is a built-in catalog tool (not a plugin
// contribution).
func IsBuiltinTool(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	for _, t := range builtinCatalog() {
		if t.Name == name {
			return true
		}
	}
	return false
}

// BaseToolOf returns the builtin base tool of a plugin tool name.
func BaseToolOf(name string) (string, bool) {
	if pt, ok := PluginToolByName(name); ok {
		return pt.BaseTool, true
	}
	return "", false
}

// IsGenerateTool reports whether name is vivat_generate or a plugin tool that
// wraps it (used for budget injection and dry-run detection).
func IsGenerateTool(name string) bool {
	if strings.TrimSpace(name) == "vivat_generate" {
		return true
	}
	if pt, ok := PluginToolByName(name); ok {
		return pt.BaseTool == "vivat_generate"
	}
	return false
}

// ResolvePluginToolArgs builds the base tool arguments for one plugin tool
// call: deep-copied fixed args overlaid by caller args mapped via pt.Map (a
// dotted path sets/merges into the base argument object). When pt.Map is empty
// the caller arguments are passed through unchanged. Unmapped caller args are
// dropped when a map is declared.
func ResolvePluginToolArgs(pt PluginTool, args map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range pt.Fixed {
		out[k] = cloneArgValue(v)
	}
	if len(pt.Map) == 0 {
		for k, v := range args {
			out[k] = v
		}
		return out
	}
	for key, val := range args {
		target, ok := pt.Map[key]
		if !ok || strings.TrimSpace(target) == "" {
			continue
		}
		setDottedArg(out, target, val)
	}
	return out
}

func cloneArgValue(v any) any {
	switch vv := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(vv))
		for k, item := range vv {
			out[k] = cloneArgValue(item)
		}
		return out
	case []any:
		out := make([]any, len(vv))
		for i, item := range vv {
			out[i] = cloneArgValue(item)
		}
		return out
	default:
		return v
	}
}

func setDottedArg(out map[string]any, path string, val any) {
	parts := strings.Split(strings.TrimSpace(path), ".")
	cur := out
	for i, seg := range parts {
		if i == len(parts)-1 {
			cur[seg] = cloneArgValue(val)
			return
		}
		next, ok := cur[seg].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[seg] = next
		}
		cur = next
	}
}
