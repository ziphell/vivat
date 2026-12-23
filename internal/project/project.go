// Package project implements vivat's Project container: one folder marked by
// vivat.project.json holding multiple timeline documents and shared resources.
//
// A project is a filesystem boundary only: each timeline remains an independent
// TLML document with its own revision and ops. The manifest is just an index.
package project

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/timeline"
)

const (
	ManifestFileName = "vivat.project.json"
	ManifestKind     = "vivat.project"
	SchemaVersion    = 1
	DefaultTimeline  = "main"
)

var (
	ErrExists   = errors.New("vivat project already exists")
	ErrNotFound = errors.New("vivat project not found")
	ErrInvalid  = errors.New("invalid vivat project")
)

var (
	idPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	reservedIDs = map[string]bool{
		"media": true, "fonts": true, "templates": true, "notes": true, "exports": true,
	}
)

// Manifest is the on-disk vivat.project.json.
type Manifest struct {
	Kind            string          `json:"kind"`
	SchemaVersion   int             `json:"schemaVersion"`
	Name            string          `json:"name"`
	DefaultTimeline string          `json:"defaultTimeline"`
	Timelines       []TimelineEntry `json:"timelines"`
}

// TimelineEntry is one timeline in the project manifest. Path is relative to
// the project root.
type TimelineEntry struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Path  string `json:"path"`
	Order int    `json:"order"`
}

// Project is a loaded manifest with resolved absolute paths.
type Project struct {
	Root         string
	ManifestPath string
	Manifest     Manifest
}

// TimelineInfo is the API/CLI summary of one timeline.
type TimelineInfo struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Path       string   `json:"path"`
	Dir        string   `json:"dir"`
	Revision   int      `json:"revision"`
	Duration   float64  `json:"duration"`
	FPS        float64  `json:"fps,omitempty"`
	Width      int      `json:"width,omitempty"`
	Height     int      `json:"height,omitempty"`
	ModifiedAt string   `json:"modifiedAt,omitempty"`
	Warnings   []string `json:"warnings,omitempty"`
}

// ProjectInfo is what /api/project and vivat project list return.
type ProjectInfo struct {
	OK              bool           `json:"ok"`
	ID              string         `json:"id"`
	Root            string         `json:"root"`
	ManifestPath    string         `json:"manifestPath"`
	Name            string         `json:"name"`
	DefaultTimeline string         `json:"defaultTimeline"`
	Timelines       []TimelineInfo `json:"timelines"`
	Warnings        []string       `json:"warnings,omitempty"`
}

// TimelineRef identifies one timeline inside a project.
type TimelineRef struct {
	ProjectRoot  string
	ManifestPath string
	Entry        TimelineEntry
	SourcePath   string
	Dir          string
}

// CreateOptions controls the skeleton of a new timeline.
type CreateOptions struct {
	Width  int
	Height int
	FPS    float64
}

func (o CreateOptions) normalized() CreateOptions {
	if o.Width <= 0 {
		o.Width = 1920
	}
	if o.Height <= 0 {
		o.Height = 1080
	}
	if o.FPS <= 0 {
		o.FPS = 30
	}
	return o
}

var mu sync.Mutex

func validTimelineID(id string) bool {
	return idPattern.MatchString(id) && !reservedIDs[id]
}

// ResolveRoot takes a project folder or a vivat.project.json path and returns
// the absolute project root and manifest path.
func ResolveRoot(arg string) (root string, manifestPath string, err error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "", "", fmt.Errorf("%w: project path is required", ErrInvalid)
	}
	abs, err := pathx.Abs(arg)
	if err != nil {
		return "", "", err
	}
	info, statErr := os.Stat(abs)
	if statErr == nil && !info.IsDir() {
		if filepath.Base(abs) != ManifestFileName {
			return "", "", fmt.Errorf("%w: %s is not %s", ErrInvalid, abs, ManifestFileName)
		}
		return filepath.Dir(abs), abs, nil
	}
	// A directory (or a path that may be created by Init).
	if filepath.Base(abs) == ManifestFileName {
		return filepath.Dir(abs), abs, nil
	}
	return abs, filepath.Join(abs, ManifestFileName), nil
}

