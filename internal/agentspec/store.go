package agentspec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ValidID reports whether id is a valid agent spec id (kebab-case).
func ValidID(id string) bool { return idRE.MatchString(strings.TrimSpace(id)) }

// StoreDir returns $VIVAT_HOME/agents.
func StoreDir(home string) string { return filepath.Join(home, "agents") }

// SpecPath returns the user spec path for an agent id.
func SpecPath(home, id string) string { return filepath.Join(StoreDir(home), id+".json") }

// Stored is a loaded spec with its provenance.
type Stored struct {
	Spec   Spec
	Source string // builtin | user | file
	Path   string
}

// ListEntry is one row of `vivat agents list`.
type ListEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Extends     string `json:"extends,omitempty"`
	Source      string `json:"source"` // builtin | user
	Path        string `json:"path,omitempty"`
	Error       string `json:"error,omitempty"`
}

func decodeSpecStrict(data []byte) (Spec, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var spec Spec
	if err := dec.Decode(&spec); err != nil {
		return Spec{}, err
	}
	if dec.More() {
		return Spec{}, fmt.Errorf("unexpected trailing content after the JSON object")
	}
	return spec, nil
}

func builtinIDList() string {
	specs := builtinSpecs()
	ids := make([]string, 0, len(specs))
	for _, s := range specs {
		ids = append(ids, s.ID)
	}
	return strings.Join(ids, ", ")
}

