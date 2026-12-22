package skill

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

//go:embed bundled
var bundledFS embed.FS

// Summary is the catalog entry of a skill (what the agent system prompt shows).
type Summary struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	WhenToUse   string `json:"whenToUse,omitempty"`
	Source      string `json:"source"` // bundled | user
	Path        string `json:"path,omitempty"`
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

func splitFrontmatter(md string) (map[string]string, string) {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	if !strings.HasPrefix(md, "---\n") {
		return nil, md
	}
	rest := md[len("---\n"):]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return nil, md
	}
	fmText := rest[:idx]
	body := rest[idx+len("\n---"):]
	body = strings.TrimPrefix(body, "\n")
	fm := map[string]string{}
	for _, line := range strings.Split(fmText, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		fm[strings.TrimSpace(k)] = v
	}
	return fm, body
}

func parseSkill(data []byte, fallbackName, source, path string) (Skill, bool) {
	fm, body := splitFrontmatter(string(data))
	name := strings.TrimSpace(fm["name"])
	if name == "" {
		name = fallbackName
	}
	if !ValidName(name) {
		return Skill{}, false
	}
	sum := Summary{
		Name:        name,
		Description: strings.TrimSpace(fm["description"]),
		WhenToUse:   strings.TrimSpace(fm["whenToUse"]),
		Source:      source,
		Path:        path,
	}
	return Skill{Summary: sum, Body: strings.TrimSpace(body)}, true
}

// List returns every skill available to the built-in agent: the embedded
// bundled skills plus $VIVAT_HOME/skills/<name>/SKILL.md (a user skill
// overrides a bundled skill of the same name).
func List(home string) []Summary {
	byName := map[string]Summary{}
	if entries, err := fs.ReadDir(bundledFS, "bundled"); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			data, err := bundledFS.ReadFile("bundled/" + e.Name() + "/SKILL.md")
			if err != nil {
				continue
			}
			if sk, ok := parseSkill(data, e.Name(), "bundled", ""); ok {
				byName[sk.Name] = sk.Summary
			}
		}
	}
	if entries, err := os.ReadDir(UserDir(home)); err == nil {
		for _, e := range entries {
			if !e.IsDir() || !ValidName(e.Name()) {
				continue
			}
			path := filepath.Join(UserDir(home), e.Name(), "SKILL.md")
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			if sk, ok := parseSkill(data, e.Name(), "user", path); ok {
				byName[sk.Name] = sk.Summary
			}
		}
	}
	out := make([]Summary, 0, len(byName))
	for _, s := range byName {
		out = append(out, s)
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
	if path := UserSkillPath(home, name); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			if sk, ok := parseSkill(data, name, "user", path); ok {
				return &sk, nil
			}
		}
	}
	if data, err := bundledFS.ReadFile("bundled/" + name + "/SKILL.md"); err == nil {
		if sk, ok := parseSkill(data, name, "bundled", ""); ok {
			return &sk, nil
		}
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