func resolveInsideRoot(root, rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%w: timeline path must be relative to the project", ErrInvalid)
	}
	rootAbs, err := pathx.Abs(root)
	if err != nil {
		return "", err
	}
	full := filepath.Clean(filepath.Join(rootAbs, filepath.FromSlash(rel)))
	check, err := filepath.Rel(rootAbs, full)
	if err != nil || check == ".." || strings.HasPrefix(check, ".."+string(filepath.Separator)) || filepath.IsAbs(check) {
		return "", fmt.Errorf("%w: timeline path %q escapes the project", ErrInvalid, rel)
	}
	return full, nil
}

func normalizeEntry(e TimelineEntry) (TimelineEntry, error) {
	e.ID = strings.TrimSpace(e.ID)
	if !validTimelineID(e.ID) {
		return e, fmt.Errorf("%w: invalid timeline id %q (use [a-z0-9][a-z0-9-]{0,63}, not reserved)", ErrInvalid, e.ID)
	}
	e.Title = strings.TrimSpace(e.Title)
	if e.Title == "" {
		e.Title = e.ID
	}
	e.Path = strings.TrimSpace(e.Path)
	if e.Path == "" {
		e.Path = e.ID + "/" + timeline.DefaultSourceFile
	}
	e.Path = filepath.ToSlash(filepath.Clean(filepath.FromSlash(e.Path)))
	if strings.HasPrefix(e.Path, "../") || e.Path == ".." || filepath.IsAbs(e.Path) {
		return e, fmt.Errorf("%w: timeline path %q escapes the project", ErrInvalid, e.Path)
	}
	// Must resolve inside the project and live in its own directory (not in shared dirs).
	if strings.HasPrefix(e.Path, ".") {
		return e, fmt.Errorf("%w: invalid timeline path %q", ErrInvalid, e.Path)
	}
	first := strings.SplitN(e.Path, "/", 2)[0]
	if reservedIDs[first] || first == ManifestFileName {
		return e, fmt.Errorf("%w: timeline path %q is inside a reserved project directory", ErrInvalid, e.Path)
	}
	return e, nil
}

func validateManifest(root string, m *Manifest) error {
	if m.Kind != ManifestKind {
		return fmt.Errorf("%w: %s kind must be %q", ErrInvalid, ManifestFileName, ManifestKind)
	}
	if m.SchemaVersion != SchemaVersion {
		return fmt.Errorf("%w: unsupported schemaVersion %d (want %d)", ErrInvalid, m.SchemaVersion, SchemaVersion)
	}
	m.Name = strings.TrimSpace(m.Name)
	if m.Name == "" {
		m.Name = filepath.Base(root)
	}
	seen := map[string]bool{}
	for i := range m.Timelines {
		entry, err := normalizeEntry(m.Timelines[i])
		if err != nil {
			return err
		}
		if seen[entry.ID] {
			return fmt.Errorf("%w: duplicate timeline id %q", ErrInvalid, entry.ID)
		}
		seen[entry.ID] = true
		m.Timelines[i] = entry
		abs, err := resolveInsideRoot(root, entry.Path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("%w: timeline path %q escapes the project", ErrInvalid, entry.Path)
		}
	}
	if len(m.Timelines) == 0 {
		return fmt.Errorf("%w: project has no timelines", ErrInvalid)
	}
	if strings.TrimSpace(m.DefaultTimeline) == "" {
		m.DefaultTimeline = m.Timelines[0].ID
	}
	if !seen[m.DefaultTimeline] {
		return fmt.Errorf("%w: defaultTimeline %q is not in timelines", ErrInvalid, m.DefaultTimeline)
	}
	return nil
}

// StoreDir is where named vivat projects live ($VIVAT_HOME/projects/<slug>).
func StoreDir() string { return filepath.Join(config.Home(), "projects") }

func loadManifestAt(root, manifestPath string) (*Project, error) {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s not found in %s", ErrNotFound, ManifestFileName, root)
		}
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("%w: read %s: %v", ErrInvalid, ManifestFileName, err)
	}
	if err := validateManifest(root, &m); err != nil {
		return nil, err
	}
	return &Project{Root: root, ManifestPath: manifestPath, Manifest: m}, nil
}

