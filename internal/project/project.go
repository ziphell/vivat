// Package project implements vivat's Project container: one folder marked by
// vivat.project.json holding stories (script sources), timelines and shared
// resources. The project is the ownership and sync unit: every story and
// timeline belongs to exactly one project; story-derived timelines record their
// source story id/revision. The manifest is the authoritative index.
package project

import (
	"crypto/rand"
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
	ManifestFileName    = "vivat.project.json"
	ManifestKind        = "vivat.project"
	SchemaVersion       = 2
	InitialTimelineName = "时间线 01"
	InitialStoryName    = "故事 01"
	timelineIDLength    = 8
	timelineIDAlphabet  = "0123456789abcdefghijklmnopqrstuvwxyz"
)

// newRandomID returns an opaque, name-independent id: prefix followed by 7
// lowercase base36 characters (e.g. tk3f9a2c / sa1b2c3d).
func newRandomID(prefix byte) (string, error) {
	out := make([]byte, 0, timelineIDLength)
	out = append(out, prefix)
	buf := make([]byte, 32)
	for len(out) < timelineIDLength {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			// 252 is the largest multiple of len(alphabet) that fits in a byte.
			if int(b) >= 252 {
				continue
			}
			out = append(out, timelineIDAlphabet[int(b)%len(timelineIDAlphabet)])
			if len(out) == timelineIDLength {
				break
			}
		}
	}
	return string(out), nil
}

func newRandomTimelineID() (string, error) { return newRandomID('t') }
func newRandomStoryID() (string, error)    { return newRandomID('s') }

func idTakenByAny(m *Manifest, id string) bool {
	if m == nil {
		return false
	}
	if entryIndex(m, id) >= 0 {
		return true
	}
	for i := range m.Stories {
		if m.Stories[i].ID == id {
			return true
		}
	}
	return false
}

// allocateTimelineID generates an id that is unique within the manifest
// (stories and timelines share one namespace) and does not collide with an
// existing directory under root.
func allocateTimelineID(root string, m *Manifest) (string, error) {
	for attempt := 0; attempt < 32; attempt++ {
		id, err := newRandomTimelineID()
		if err != nil {
			return "", err
		}
		if idTakenByAny(m, id) {
			continue
		}
		if _, statErr := os.Stat(filepath.Join(root, id)); statErr == nil {
			continue
		}
		return id, nil
	}
	return "", errors.New("could not generate a unique timeline id")
}

// allocateStoryID generates an id unique across stories+timelines and checks
// the story directory under stories/ as well.
func allocateStoryID(root string, m *Manifest) (string, error) {
	for attempt := 0; attempt < 32; attempt++ {
		id, err := newRandomStoryID()
		if err != nil {
			return "", err
		}
		if idTakenByAny(m, id) {
			continue
		}
		if _, statErr := os.Stat(filepath.Join(root, "stories", id)); statErr == nil {
			continue
		}
		return id, nil
	}
	return "", errors.New("could not generate a unique story id")
}

// nextTimelineName returns the smallest unused "时间线 NN" name.
func nextTimelineName(m *Manifest) string {
	used := map[string]bool{}
	if m != nil {
		for _, e := range m.Timelines {
			used[strings.TrimSpace(e.Name)] = true
		}
	}
	for n := 1; ; n++ {
		name := fmt.Sprintf("时间线 %02d", n)
		if !used[name] {
			return name
		}
	}
}

// nextStoryName returns the smallest unused "故事 NN" name.
func nextStoryName(m *Manifest) string {
	used := map[string]bool{}
	if m != nil {
		for _, e := range m.Stories {
			used[strings.TrimSpace(e.Name)] = true
		}
	}
	for n := 1; ; n++ {
		name := fmt.Sprintf("故事 %02d", n)
		if !used[name] {
			return name
		}
	}
}

