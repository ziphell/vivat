package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/agentllm"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

// BuiltinSkill is the skill body the built-in `skill` tool returns.
type BuiltinSkill struct {
	Name        string
	Description string
	WhenToUse   string
	Source      string
	Path        string
	Body        string
}

// BuiltinOptions configures the agent-level built-in tools. The control plane
// supplies the skill loader and the allowed skill set, so this package does not
// depend on the skill catalog implementation.
type BuiltinOptions struct {
	Home    string
	Session *Session
	// LoadSkill resolves one skill by name (required for the skill tool).
	LoadSkill func(name string) (BuiltinSkill, error)
	// AllowedSkills restricts which skills the skill tool may load; nil means
	// no restriction.
	AllowedSkills []string
}

func actionOf(args map[string]any) string {
	if s, ok := args["action"].(string); ok {
		return strings.ToLower(strings.TrimSpace(s))
	}
	return ""
}

// BuiltinTools returns the agent-level tools that are always available to a
// built-in agent: memory, skill, session_search, note and report.
func BuiltinTools(opts BuiltinOptions) []*ToolBinding {
	home := opts.Home
	session := opts.Session
	readKind := func(map[string]any) toolbox.Kind { return toolbox.KindRead }
	localKind := func(map[string]any) toolbox.Kind { return toolbox.KindLocal }
	tools := []*ToolBinding{
		{
			Name:    "memory",
			Builtin: true,
			Tool: agentllm.Tool{
				Name: "memory",
				Description: "Read or update vivat's persistent memory files in VIVAT_HOME (MEMORY.md = facts/work preferences, USER.md = user profile). " +
					"Use it when you learn a durable preference or fact worth keeping across sessions; keep entries short. " +
					fmt.Sprintf("Character limits: MEMORY.md %d, USER.md %d.", MaxMemoryRunes, MaxUserRunes),
				Parameters: map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"properties": map[string]any{
						"action": map[string]any{"type": "string", "enum": []any{"read", "append", "replace"}, "description": "read | append | replace"},
						"file":   map[string]any{"type": "string", "enum": []any{"memory", "user"}, "description": "memory = MEMORY.md (default), user = USER.md"},
						"text":   map[string]any{"type": "string", "description": "text to append, or the full replacement content"},
					},
					"required": []any{"action"},
				},
			},
			Classify: localKind,
			Execute: func(_ context.Context, args map[string]any) (string, bool) {
				action := actionOf(args)
				user := strings.EqualFold(strings.TrimSpace(fmt.Sprint(args["file"])), "user")
				text, _ := args["text"].(string)
				switch action {
				case "read":
					memory, userText := ReadMemory(home)
					out, _ := json.Marshal(map[string]any{
						"memory":      memory,
						"user":        userText,
						"memoryLimit": MaxMemoryRunes,
						"userLimit":   MaxUserRunes,
						"memoryChars": len([]rune(strings.TrimSpace(memory))),
						"userChars":   len([]rune(strings.TrimSpace(userText))),
					})
					return string(out), false
				case "append":
					next, err := AppendMemoryFile(home, user, text)
					if err != nil {
						return jsonError(err.Error()), true
					}
					out, _ := json.Marshal(map[string]any{"ok": true, "chars": len([]rune(strings.TrimSpace(next))), "limit": MemoryLimit(user)})
					return string(out), false
				case "replace":
					if err := WriteMemoryFile(home, user, text); err != nil {
						return jsonError(err.Error()), true
					}
					out, _ := json.Marshal(map[string]any{"ok": true, "chars": len([]rune(strings.TrimSpace(text))), "limit": MemoryLimit(user)})
					return string(out), false
				default:
					return jsonError(fmt.Sprintf("unknown action %q (read|append|replace)", action)), true
				}
			},
		},
		{
			Name:    "skill",
			Builtin: true,
			Tool: agentllm.Tool{
				Name:        "skill",
				Description: "Load the full instructions of a skill from the catalog in your system prompt (e.g. vivat-workflow, timeline-editing, or a model/provider usage skill named in vivat_models usageSkills). Call this before following a skill's workflow.",
				Parameters: map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"properties": map[string]any{
						"name": map[string]any{"type": "string", "description": "skill name from the catalog"},
					},
					"required": []any{"name"},
				},
			},
			Classify: readKind,
			Execute: func(_ context.Context, args map[string]any) (string, bool) {
				name := strings.TrimSpace(fmt.Sprint(args["name"]))
				allowed := opts.AllowedSkills
				if allowed != nil && !containsString(allowed, name) {
					out, _ := json.Marshal(map[string]any{"error": fmt.Sprintf("skill %q is not enabled for this agent", name), "available": allowed})
					return string(out), true
				}
				if opts.LoadSkill == nil {
					return jsonError("no skill loader configured"), true
				}
				sk, err := opts.LoadSkill(name)
				if err != nil {
					out, _ := json.Marshal(map[string]any{"error": err.Error(), "available": allowed})
					return string(out), true
				}
				body := sk.Body
				if r := []rune(body); len(r) > 20000 {
					body = string(r[:20000]) + "\n…[skill truncated]"
				}
				out, _ := json.Marshal(map[string]any{"name": sk.Name, "source": sk.Source, "body": body})
				return string(out), false
			},
		},
		{
			Name:    "session_search",
			Builtin: true,
			Tool: agentllm.Tool{
				Name:        "session_search",
				Description: "Search this session's recorded entries (user messages, assistant text, tool calls and tool results) by keyword. Older tool results may be trimmed in your context — use this to recall details.",
				Parameters: map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"properties": map[string]any{
						"query": map[string]any{"type": "string", "description": "keyword to search (case-insensitive)"},
						"limit": map[string]any{"type": "integer", "description": "max results (default 5, max 20)"},
					},
					"required": []any{"query"},
				},
			},
			Classify: readKind,
			Execute: func(_ context.Context, args map[string]any) (string, bool) {
				if session == nil {
					return jsonError("no session attached"), true
				}
				query, _ := args["query"].(string)
				limit := 0
				if v, ok := args["limit"].(float64); ok {
					limit = int(v)
				}
				hits := searchEntries(session.ActivePath(), query, limit)
				out, _ := json.Marshal(map[string]any{"query": query, "count": len(hits), "results": hits})
				return string(out), false
			},
		},
		{
			Name:    "note",
			Builtin: true,
			Tool: agentllm.Tool{
				Name: "note",
				Description: fmt.Sprintf("Read or update this session's scratchpad note (%s sessions/<id>.notes.md). "+
					"Use it to keep a short plan or observations for a long task; it is separate from durable memory. Limit %d characters.", "VIVAT_HOME", maxNoteRunes),
				Parameters: map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"properties": map[string]any{
						"action": map[string]any{"type": "string", "enum": []any{"read", "append", "replace"}, "description": "read | append | replace"},
						"text":   map[string]any{"type": "string", "description": "text to append or the full replacement content"},
					},
					"required": []any{"action"},
				},
			},
			Classify: localKind,
			Execute: func(_ context.Context, args map[string]any) (string, bool) {
				if session == nil {
					return jsonError("no session attached"), true
				}
				path := filepath.Join(SessionsDir(home), session.ID+".notes.md")
				action := actionOf(args)
				text, _ := args["text"].(string)
				read := func() string {
					data, err := os.ReadFile(path)
					if err != nil {
						return ""
					}
					return string(data)
				}
				switch action {
				case "read":
					content := read()
					out, _ := json.Marshal(map[string]any{"content": content, "chars": len([]rune(strings.TrimSpace(content))), "limit": maxNoteRunes})
					return string(out), false
				case "append":
					next := strings.TrimSpace(read() + "\n" + strings.TrimSpace(text))
					if len([]rune(next)) > maxNoteRunes {
						return jsonError(fmt.Sprintf("note would be %d characters, over the %d limit", len([]rune(next)), maxNoteRunes)), true
					}
					if err := os.WriteFile(path, []byte(next+"\n"), 0o600); err != nil {
						return jsonError(err.Error()), true
					}
					out, _ := json.Marshal(map[string]any{"ok": true, "chars": len([]rune(next)), "limit": maxNoteRunes})
					return string(out), false
				case "replace":
					next := strings.TrimSpace(text)
					if len([]rune(next)) > maxNoteRunes {
						return jsonError(fmt.Sprintf("note would be %d characters, over the %d limit", len([]rune(next)), maxNoteRunes)), true
					}
					if next == "" {
						_ = os.Remove(path)
					} else if err := os.WriteFile(path, []byte(next+"\n"), 0o600); err != nil {
						return jsonError(err.Error()), true
					}
					out, _ := json.Marshal(map[string]any{"ok": true, "chars": len([]rune(next)), "limit": maxNoteRunes})
					return string(out), false
				default:
					return jsonError(fmt.Sprintf("unknown action %q (read|append|replace)", action)), true
				}
			},
		},
		{
			Name:    "report",
			Builtin: true,
			Tool: agentllm.Tool{
				Name:        "report",
				Description: "Finish the task by reporting the outcome. status: ok (done) | blocked (cannot proceed) | needs_info (needs user input). summary: what was achieved (or why blocked). Call this once when you are finished.",
				Parameters: map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"properties": map[string]any{
						"status":  map[string]any{"type": "string", "enum": []any{"ok", "blocked", "needs_info"}, "description": "outcome status"},
						"summary": map[string]any{"type": "string", "description": "concise summary of the outcome"},
					},
					"required": []any{"status", "summary"},
				},
			},
			Classify: readKind,
			Execute: func(_ context.Context, args map[string]any) (string, bool) {
				out, _ := json.Marshal(map[string]any{"ok": true, "reported": true, "status": args["status"], "summary": args["summary"]})
				return string(out), false
			},
		},
	}
	return tools
}

const maxNoteRunes = 4000

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func jsonError(msg string) string {
	data, _ := json.Marshal(map[string]any{"error": msg})
	return string(data)
}