func loadUnlocked(rootArg string) (*Project, error) {
	root, manifestPath, err := resolveProjectArgUnlocked(rootArg)
	if err != nil {
		return nil, err
	}
	return loadManifestAt(root, manifestPath)
}

// resolveProjectArgUnlocked resolves a project reference: first a stored
// project name or id ($VIVAT_HOME/projects), then an explicit/existing folder
// or vivat.project.json path.
func resolveProjectArgUnlocked(arg string) (root, manifestPath string, err error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "", "", fmt.Errorf("%w: project name or path is required", ErrInvalid)
	}
	if p, found, ferr := findStoredProjectUnlocked(arg); ferr != nil {
		return "", "", ferr
	} else if found {
		return p.Root, p.ManifestPath, nil
	}
	// Explicit/existing paths remain accepted (absolute paths, folders that
	// exist, or a manifest file path). Bare names are resolved only from the
	// project store so project naming never depends on the current directory.
	if _, statErr := os.Stat(arg); statErr == nil || filepath.IsAbs(arg) || strings.ContainsAny(arg, `/\`) || filepath.Base(arg) == ManifestFileName || arg == "." || arg == ".." {
		return ResolveRoot(arg)
	}
	return "", "", fmt.Errorf("%w: project %q not found (run `vivat project list` to see named projects)", ErrNotFound, arg)
}

func findStoredProjectUnlocked(arg string) (*Project, bool, error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return nil, false, nil
	}
	entries, err := os.ReadDir(StoreDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var matches []*Project
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		root := filepath.Join(StoreDir(), entry.Name())
		manifestPath := filepath.Join(root, ManifestFileName)
		if _, statErr := os.Stat(manifestPath); statErr != nil {
			continue
		}
		p, lerr := loadManifestAt(root, manifestPath)
		if lerr != nil {
			continue
		}
		if strings.EqualFold(entry.Name(), arg) || strings.EqualFold(strings.TrimSpace(p.Manifest.Name), arg) {
			matches = append(matches, p)
		}
	}
	if len(matches) == 0 {
		return nil, false, nil
	}
	if len(matches) > 1 {
		roots := make([]string, 0, len(matches))
		for _, p := range matches {
			roots = append(roots, p.Root)
		}
		return nil, false, fmt.Errorf("%w: project name %q matches several projects (%s); use a project id", ErrInvalid, arg, strings.Join(roots, ", "))
	}
	return matches[0], true, nil
}

// LookupStoredProject resolves a stored project by id or display name. It
// returns found=false when no stored project matches.
func LookupStoredProject(arg string) (*Project, bool, error) {
	mu.Lock()
	defer mu.Unlock()
	return findStoredProjectUnlocked(arg)
}

// ResolveStoredProject resolves a project name or id in the project store.
// This is the only project reference form accepted by CLI/API/MCP entrypoints.
func ResolveStoredProject(arg string) (*Project, error) {
	p, found, err := LookupStoredProject(arg)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("%w: project %q not found in the project store (run `vivat project list` or `vivat project create <name>`)", ErrNotFound, strings.TrimSpace(arg))
	}
	return p, nil
}

// ListProjects returns every named project under StoreDir sorted by name.
func ListProjects() ([]ProjectInfo, []string, error) {
	mu.Lock()
	defer mu.Unlock()
	entries, err := os.ReadDir(StoreDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []ProjectInfo{}, nil, nil
		}
		return nil, nil, err
	}
	out := make([]ProjectInfo, 0, len(entries))
	warnings := make([]string, 0)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		root := filepath.Join(StoreDir(), entry.Name())
		manifestPath := filepath.Join(root, ManifestFileName)
		if _, statErr := os.Stat(manifestPath); statErr != nil {
			continue
		}
		p, lerr := loadManifestAt(root, manifestPath)
		if lerr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", entry.Name(), lerr))
			continue
		}
		out = append(out, p.Info())
	}
	sort.SliceStable(out, func(i, j int) bool {
		if strings.EqualFold(out[i].Name, out[j].Name) {
			return out[i].ID < out[j].ID
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, warnings, nil
}

func storedSlug(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case r == ' ' || r == '-' || r == '_':
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" || len(slug) > 48 {
		sum := sha1.Sum([]byte(strings.TrimSpace(name)))
		slug = "project-" + hex.EncodeToString(sum[:4])
	}
	return slug
}

// CreateNamed creates a new named project under $VIVAT_HOME/projects. Project
// names are unique (case-insensitive) and can be used as the project reference
// in every project/timeline/MCP command.
func CreateNamed(name string, opts CreateOptions) (*Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: project name is required", ErrInvalid)
	}
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return nil, fmt.Errorf("%w: project name %q contains path characters", ErrInvalid, name)
	}
	mu.Lock()
	defer mu.Unlock()
	if existing, found, ferr := findStoredProjectUnlocked(name); ferr != nil {
		return nil, ferr
	} else if found {
		return nil, fmt.Errorf("%w: project %q already exists at %s", ErrExists, name, existing.Root)
	}
	store := StoreDir()
	if err := os.MkdirAll(store, 0o755); err != nil {
		return nil, err
	}
	slug := storedSlug(name)
	root := filepath.Join(store, slug)
	if _, err := os.Stat(root); err == nil {
		return nil, fmt.Errorf("%w: project directory %s already exists", ErrExists, root)
	}
	// initUnlocked requires the lock already held by CreateNamed.
	return initUnlocked(root, name, opts)
}

// Load reads and validates a project manifest.
func Load(rootArg string) (*Project, error) {
	mu.Lock()
	defer mu.Unlock()
	return loadUnlocked(rootArg)
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".vivat-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		// Windows can refuse replacing an existing file in some setups.
		_ = os.Remove(path)
		if err2 := os.Rename(tmpName, path); err2 != nil {
			_ = os.Remove(tmpName)
			return err
		}
	}
	return nil
}

func (p *Project) saveUnlocked() error {
	data, err := json.MarshalIndent(p.Manifest, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeAtomic(p.ManifestPath, data, 0o644)
}

func skeleton(opts CreateOptions) (*timeline.Document, error) {
	opts = opts.normalized()
	doc := &timeline.Document{
		Width: opts.Width, Height: opts.Height, FPS: opts.FPS, Revision: 1,
		Tracks: []timeline.Track{{Kind: "video"}, {Kind: "caption"}},
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	return doc, nil
}

// Init creates a new vivat project folder with a default main timeline and the
// shared resource directories. It never overwrites an existing manifest.
func Init(rootArg, name string, opts CreateOptions) (*Project, error) {
	mu.Lock()
	defer mu.Unlock()
	return initUnlocked(rootArg, name, opts)
}

func initUnlocked(rootArg, name string, opts CreateOptions) (*Project, error) {
	root, manifestPath, err := ResolveRoot(rootArg)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(manifestPath); err == nil {
		return nil, fmt.Errorf("%w: %s", ErrExists, manifestPath)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = filepath.Base(root)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	// Refuse to overwrite an existing main timeline file.
	mainDir := filepath.Join(root, DefaultTimeline)
	mainFile := filepath.Join(mainDir, timeline.DefaultSourceFile)
	if _, err := os.Stat(mainFile); err == nil {
		return nil, fmt.Errorf("%w: %s already exists", ErrInvalid, mainFile)
	}
	doc, err := skeleton(opts)
	if err != nil {
		return nil, err
	}
	for _, dir := range []string{mainDir, filepath.Join(root, "media"), filepath.Join(root, "fonts"), filepath.Join(root, "templates"), filepath.Join(root, "notes")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(mainFile, []byte(timeline.PrintTLML(doc)), 0o644); err != nil {
		return nil, err
	}
	m := Manifest{
		Kind: ManifestKind, SchemaVersion: SchemaVersion, Name: name, DefaultTimeline: DefaultTimeline,
		Timelines: []TimelineEntry{{ID: DefaultTimeline, Title: "Main", Path: DefaultTimeline + "/" + timeline.DefaultSourceFile, Order: 0}},
	}
	p := &Project{Root: root, ManifestPath: manifestPath, Manifest: m}
	if err := p.saveUnlocked(); err != nil {
		_ = os.Remove(mainFile)
		return nil, err
	}
	return p, nil
}

func entryIndex(m *Manifest, id string) int {
	id = strings.TrimSpace(id)
	for i := range m.Timelines {
		if m.Timelines[i].ID == id {
			return i
		}
	}
	return -1
}

func nextOrder(m *Manifest) int {
	max := -1
	for _, e := range m.Timelines {
		if e.Order > max {
			max = e.Order
		}
	}
	return max + 1
}

func (p *Project) entrySource(e TimelineEntry) (string, error) {
	abs, err := resolveInsideRoot(p.Root, e.Path)
	if err != nil {
		return "", err
	}
	return abs, nil
}

// Timeline resolves one timeline by id, checking that its source file exists.
func (p *Project) Timeline(id string) (*TimelineRef, error) {
	i := entryIndex(&p.Manifest, id)
	if i < 0 {
		return nil, fmt.Errorf("%w: timeline %q is not in project %s", ErrNotFound, id, p.Root)
	}
	e := p.Manifest.Timelines[i]
	src, err := p.entrySource(e)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(src)
	if err != nil || st.IsDir() {
		return nil, fmt.Errorf("%w: timeline %q source not found at %s", ErrNotFound, e.ID, src)
	}
	return &TimelineRef{
		ProjectRoot: p.Root, ManifestPath: p.ManifestPath, Entry: e, SourcePath: src, Dir: filepath.Dir(src),
	}, nil
}

// ResolveTimeline maps project root + timeline id to its canonical source path.
func ResolveTimeline(rootArg, id string) (*TimelineRef, error) {
	p, err := Load(rootArg)
	if err != nil {
		return nil, err
	}
	return p.Timeline(id)
}

// TimelineByName resolves a timeline by its stable id, or by an exact title
// (case-insensitive) when no id matches. Ambiguous titles are refused with the
// matching ids listed.
func (p *Project) TimelineByName(name string) (*TimelineRef, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: timeline name is required", ErrInvalid)
	}
	if i := entryIndex(&p.Manifest, name); i >= 0 {
		return p.Timeline(p.Manifest.Timelines[i].ID)
	}
	if lower := strings.ToLower(name); lower != name {
		if i := entryIndex(&p.Manifest, lower); i >= 0 {
			return p.Timeline(p.Manifest.Timelines[i].ID)
		}
	}
	matches := make([]TimelineEntry, 0, 1)
	for _, e := range p.Manifest.Timelines {
		if strings.EqualFold(strings.TrimSpace(e.Title), name) {
			matches = append(matches, e)
		}
	}
	if len(matches) == 1 {
		return p.Timeline(matches[0].ID)
	}
	if len(matches) > 1 {
		ids := make([]string, 0, len(matches))
		for _, e := range matches {
			ids = append(ids, e.ID)
		}
		return nil, fmt.Errorf("%w: timeline title %q matches several timelines (%s); use a timeline id", ErrInvalid, name, strings.Join(ids, ", "))
	}
	available := make([]string, 0, len(p.Manifest.Timelines))
	for _, e := range p.Manifest.Timelines {
		available = append(available, e.ID)
	}
	return nil, fmt.Errorf("%w: timeline %q is not in project %s (available: %s)", ErrNotFound, name, p.Root, strings.Join(available, ", "))
}

// ResolveNamedTimeline resolves a project path plus a timeline id or exact
// title to the canonical timeline reference.
func ResolveNamedTimeline(rootArg, name string) (*TimelineRef, error) {
	p, err := Load(rootArg)
	if err != nil {
		return nil, err
	}
	return p.TimelineByName(name)
}

// ResolveNamedTimelines resolves a list of ids/titles, or every timeline when
// all is true. Selected references preserve the caller's order and are
// de-duplicated; all timelines follow manifest order.
func ResolveNamedTimelines(rootArg string, names []string, all bool) ([]TimelineRef, []string, error) {
	p, err := Load(rootArg)
	if err != nil {
		return nil, nil, err
	}
	out := make([]TimelineRef, 0, len(p.Manifest.Timelines))
	if all {
		entries := append([]TimelineEntry(nil), p.Manifest.Timelines...)
		sort.SliceStable(entries, func(i, j int) bool { return entries[i].Order < entries[j].Order })
		seen := map[string]bool{}
		for _, e := range entries {
			if seen[e.ID] {
				continue
			}
			seen[e.ID] = true
			ref, rerr := p.Timeline(e.ID)
			if rerr != nil {
				return nil, nil, rerr
			}
			out = append(out, *ref)
		}
		return out, nil, nil
	}
	seen := map[string]bool{}
	warnings := make([]string, 0)
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		ref, rerr := p.TimelineByName(name)
		if rerr != nil {
			return nil, nil, rerr
		}
		if seen[ref.Entry.ID] {
			warnings = append(warnings, fmt.Sprintf("timeline %q was named more than once; exporting once", ref.Entry.ID))
			continue
		}
		seen[ref.Entry.ID] = true
		out = append(out, *ref)
	}
	if len(out) == 0 {
		return nil, nil, fmt.Errorf("%w: name at least one timeline id or title, or pass all", ErrInvalid)
	}
	return out, warnings, nil
}

func timelineInfo(p *Project, e TimelineEntry) TimelineInfo {
	info := TimelineInfo{ID: e.ID, Title: e.Title}
	src, err := p.entrySource(e)
	if err != nil {
		info.Warnings = append(info.Warnings, err.Error())
		return info
	}
	info.Path = src
	info.Dir = filepath.Dir(src)
	if st, statErr := os.Stat(src); statErr == nil {
		info.ModifiedAt = st.ModTime().UTC().Format(time.RFC3339Nano)
	}
	doc, warnings, loadErr := timeline.Load(src)
	if len(warnings) > 0 {
		info.Warnings = append(info.Warnings, warnings...)
	}
	if loadErr != nil {
		info.Warnings = append(info.Warnings, loadErr.Error())
		return info
	}
	info.Revision = doc.Revision
	info.Duration = doc.Duration()
	info.FPS = doc.FPS
	info.Width = doc.Width
	info.Height = doc.Height
	return info
}

// Info returns the full project summary for APIs/CLI.
func (p *Project) Info() ProjectInfo {
	entries := append([]TimelineEntry(nil), p.Manifest.Timelines...)
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Order < entries[j].Order })
	out := ProjectInfo{
		OK: true, ID: filepath.Base(p.Root), Root: p.Root, ManifestPath: p.ManifestPath,
		Name: p.Manifest.Name, DefaultTimeline: p.Manifest.DefaultTimeline,
		Timelines: make([]TimelineInfo, 0, len(entries)),
	}
	for _, e := range entries {
		out.Timelines = append(out.Timelines, timelineInfo(p, e))
	}
	return out
}

// List is a convenience wrapper around Load + Info.
func List(rootArg string) (ProjectInfo, error) {
	p, err := Load(rootArg)
	if err != nil {
		return ProjectInfo{}, err
	}
	return p.Info(), nil
}

// CreateTimeline adds a timeline skeleton at <root>/<id>/index.tlml.html.
func CreateTimeline(rootArg, id, title string, opts CreateOptions) (TimelineInfo, error) {
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return TimelineInfo{}, err
	}
	id = strings.TrimSpace(id)
	if !validTimelineID(id) {
		return TimelineInfo{}, fmt.Errorf("%w: invalid timeline id %q (use [a-z0-9][a-z0-9-]{0,63}, not reserved)", ErrInvalid, id)
	}
	if entryIndex(&p.Manifest, id) >= 0 {
		return TimelineInfo{}, fmt.Errorf("%w: timeline id %q already exists", ErrInvalid, id)
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = id
	}
	dir := filepath.Join(p.Root, id)
	src := filepath.Join(dir, timeline.DefaultSourceFile)
	if _, err := os.Stat(src); err == nil {
		return TimelineInfo{}, fmt.Errorf("%w: %s already exists", ErrInvalid, src)
	}
	if _, err := os.Stat(dir); err == nil {
		// Directory exists: refuse if it has content to avoid overwriting user files.
		if entries, readErr := os.ReadDir(dir); readErr == nil && len(entries) > 0 {
			return TimelineInfo{}, fmt.Errorf("%w: directory %s is not empty", ErrInvalid, dir)
		}
	}
	doc, err := skeleton(opts)
	if err != nil {
		return TimelineInfo{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return TimelineInfo{}, err
	}
	if err := os.WriteFile(src, []byte(timeline.PrintTLML(doc)), 0o644); err != nil {
		return TimelineInfo{}, err
	}
	entry := TimelineEntry{ID: id, Title: title, Path: id + "/" + timeline.DefaultSourceFile, Order: nextOrder(&p.Manifest)}
	p.Manifest.Timelines = append(p.Manifest.Timelines, entry)
	if err := p.saveUnlocked(); err != nil {
		_ = os.Remove(src)
		_ = os.Remove(dir)
		return TimelineInfo{}, err
	}
	return timelineInfo(p, entry), nil
}

func copyTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: %s is not a directory", ErrInvalid, src)
	}
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("%w: destination %s already exists", ErrInvalid, dst)
	}
	return filepath.WalkDir(src, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if d.Type()&os.ModeSymlink != 0 {
			// Copy the symlink target content (avoid silently skipping media).
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			_ = out.Close()
			return err
		}
		return out.Close()
	})
}

// DuplicateTimeline copies a timeline directory to a new id and adds it to the
// project. The copied TLML keeps its content and revision; the new file is
// independent from then on.
func DuplicateTimeline(rootArg, fromID, toID, title string) (TimelineInfo, error) {
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return TimelineInfo{}, err
	}
	fromID = strings.TrimSpace(fromID)
	toID = strings.TrimSpace(toID)
	if !validTimelineID(toID) {
		return TimelineInfo{}, fmt.Errorf("%w: invalid timeline id %q (use [a-z0-9][a-z0-9-]{0,63}, not reserved)", ErrInvalid, toID)
	}
	if entryIndex(&p.Manifest, toID) >= 0 {
		return TimelineInfo{}, fmt.Errorf("%w: timeline id %q already exists", ErrInvalid, toID)
	}
	srcRef, err := p.Timeline(fromID)
	if err != nil {
		return TimelineInfo{}, err
	}
	// Determine destination directory from the target id.
	dstDir := filepath.Join(p.Root, toID)
	dstFile := filepath.Join(dstDir, timeline.DefaultSourceFile)
	if _, err := os.Stat(dstFile); err == nil {
		return TimelineInfo{}, fmt.Errorf("%w: %s already exists", ErrInvalid, dstFile)
	}
	if err := copyTree(srcRef.Dir, dstDir); err != nil {
		_ = os.RemoveAll(dstDir)
		return TimelineInfo{}, err
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = fromID + " copy"
	}
	entry := TimelineEntry{ID: toID, Title: title, Path: toID + "/" + timeline.DefaultSourceFile, Order: nextOrder(&p.Manifest)}
	p.Manifest.Timelines = append(p.Manifest.Timelines, entry)
	if err := p.saveUnlocked(); err != nil {
		_ = os.RemoveAll(dstDir)
		return TimelineInfo{}, err
	}
	return timelineInfo(p, entry), nil
}

// RenameTimeline updates a timeline's display title.
func RenameTimeline(rootArg, id, title string) (TimelineInfo, error) {
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return TimelineInfo{}, err
	}
	i := entryIndex(&p.Manifest, id)
	if i < 0 {
		return TimelineInfo{}, fmt.Errorf("%w: timeline %q is not in project %s", ErrNotFound, id, p.Root)
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = p.Manifest.Timelines[i].ID
	}
	p.Manifest.Timelines[i].Title = title
	if err := p.saveUnlocked(); err != nil {
		return TimelineInfo{}, err
	}
	return timelineInfo(p, p.Manifest.Timelines[i]), nil
}

// RemoveTimeline removes one timeline from the manifest and deletes its
// directory. The last timeline cannot be removed; removing the default moves
// the default to the first remaining timeline.
func RemoveTimeline(rootArg, id string) (ProjectInfo, error) {
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return ProjectInfo{}, err
	}
	i := entryIndex(&p.Manifest, id)
	if i < 0 {
		return ProjectInfo{}, fmt.Errorf("%w: timeline %q is not in project %s", ErrNotFound, id, p.Root)
	}
	if len(p.Manifest.Timelines) <= 1 {
		return ProjectInfo{}, fmt.Errorf("%w: cannot remove the project's only timeline", ErrInvalid)
	}
	ref, err := p.Timeline(id)
	if err != nil {
		return ProjectInfo{}, err
	}
	// Only delete the timeline's own directory; refuse if it is the project root
	// or a shared directory (manifest validation normally prevents this).
	first := strings.SplitN(filepath.ToSlash(ref.Entry.Path), "/", 2)[0]
	if ref.Dir == p.Root || reservedIDs[first] {
		return ProjectInfo{}, fmt.Errorf("%w: timeline path %s cannot be deleted safely", ErrInvalid, ref.Dir)
	}
	if err := os.RemoveAll(ref.Dir); err != nil {
		return ProjectInfo{}, err
	}
	p.Manifest.Timelines = append(p.Manifest.Timelines[:i], p.Manifest.Timelines[i+1:]...)
	if p.Manifest.DefaultTimeline == id {
		p.Manifest.DefaultTimeline = p.Manifest.Timelines[0].ID
	}
	if err := p.saveUnlocked(); err != nil {
		return ProjectInfo{}, err
	}
	return p.Info(), nil
}

// SetDefault changes the default timeline id.
func SetDefault(rootArg, id string) (ProjectInfo, error) {
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return ProjectInfo{}, err
	}
	if entryIndex(&p.Manifest, id) < 0 {
		return ProjectInfo{}, fmt.Errorf("%w: timeline %q is not in project %s", ErrNotFound, id, p.Root)
	}
	p.Manifest.DefaultTimeline = id
	if err := p.saveUnlocked(); err != nil {
		return ProjectInfo{}, err
	}
	return p.Info(), nil
}

// ResourceFile is one file in the project's shared folders.
type ResourceFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size,omitempty"`
	Kind string `json:"kind,omitempty"` // image | video | audio | other
}