// resolveTimelineIndex resolves a timeline reference (id first, then exact
// case-insensitive name) to its index in the manifest.
func (p *Project) resolveTimelineIndex(ref string) (int, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return -1, fmt.Errorf("%w: timeline id or name is required", ErrInvalid)
	}
	if i := entryIndex(&p.Manifest, ref); i >= 0 {
		return i, nil
	}
	if lower := strings.ToLower(ref); lower != ref {
		if i := entryIndex(&p.Manifest, lower); i >= 0 {
			return i, nil
		}
	}
	match := -1
	for i := range p.Manifest.Timelines {
		if strings.EqualFold(strings.TrimSpace(p.Manifest.Timelines[i].Name), ref) {
			if match >= 0 {
				return -1, fmt.Errorf("%w: timeline name %q matches several timelines; use a timeline id", ErrInvalid, ref)
			}
			match = i
		}
	}
	if match >= 0 {
		return match, nil
	}
	available := make([]string, 0, len(p.Manifest.Timelines))
	for _, e := range p.Manifest.Timelines {
		available = append(available, e.ID)
	}
	return -1, fmt.Errorf("%w: timeline %q is not in project %s (available: %s)", ErrNotFound, ref, p.Root, strings.Join(available, ", "))
}

var (
	ErrExists   = errors.New("vivat project already exists")
	ErrNotFound = errors.New("vivat project not found")
	ErrInvalid  = errors.New("invalid vivat project")
)

var (
	idPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	reservedIDs = map[string]bool{
		"media": true, "fonts": true, "templates": true, "notes": true, "exports": true,
		"stories": true, "sessions": true,
	}
)

// Manifest is the on-disk vivat.project.json (schemaVersion 2). Stories and
// timelines are kept in display order; the first timeline is the project's
// default (there is no separate default pointer stored). Every story and
// timeline belongs to exactly one project.
type Manifest struct {
	Kind          string          `json:"kind"`
	SchemaVersion int             `json:"schemaVersion"`
	Name          string          `json:"name"`
	Stories       []StoryEntry    `json:"stories"`
	Timelines     []TimelineEntry `json:"timelines"`
}

// StoryEntry is one story (script.xml) owned by the project. Path is relative
// to the project root and must be stories/<id>/script.xml.
type StoryEntry struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	Order int    `json:"order"`
}

// TimelineEntry is one timeline in the project manifest. Path is relative to
// the project root. A timeline may record the story it was projected from
// (StoryID + StoryRevision); both are 0/empty for standalone timelines.
type TimelineEntry struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	Order         int    `json:"order"`
	StoryID       string `json:"storyId,omitempty"`
	StoryRevision int    `json:"storyRevision,omitempty"`
}

// Project is a loaded manifest with resolved absolute paths.
type Project struct {
	Root         string
	ManifestPath string
	Manifest     Manifest
}

// TimelineInfo is the API/CLI summary of one timeline.
type TimelineInfo struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Path          string   `json:"path"`
	Dir           string   `json:"dir"`
	Revision      int      `json:"revision"`
	Duration      float64  `json:"duration"`
	FPS           float64  `json:"fps,omitempty"`
	Width         int      `json:"width,omitempty"`
	Height        int      `json:"height,omitempty"`
	ModifiedAt    string   `json:"modifiedAt,omitempty"`
	StoryID       string   `json:"storyId,omitempty"`
	StoryRevision int      `json:"storyRevision,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
}

// StoryInfo is the API/CLI summary of one project story.
type StoryInfo struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	Dir         string   `json:"dir"`
	Order       int      `json:"order"`
	TimelineIDs []string `json:"timelineIds,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
}

// StoryRef identifies one story inside a project.
type StoryRef struct {
	ProjectRoot  string
	ManifestPath string
	Entry        StoryEntry
	SourcePath   string
	Dir          string
}