func looksLikePath(ref string) bool {
	return strings.ContainsAny(ref, `/\`) || strings.HasSuffix(strings.ToLower(ref), ".json")
}

// LoadFile loads a spec from an explicit file path.
func LoadFile(path string) (*Stored, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	spec, err := decodeSpecStrict(data)
	if err != nil {
		return nil, fmt.Errorf("agent spec %s: %w", path, err)
	}
	if strings.TrimSpace(spec.ID) == "" {
		base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		spec.ID = base
	}
	if err := Validate(&spec); err != nil {
		return nil, fmt.Errorf("agent spec %s: %w", path, err)
	}
	return &Stored{Spec: spec, Source: "file", Path: path}, nil
}

// Load loads an agent spec by id: $VIVAT_HOME/agents/<id>.json (a user file
// overrides a builtin of the same id), otherwise a builtin.
func Load(home, id string) (*Stored, error) {
	id = strings.TrimSpace(id)
	if !ValidID(id) {
		return nil, fmt.Errorf("invalid agent id %q: use lowercase letters, digits and hyphens", id)
	}
	path := SpecPath(home, id)
	data, err := os.ReadFile(path)
	if err == nil {
		spec, derr := decodeSpecStrict(data)
		if derr != nil {
			return nil, fmt.Errorf("agent %s: %w", path, derr)
		}
		spec.ID = id
		if verr := Validate(&spec); verr != nil {
			return nil, verr
		}
		return &Stored{Spec: spec, Source: "user", Path: path}, nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	if spec, ok := Builtin(id); ok {
		return &Stored{Spec: spec, Source: "builtin"}, nil
	}
	return nil, fmt.Errorf("unknown agent %q (built-in: %s; define %s or see `vivat agents ls`)", id, builtinIDList(), path)
}

// LoadAny loads a spec from a reference: a file path (contains a path separator
// or ends with .json) or an agent id. An empty ref means "default".
func LoadAny(home, ref string) (*Stored, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		ref = "default"
	}
	if looksLikePath(ref) {
		return LoadFile(ref)
	}
	return Load(home, ref)
}

// LoadMerged loads ref, resolves its extends chain (single inheritance, depth
// capped, cycles rejected) and returns the merged spec with source/path of the
// top-level definition and its digest.
func LoadMerged(home, ref string) (*Spec, string, string, string, error) {
	top, err := LoadAny(home, ref)
	if err != nil {
		return nil, "", "", "", err
	}
	seen := map[string]bool{top.Spec.ID: true}
	merged, err := resolveExtends(home, top.Spec, seen, 0)
	if err != nil {
		return nil, "", "", "", err
	}
	digest := specDigest(merged)
	return &merged, top.Source, top.Path, digest, nil
}

const maxExtendsDepth = 8

func resolveExtends(home string, spec Spec, seen map[string]bool, depth int) (Spec, error) {
	parentID := strings.TrimSpace(spec.Extends)
	if parentID == "" {
		return spec, nil
	}
	if depth >= maxExtendsDepth {
		return Spec{}, fmt.Errorf("agent %q: extends chain exceeds %d levels", spec.ID, maxExtendsDepth)
	}
	if seen[parentID] {
		return Spec{}, fmt.Errorf("agent %q: extends cycle at %q", spec.ID, parentID)
	}
	seen[parentID] = true
	parent, err := Load(home, parentID)
	if err != nil {
		return Spec{}, fmt.Errorf("agent %q extends %q: %w", spec.ID, parentID, err)
	}
	mergedParent, err := resolveExtends(home, parent.Spec, seen, depth+1)
	if err != nil {
		return Spec{}, err
	}
	return mergeSpec(mergedParent, spec), nil
}

// List returns every agent spec (builtin plus user files; a user file
// overrides the builtin of the same id). Invalid user files are listed with
// their error so `agents ls` can show them.
func List(home string) []ListEntry {
	byID := map[string]ListEntry{}
	for _, s := range builtinSpecs() {
		byID[s.ID] = ListEntry{ID: s.ID, Name: s.Name, Description: s.Description, Extends: s.Extends, Source: "builtin"}
	}
	if entries, err := os.ReadDir(StoreDir(home)); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
				continue
			}
			id := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			path := filepath.Join(StoreDir(home), e.Name())
			data, rerr := os.ReadFile(path)
			if rerr != nil {
				byID[id] = ListEntry{ID: id, Source: "user", Path: path, Error: rerr.Error()}
				continue
			}
			spec, derr := decodeSpecStrict(data)
			if derr == nil && strings.TrimSpace(spec.ID) == "" {
				spec.ID = id
			}
			if derr == nil {
				derr = Validate(&spec)
			}
			if derr != nil {
				byID[id] = ListEntry{ID: id, Source: "user", Path: path, Error: derr.Error()}
				continue
			}
			byID[id] = ListEntry{ID: id, Name: spec.Name, Description: spec.Description, Extends: spec.Extends, Source: "user", Path: path}
		}
	}
	out := make([]ListEntry, 0, len(byID))
	for _, e := range byID {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Save writes a user spec to $VIVAT_HOME/agents/<id>.json.
func Save(home string, spec Spec) (string, error) {
	if err := Validate(&spec); err != nil {
		return "", err
	}
	if err := os.MkdirAll(StoreDir(home), 0o755); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", err
	}
	path := SpecPath(home, spec.ID)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return path, nil
}

// Remove deletes a user spec file. Builtin specs cannot be removed (only
// overridden by a same-id user file).
func Remove(home, id string) (bool, error) {
	id = strings.TrimSpace(id)
	if !ValidID(id) {
		return false, fmt.Errorf("invalid agent id %q", id)
	}
	path := SpecPath(home, id)
	err := os.Remove(path)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		if _, ok := Builtin(id); ok {
			return false, fmt.Errorf("agent %q is built in and cannot be removed (save a user override at %s to customise it)", id, path)
		}
		return false, nil
	}
	return false, err
}

// Scaffold writes a starter user spec extending parent (default "default").
func Scaffold(home, id, parent string) (string, error) {
	id = strings.TrimSpace(id)
	if !ValidID(id) {
		return "", fmt.Errorf("invalid agent id %q: use lowercase letters, digits and hyphens", id)
	}
	path := SpecPath(home, id)
	if _, err := os.Stat(path); err == nil {
		return "", fmt.Errorf("agent %q already exists at %s", id, path)
	}
	parent = strings.TrimSpace(parent)
	if parent == "" {
		parent = "default"
	}
	if _, err := Load(home, parent); err != nil {
		return "", fmt.Errorf("base agent %q: %w", parent, err)
	}
	spec := Spec{
		ID:          id,
		Name:        id,
		Description: "Describe when this agent should be used.",
		Extends:     parent,
	}
	return Save(home, spec)
}
