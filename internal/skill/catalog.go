package skill

import (
	"archive/zip"
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/manifests"
)

//go:embed bundled
var bundledFS embed.FS

// MaxBodyBytes caps a skill body loaded from a plugin (plugin-contributed
// skills are validated at install time; this is a defensive read bound).
const MaxBodyBytes = 64 << 10

// Summary is the catalog entry of a skill (what the agent system prompt shows).
type Summary struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	WhenToUse   string   `json:"whenToUse,omitempty"`
	Source      string   `json:"source"` // bundled | plugin | user
	Plugin      string   `json:"plugin,omitempty"`
	Path        string   `json:"path,omitempty"`
	AppliesTo   Scope    `json:"appliesTo,omitempty"`
	Requires    []string `json:"requires,omitempty"`
}

// Skill is a catalog summary plus the loaded markdown body.
type Skill struct {
	Summary
	Body string `json:"body,omitempty"`
}

var skillNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ValidName reports whether name is a safe kebab-case skill name.
func ValidName(name string) bool { return skillNameRE.MatchString(strings.TrimSpace(name)) }

// UserDir returns the user skill root ($VIVAT_HOME/skills).
func UserDir(home string) string { return filepath.Join(home, "skills") }

// UserSkillPath returns the SKILL.md path for a user skill.
func UserSkillPath(home, name string) string {
	return filepath.Join(UserDir(home), name, "SKILL.md")
}

// parseFrontmatter splits a simple YAML-ish frontmatter block. Flat `key: value`
// lines land in flat; an empty `key:` followed by indented `sub: value` lines
// lands in nested[key][sub] (used for `appliesTo:`).
func parseFrontmatter(md string) (flat map[string]string, nested map[string]map[string]string, body string) {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	flat = map[string]string{}
	nested = map[string]map[string]string{}
	if !strings.HasPrefix(md, "---\n") {
		return flat, nested, md
	}
	rest := md[len("---\n"):]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return flat, nested, md
	}
	fmText := rest[:idx]
	body = rest[idx+len("\n---"):]
	body = strings.TrimPrefix(body, "\n")
	section := ""
	for _, raw := range strings.Split(fmText, "\n") {
		if strings.TrimSpace(raw) == "" || strings.HasPrefix(strings.TrimSpace(raw), "#") {
			continue
		}
		indented := strings.HasPrefix(raw, " ") || strings.HasPrefix(raw, "\t")
		line := strings.TrimSpace(raw)
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if indented && section != "" {
			if nested[section] == nil {
				nested[section] = map[string]string{}
			}
			nested[section][k] = v
			continue
		}
		if v == "" {
			section = k
			continue
		}
		section = ""
		flat[k] = v
	}
	return flat, nested, body
}

func parseSkill(data []byte, fallbackName, source, path string) (Skill, bool) {
	flat, nested, body := parseFrontmatter(string(data))
	name := strings.TrimSpace(flat["name"])
	if name == "" {
		name = fallbackName
	}
	if !ValidName(name) {
		return Skill{}, false
	}
	sum := Summary{
		Name:        name,
		Description: strings.TrimSpace(flat["description"]),
		WhenToUse:   strings.TrimSpace(flat["whentouse"]),
		Source:      source,
		Path:        path,
		AppliesTo:   parseScope(nested["appliesto"]),
		Requires:    splitList(flat["requires"]),
	}
	return Skill{Summary: sum, Body: strings.TrimSpace(body)}, true
}

func bundledSkills() map[string]Skill {
	out := map[string]Skill{}
	entries, err := fs.ReadDir(bundledFS, "bundled")
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		data, err := bundledFS.ReadFile("bundled/" + e.Name() + "/SKILL.md")
		if err != nil {
			continue
		}
		if sk, ok := parseSkill(data, e.Name(), "bundled", ""); ok {
			out[sk.Name] = sk
		}
	}
	return out
}

// pluginSkillSpec mirrors contributes.skills entries in a plugin manifest.
type pluginSkillSpec struct {
	Name        string              `json:"name"`
	Description string              `json:"description,omitempty"`
	WhenToUse   string              `json:"whenToUse,omitempty"`
	Path        string              `json:"path"`
	AppliesTo   map[string][]string `json:"appliesTo,omitempty"`
	Requires    []string            `json:"requires,omitempty"`
}

func scopeFromMap(m map[string][]string) Scope {
	get := func(k string) []string {
		for key, vals := range m {
			if strings.EqualFold(key, k) {
				return vals
			}
		}
		return nil
	}
	return Scope{
		Protocols:    get("protocols"),
		Models:       get("models"),
		Providers:    get("providers"),
		Capabilities: get("capabilities"),
		Modes:        get("modes"),
	}
}