// ProjectInfo is what /api/project and vivat project list return.
type ProjectInfo struct {
	OK              bool           `json:"ok"`
	ID              string         `json:"id"`
	Root            string         `json:"root"`
	ManifestPath    string         `json:"manifestPath"`
	Name            string         `json:"name"`
	DefaultTimeline string         `json:"defaultTimeline"`
	Stories         []StoryInfo    `json:"stories"`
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

// CreateOptions controls the skeleton of a new timeline and its optional
// source story relation (StoryID/StoryRevision).
type CreateOptions struct {
	Width         int
	Height        int
	FPS           float64
	StoryID       string
	StoryRevision int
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
	e.Name = strings.TrimSpace(e.Name)
	if e.Name == "" {
		e.Name = e.ID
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

func sortTimelinesByOrder(m *Manifest) {
	sort.SliceStable(m.Timelines, func(i, j int) bool { return m.Timelines[i].Order < m.Timelines[j].Order })
	for i := range m.Timelines {
		m.Timelines[i].Order = i
	}
}

func normalizeStoryEntry(e StoryEntry) (StoryEntry, error) {
	e.ID = strings.TrimSpace(e.ID)
	if !validTimelineID(e.ID) {
		return e, fmt.Errorf("%w: invalid story id %q (use [a-z0-9][a-z0-9-]{0,63}, not reserved)", ErrInvalid, e.ID)
	}
	e.Name = strings.TrimSpace(e.Name)
	if e.Name == "" {
		e.Name = e.ID
	}
	wantPath := "stories/" + e.ID + "/" + "script.xml"
	e.Path = strings.TrimSpace(strings.ReplaceAll(e.Path, "\\", "/"))
	if e.Path == "" {
		e.Path = wantPath
	}
	e.Path = filepath.ToSlash(filepath.Clean(filepath.FromSlash(e.Path)))
	if e.Path != wantPath {
		return e, fmt.Errorf("%w: story path must be %q (got %q)", ErrInvalid, wantPath, e.Path)
	}
	return e, nil
}

func sortStoriesByOrder(m *Manifest) {
	sort.SliceStable(m.Stories, func(i, j int) bool { return m.Stories[i].Order < m.Stories[j].Order })
	for i := range m.Stories {
		m.Stories[i].Order = i
	}
}

func validateManifest(root string, m *Manifest) error {
	if m.Kind != ManifestKind {
		return fmt.Errorf("%w: %s kind must be %q", ErrInvalid, ManifestFileName, ManifestKind)
	}
	if m.SchemaVersion != SchemaVersion {
		return fmt.Errorf("%w: unsupported schemaVersion %d (want %d; old project manifests are not migrated)", ErrInvalid, m.SchemaVersion, SchemaVersion)
	}
	m.Name = strings.TrimSpace(m.Name)
	if m.Name == "" {
		m.Name = filepath.Base(root)
	}
	seen := map[string]bool{}
	storyIDs := map[string]bool{}
	for i := range m.Stories {
		entry, err := normalizeStoryEntry(m.Stories[i])
		if err != nil {
			return err
		}
		if seen[entry.ID] || storyIDs[entry.ID] {
			return fmt.Errorf("%w: duplicate story id %q", ErrInvalid, entry.ID)
		}
		seen[entry.ID] = true
		storyIDs[entry.ID] = true
		m.Stories[i] = entry
		abs, err := resolveInsideRoot(root, entry.Path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("%w: story path %q escapes the project", ErrInvalid, entry.Path)
		}
	}
	sortStoriesByOrder(m)
	for i := range m.Timelines {
		entry, err := normalizeEntry(m.Timelines[i])
		if err != nil {
			return err
		}
		if seen[entry.ID] {
			return fmt.Errorf("%w: duplicate id %q (stories and timelines share one id namespace)", ErrInvalid, entry.ID)
		}
		seen[entry.ID] = true
		entry.StoryID = strings.TrimSpace(entry.StoryID)
		if entry.StoryID != "" && !storyIDs[entry.StoryID] {
			return fmt.Errorf("%w: timeline %q references unknown story %q", ErrInvalid, entry.ID, entry.StoryID)
		}
		if entry.StoryID == "" && entry.StoryRevision != 0 {
			return fmt.Errorf("%w: timeline %q has storyRevision without storyId", ErrInvalid, entry.ID)
		}
		if entry.StoryRevision < 0 {
			return fmt.Errorf("%w: timeline %q has invalid storyRevision %d", ErrInvalid, entry.ID, entry.StoryRevision)
		}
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
	// Display order is authoritative; the first timeline is the default.
	sortTimelinesByOrder(m)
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

// RenameProject changes a project's display name. The project id (its folder under
// $VIVAT_HOME/projects) and every timeline stay unchanged; the new name must be unique
// across the project store (case-insensitive).
func RenameProject(rootArg, newName string) (ProjectInfo, error) {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return ProjectInfo{}, fmt.Errorf("%w: project name is required", ErrInvalid)
	}
	if strings.ContainsAny(newName, `/\`) || newName == "." || newName == ".." {
		return ProjectInfo{}, fmt.Errorf("%w: project name %q contains path characters", ErrInvalid, newName)
	}
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return ProjectInfo{}, err
	}
	if existing, found, ferr := findStoredProjectUnlocked(newName); ferr != nil {
		return ProjectInfo{}, ferr
	} else if found && filepath.Clean(existing.Root) != filepath.Clean(p.Root) {
		return ProjectInfo{}, fmt.Errorf("%w: project %q already exists at %s", ErrExists, newName, existing.Root)
	}
	if p.Manifest.Name == newName {
		return p.Info(), nil
	}
	p.Manifest.Name = newName
	if err := p.saveUnlocked(); err != nil {
		return ProjectInfo{}, err
	}
	return p.Info(), nil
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

// Init creates a new vivat project folder with its initial timeline (时间线 01) and the shared
// resource directories. The first timeline in display order is the project's default.
// It never overwrites an existing manifest.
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
	firstID, idErr := allocateTimelineID(root, nil)
	if idErr != nil {
		return nil, idErr
	}
	firstDir := filepath.Join(root, firstID)
	firstFile := filepath.Join(firstDir, timeline.DefaultSourceFile)
	if _, err := os.Stat(firstFile); err == nil {
		return nil, fmt.Errorf("%w: %s already exists", ErrInvalid, firstFile)
	}
	doc, err := skeleton(opts)
	if err != nil {
		return nil, err
	}
	for _, dir := range []string{firstDir, filepath.Join(root, "stories"), filepath.Join(root, "sessions"), filepath.Join(root, "media"), filepath.Join(root, "fonts"), filepath.Join(root, "templates"), filepath.Join(root, "notes")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(firstFile, []byte(timeline.PrintTLML(doc)), 0o644); err != nil {
		return nil, err
	}
	m := Manifest{
		Kind: ManifestKind, SchemaVersion: SchemaVersion, Name: name,
		Stories:   []StoryEntry{},
		Timelines: []TimelineEntry{{ID: firstID, Name: InitialTimelineName, Path: firstID + "/" + timeline.DefaultSourceFile, Order: 0}},
	}
	p := &Project{Root: root, ManifestPath: manifestPath, Manifest: m}
	if err := p.saveUnlocked(); err != nil {
		_ = os.Remove(firstFile)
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

// TimelineByName resolves a timeline by its stable id, or by an exact name
// (case-insensitive) when no id matches. Ambiguous names are refused with the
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
		if strings.EqualFold(strings.TrimSpace(e.Name), name) {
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
		return nil, fmt.Errorf("%w: timeline name %q matches several timelines (%s); use a timeline id", ErrInvalid, name, strings.Join(ids, ", "))
	}
	available := make([]string, 0, len(p.Manifest.Timelines))
	for _, e := range p.Manifest.Timelines {
		available = append(available, e.ID)
	}
	return nil, fmt.Errorf("%w: timeline %q is not in project %s (available: %s)", ErrNotFound, name, p.Root, strings.Join(available, ", "))
}

// ResolveNamedTimeline resolves a project path plus a timeline id or exact
// name to the canonical timeline reference.
func ResolveNamedTimeline(rootArg, name string) (*TimelineRef, error) {
	p, err := Load(rootArg)
	if err != nil {
		return nil, err
	}
	return p.TimelineByName(name)
}

// ResolveNamedTimelines resolves a list of ids/names, or every timeline when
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
		return nil, nil, fmt.Errorf("%w: name at least one timeline id or name, or pass all", ErrInvalid)
	}
	return out, warnings, nil
}

func timelineInfo(p *Project, e TimelineEntry) TimelineInfo {
	info := TimelineInfo{ID: e.ID, Name: e.Name, StoryID: e.StoryID, StoryRevision: e.StoryRevision}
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

// DefaultTimelineID returns the first timeline's id in display order; the first
// timeline is the project's default.
func (p *Project) DefaultTimelineID() string {
	if len(p.Manifest.Timelines) == 0 {
		return ""
	}
	return p.Manifest.Timelines[0].ID
}

// RenumberTimelineOrders keeps Order contiguous 0..n-1 in slice order.
func renumberTimelineOrders(m *Manifest) {
	for i := range m.Timelines {
		m.Timelines[i].Order = i
	}
}

// Info returns the full project summary for APIs/CLI.
func (p *Project) Info() ProjectInfo {
	entries := append([]TimelineEntry(nil), p.Manifest.Timelines...)
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Order < entries[j].Order })
	out := ProjectInfo{
		OK: true, ID: filepath.Base(p.Root), Root: p.Root, ManifestPath: p.ManifestPath,
		Name: p.Manifest.Name, Stories: p.storyInfos(), Timelines: make([]TimelineInfo, 0, len(entries)),
	}
	if len(entries) > 0 {
		out.DefaultTimeline = entries[0].ID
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

// CreateTimeline adds a timeline skeleton with a generated opaque id and the
// given name (or the next unused "时间线 NN" name) at the end of the project's
// display order.
func CreateTimeline(rootArg, name string, opts CreateOptions) (TimelineInfo, error) {
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return TimelineInfo{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = nextTimelineName(&p.Manifest)
	}
	storyID := strings.TrimSpace(opts.StoryID)
	if storyID != "" {
		if _, serr := p.Story(storyID); serr != nil {
			return TimelineInfo{}, fmt.Errorf("%w: story %q is not in project %s", ErrInvalid, storyID, p.Manifest.Name)
		}
	}
	if opts.StoryRevision < 0 {
		return TimelineInfo{}, fmt.Errorf("%w: story revision must be >= 0", ErrInvalid)
	}
	id, idErr := allocateTimelineID(p.Root, &p.Manifest)
	if idErr != nil {
		return TimelineInfo{}, idErr
	}
	dir := filepath.Join(p.Root, id)
	src := filepath.Join(dir, timeline.DefaultSourceFile)
	if _, err := os.Stat(src); err == nil {
		return TimelineInfo{}, fmt.Errorf("%w: %s already exists", ErrInvalid, src)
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
	entry := TimelineEntry{ID: id, Name: name, Path: id + "/" + timeline.DefaultSourceFile, Order: nextOrder(&p.Manifest), StoryID: storyID, StoryRevision: opts.StoryRevision}
	p.Manifest.Timelines = append(p.Manifest.Timelines, entry)
	renumberTimelineOrders(&p.Manifest)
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

// DuplicateTimeline copies a timeline (referenced by id or unique name) to a
// newly generated id and appends it to the project. The copied TLML keeps its
// content and revision; the new file is independent from then on.
func DuplicateTimeline(rootArg, fromRef, name string) (TimelineInfo, error) {
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return TimelineInfo{}, err
	}
	srcIdx, serr := p.resolveTimelineIndex(fromRef)
	if serr != nil {
		return TimelineInfo{}, serr
	}
	srcRef, err := p.Timeline(p.Manifest.Timelines[srcIdx].ID)
	if err != nil {
		return TimelineInfo{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = nextTimelineName(&p.Manifest)
	}
	newID, idErr := allocateTimelineID(p.Root, &p.Manifest)
	if idErr != nil {
		return TimelineInfo{}, idErr
	}
	dstDir := filepath.Join(p.Root, newID)
	dstFile := filepath.Join(dstDir, timeline.DefaultSourceFile)
	if _, err := os.Stat(dstFile); err == nil {
		return TimelineInfo{}, fmt.Errorf("%w: %s already exists", ErrInvalid, dstFile)
	}
	if err := copyTree(srcRef.Dir, dstDir); err != nil {
		_ = os.RemoveAll(dstDir)
		return TimelineInfo{}, err
	}
	srcEntry := p.Manifest.Timelines[srcIdx]
	entry := TimelineEntry{
		ID: newID, Name: name, Path: newID + "/" + timeline.DefaultSourceFile, Order: nextOrder(&p.Manifest),
		StoryID: srcEntry.StoryID, StoryRevision: srcEntry.StoryRevision,
	}
	p.Manifest.Timelines = append(p.Manifest.Timelines, entry)
	renumberTimelineOrders(&p.Manifest)
	if err := p.saveUnlocked(); err != nil {
		_ = os.RemoveAll(dstDir)
		return TimelineInfo{}, err
	}
	return timelineInfo(p, entry), nil
}

// RenameTimeline updates any timeline's display name (referenced by id or
// unique name); ids never change.
func RenameTimeline(rootArg, ref, name string) (TimelineInfo, error) {
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return TimelineInfo{}, err
	}
	i, rerr := p.resolveTimelineIndex(ref)
	if rerr != nil {
		return TimelineInfo{}, rerr
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return TimelineInfo{}, fmt.Errorf("%w: timeline name is required", ErrInvalid)
	}
	p.Manifest.Timelines[i].Name = name
	if err := p.saveUnlocked(); err != nil {
		return TimelineInfo{}, err
	}
	return timelineInfo(p, p.Manifest.Timelines[i]), nil
}

// RemoveTimeline removes any timeline (referenced by id or unique name) from
// the manifest and deletes its directory. A project must keep at least one
// timeline; removing the first timeline makes the next one the default.
func RemoveTimeline(rootArg, ref string) (ProjectInfo, error) {
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return ProjectInfo{}, err
	}
	i, rerr := p.resolveTimelineIndex(ref)
	if rerr != nil {
		return ProjectInfo{}, rerr
	}
	if len(p.Manifest.Timelines) <= 1 {
		return ProjectInfo{}, fmt.Errorf("%w: cannot remove the project's last timeline", ErrInvalid)
	}
	entry := p.Manifest.Timelines[i]
	refObj, err := p.Timeline(entry.ID)
	if err != nil {
		return ProjectInfo{}, err
	}
	// Only delete the timeline's own directory; refuse if it is the project root
	// or a shared directory (manifest validation normally prevents this).
	first := strings.SplitN(filepath.ToSlash(refObj.Entry.Path), "/", 2)[0]
	if refObj.Dir == p.Root || reservedIDs[first] {
		return ProjectInfo{}, fmt.Errorf("%w: timeline path %s cannot be deleted safely", ErrInvalid, refObj.Dir)
	}
	if err := os.RemoveAll(refObj.Dir); err != nil {
		return ProjectInfo{}, err
	}
	p.Manifest.Timelines = append(p.Manifest.Timelines[:i], p.Manifest.Timelines[i+1:]...)
	renumberTimelineOrders(&p.Manifest)
	if err := p.saveUnlocked(); err != nil {
		return ProjectInfo{}, err
	}
	return p.Info(), nil
}

// MoveTimeline moves a timeline (referenced by id or unique name) to a 0-based
// position in the project's display order; position 0 makes it the default
// timeline. Order is the single source of truth for the default timeline.
func MoveTimeline(rootArg, ref string, to int) (ProjectInfo, error) {
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return ProjectInfo{}, err
	}
	i, rerr := p.resolveTimelineIndex(ref)
	if rerr != nil {
		return ProjectInfo{}, rerr
	}
	total := len(p.Manifest.Timelines)
	if to < 0 || to >= total {
		return ProjectInfo{}, fmt.Errorf("%w: position %d is out of range (0..%d)", ErrInvalid, to, total-1)
	}
	if i == to {
		return p.Info(), nil
	}
	entry := p.Manifest.Timelines[i]
	p.Manifest.Timelines = append(p.Manifest.Timelines[:i], p.Manifest.Timelines[i+1:]...)
	p.Manifest.Timelines = append(p.Manifest.Timelines, TimelineEntry{})
	copy(p.Manifest.Timelines[to+1:], p.Manifest.Timelines[to:])
	p.Manifest.Timelines[to] = entry
	renumberTimelineOrders(&p.Manifest)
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