// Resources lists the project's shared media, fonts, templates and notes.
type Resources struct {
	OK        bool           `json:"ok"`
	Root      string         `json:"root"`
	Media     []ResourceFile `json:"media"`
	Fonts     []ResourceFile `json:"fonts"`
	Templates []ResourceFile `json:"templates"`
	Notes     []ResourceFile `json:"notes"`
}

func resourceKind(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".avif", ".bmp", ".tiff", ".tif", ".svg", ".heic", ".heif":
		return "image"
	case ".mp4", ".mov", ".m4v", ".webm", ".mkv", ".avi":
		return "video"
	case ".mp3", ".wav", ".m4a", ".aac", ".ogg", ".oga", ".opus", ".flac", ".weba":
		return "audio"
	default:
		return "other"
	}
}

func listResourceDir(root, rel string) []ResourceFile {
	dir := filepath.Join(root, filepath.FromSlash(rel))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []ResourceFile{}
	}
	out := make([]ResourceFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		full := filepath.Join(dir, entry.Name())
		size := int64(0)
		if info, ierr := entry.Info(); ierr == nil {
			size = info.Size()
		}
		out = append(out, ResourceFile{
			Name: entry.Name(),
			Path: full,
			Size: size,
			Kind: resourceKind(entry.Name()),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ListResources returns the project's shared media/fonts/templates/notes files.
func ListResources(rootArg string) (Resources, error) {
	p, err := Load(rootArg)
	if err != nil {
		return Resources{}, err
	}
	return Resources{
		OK: true, Root: p.Root,
		Media:     listResourceDir(p.Root, "media"),
		Fonts:     listResourceDir(p.Root, "fonts"),
		Templates: listResourceDir(p.Root, "templates"),
		Notes:     listResourceDir(p.Root, "notes"),
	}, nil
}