// readInstalledFile reads a file inside an installed plugin (a directory under
// $VIVAT_HOME/plugins/<id>/ or a .yingce-plugin zip).
func readInstalledFile(pluginPath, rel string) ([]byte, error) {
	rel = filepath.ToSlash(filepath.Clean(strings.TrimSpace(rel)))
	if rel == "" || rel == "." || strings.HasPrefix(rel, "../") || strings.HasPrefix(rel, "/") || strings.Contains(rel, "..") {
		return nil, os.ErrNotExist
	}
	info, err := os.Stat(pluginPath)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		full := filepath.Join(pluginPath, filepath.FromSlash(rel))
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		if len(data) > MaxBodyBytes {
			return nil, os.ErrInvalid
		}
		return data, nil
	}
	zr, err := zip.OpenReader(pluginPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if filepath.ToSlash(f.Name) != rel {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		data, err := io.ReadAll(io.LimitReader(rc, MaxBodyBytes+1))
		if err != nil {
			return nil, err
		}
		if len(data) > MaxBodyBytes {
			return nil, os.ErrInvalid
		}
		return data, nil
	}
	return nil, os.ErrNotExist
}

func pluginSkills() map[string]Skill {
	out := map[string]Skill{}
	list, err := manifests.Installed()
	if err != nil {
		return out
	}
	for _, m := range list {
		if m.Error != "" {
			continue
		}
		var shape struct {
			Contributes struct {
				Skills []pluginSkillSpec `json:"skills"`
			} `json:"contributes"`
		}
		if json.Unmarshal(m.Data, &shape) != nil {
			continue
		}
		for _, ps := range shape.Contributes.Skills {
			path := strings.TrimSpace(ps.Path)
			name := strings.TrimSpace(ps.Name)
			if path == "" || !ValidName(name) {
				continue
			}
			data, err := readInstalledFile(m.Path, path)
			if err != nil {
				continue
			}
			sk, ok := parseSkill(data, name, "plugin", m.Path+"/"+filepath.ToSlash(path))
			if !ok {
				continue
			}
			sk.Name = name
			sk.Source = "plugin"
			sk.Plugin = m.ID
			if strings.TrimSpace(ps.Description) != "" {
				sk.Description = strings.TrimSpace(ps.Description)
			}
			if strings.TrimSpace(ps.WhenToUse) != "" {
				sk.WhenToUse = strings.TrimSpace(ps.WhenToUse)
			}
			if scope := scopeFromMap(ps.AppliesTo); scope.Scoped() {
				sk.AppliesTo = scope
			}
			if len(ps.Requires) > 0 {
				sk.Requires = append([]string(nil), ps.Requires...)
			}
			out[sk.Name] = sk
		}
	}
	return out
}

func userSkills(home string) map[string]Skill {
	out := map[string]Skill{}
	if strings.TrimSpace(home) == "" {
		return out
	}
	entries, err := os.ReadDir(UserDir(home))
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() || !ValidName(e.Name()) {
			continue
		}
		path := filepath.Join(UserDir(home), e.Name(), "SKILL.md")
		data, err := os.ReadFile(path)
		if err != nil || len(data) > MaxBodyBytes {
			continue
		}
		if sk, ok := parseSkill(data, e.Name(), "user", path); ok {
			out[sk.Name] = sk
		}
	}
	return out
}

// scan collects all visible skills with precedence user > plugin > bundled
// (a same-named skill from a higher source overrides the lower one).
func scan(home string) map[string]Skill {
	byName := bundledSkills()
	for name, sk := range pluginSkills() {
		byName[name] = sk
	}
	for name, sk := range userSkills(home) {
		byName[name] = sk
	}
	return byName
}

// List returns every skill available to the built-in agent: bundled skills
// (with model/provider-scoped metadata), installed plugin-contributed skills,
// and $VIVAT_HOME/skills/<name>/SKILL.md (user skills override).
func List(home string) []Summary {
	byName := scan(home)
	out := make([]Summary, 0, len(byName))
	for _, s := range byName {
		out = append(out, s.Summary)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Load returns the full skill (catalog entry + markdown body) by name.
func Load(home, name string) (*Skill, error) {
	name = strings.TrimSpace(name)
	if !ValidName(name) {
		return nil, &SkillError{Name: name, Msg: "invalid skill name (use kebab-case: lowercase letters, digits, hyphens)"}
	}
	if sk, ok := userSkills(home)[name]; ok {
		return &sk, nil
	}
	if sk, ok := pluginSkills()[name]; ok {
		return &sk, nil
	}
	if sk, ok := bundledSkills()[name]; ok {
		return &sk, nil
	}
	return nil, &SkillError{Name: name, Msg: "unknown skill"}
}

// SkillError is a lookup error with a stable message.
type SkillError struct {
	Name string
	Msg  string
}

func (e *SkillError) Error() string { return "skill " + e.Name + ": " + e.Msg }

// Scaffold creates $VIVAT_HOME/skills/<name>/SKILL.md with a starter template.
func Scaffold(home, name, description string) (string, error) {
	name = strings.TrimSpace(name)
	if !ValidName(name) {
		return "", &SkillError{Name: name, Msg: "invalid skill name (use kebab-case: lowercase letters, digits, hyphens)"}
	}
	path := UserSkillPath(home, name)
	if _, err := os.Stat(path); err == nil {
		return "", &SkillError{Name: name, Msg: "already exists at " + path}
	}
	if strings.TrimSpace(description) == "" {
		description = "Describe when the agent should load this skill."
	}
	content := "---\nname: " + name + "\ndescription: " + description + "\n---\n\n# " + name + "\n\nWrite the steps or rules the agent should follow when this skill is loaded.\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}
	return path, nil
}
