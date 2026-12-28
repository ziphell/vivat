package story

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// SeriesSchemaVersion is the series-source document version.
const SeriesSchemaVersion = 1

// DefaultSeriesFile is the series manifest inside a series directory.
const DefaultSeriesFile = "series.xml"

// Series is a series-source@1 document (series.xml): an ordered list of
// episodes — each an ordinary script-source document — that share continuity.
// Writing episode N inherits the ledgers of episodes 1..N-1 (see SeriesCarry):
// what characters know, their last state, relations, memories and what the
// audience has been told carry over by fact / character id.
type Series struct {
	Version  int             `json:"version"`
	Name     string          `json:"name,omitempty"`
	Revision int             `json:"revision,omitempty"`
	Episodes []SeriesEpisode `json:"episodes"`
}

// SeriesEpisode is one entry of the series: Id is the series-local episode id
// (used as the carry label, e.g. ep01), Path is relative to the series file's
// directory (a script.xml file or the directory that holds it), Title optional.
type SeriesEpisode struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	Title string `json:"title,omitempty"`
}

// NewSeries returns an empty series-source document at revision 0.
func NewSeries(name string) *Series {
	return &Series{Version: SeriesSchemaVersion, Name: strings.TrimSpace(name), Episodes: []SeriesEpisode{}}
}

// ResolveSeriesSource resolves a series argument: a directory holding
// series.xml or the series file itself.
func ResolveSeriesSource(arg string) (file string, dir string, err error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "", "", errors.New("series source path is required")
	}
	if info, serr := os.Stat(arg); serr == nil {
		if info.IsDir() {
			return filepath.Join(arg, DefaultSeriesFile), arg, nil
		}
		return arg, filepath.Dir(arg), nil
	} else if !os.IsNotExist(serr) {
		return "", "", serr
	}
	if strings.EqualFold(filepath.Ext(arg), ".xml") {
		return arg, filepath.Dir(arg), nil
	}
	return filepath.Join(arg, DefaultSeriesFile), arg, nil
}

// ResolveSeriesCreatePath returns the file to write for `story series create`.
func ResolveSeriesCreatePath(arg string) (string, error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "", errors.New("series path is required")
	}
	if info, err := os.Stat(arg); err == nil {
		if info.IsDir() {
			return filepath.Join(arg, DefaultSeriesFile), nil
		}
		return arg, nil
	}
	if strings.EqualFold(filepath.Ext(arg), ".xml") {
		return arg, nil
	}
	return filepath.Join(arg, DefaultSeriesFile), nil
}

// Validate checks the structural invariants of the series manifest.
func (s *Series) Validate() error {
	if s == nil {
		return errors.New("nil series")
	}
	if s.Version != SeriesSchemaVersion {
		return fmt.Errorf("unsupported series-source version %d (want %d)", s.Version, SeriesSchemaVersion)
	}
	seenID := map[string]bool{}
	seenPath := map[string]bool{}
	for i := range s.Episodes {
		ep := &s.Episodes[i]
		ep.ID = strings.TrimSpace(ep.ID)
		ep.Path = strings.TrimSpace(ep.Path)
		if ep.ID == "" {
			return fmt.Errorf("episode %d: id is required", i+1)
		}
		if seenID[ep.ID] {
			return fmt.Errorf("duplicate episode id %q", ep.ID)
		}
		seenID[ep.ID] = true
		if ep.Path == "" {
			return fmt.Errorf("episode %s: path is required", ep.ID)
		}
		norm := strings.ToLower(filepath.ToSlash(filepath.Clean(ep.Path)))
		if seenPath[norm] {
			return fmt.Errorf("episode %s: path %q is already listed", ep.ID, ep.Path)
		}
		seenPath[norm] = true
	}
	return nil
}

// SeriesEpisodePath resolves an episode entry to its script file (a path with
// an .xml suffix is the file; anything else is the directory holding
// script.xml). Relative paths are relative to the series file's directory.
func SeriesEpisodePath(seriesFile string, ep SeriesEpisode) string {
	p := filepath.FromSlash(strings.TrimSpace(ep.Path))
	if p == "" {
		return ""
	}
	full := p
	if !filepath.IsAbs(p) {
		full = filepath.Join(filepath.Dir(seriesFile), p)
	}
	if strings.EqualFold(filepath.Ext(full), ".xml") {
		return full
	}
	return filepath.Join(full, DefaultSourceFile)
}

// PrintSeriesXML renders a series-source@1 manifest as canonical XML.
func PrintSeriesXML(s *Series) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	var root attrBuf
	root.addAlways("version", strconv.Itoa(SeriesSchemaVersion))
	root.add("name", s.Name)
	root.addAlways("revision", strconv.Itoa(s.Revision))
	if len(s.Episodes) == 0 {
		fmt.Fprintf(&b, "<series%s/>\n", root.String())
		return b.String()
	}
	fmt.Fprintf(&b, "<series%s>\n", root.String())
	for i := range s.Episodes {
		ep := &s.Episodes[i]
		var a attrBuf
		a.add("id", ep.ID)
		a.add("path", ep.Path)
		a.add("title", ep.Title)
		printXMLLeaf(&b, "  ", "episode", a.String(), "")
	}
	b.WriteString("</series>\n")
	return b.String()
}

// ParseSeriesXML parses a series-source@1 manifest.
func ParseSeriesXML(src []byte) (*Series, error) {
	root, err := parseXMLTree(src)
	if err != nil {
		return nil, err
	}
	if root.name != "series" {
		return nil, fmt.Errorf("root element is <%s>, want <series>", root.name)
	}
	if err := checkXMLAttrs(root, "version", "name", "revision"); err != nil {
		return nil, err
	}
	if err := requireContainerText(root); err != nil {
		return nil, err
	}
	version, err := xmlInt(root.attrs["version"], SeriesSchemaVersion)
	if err != nil {
		return nil, fmt.Errorf("<series>: version: %w", err)
	}
	if version != SeriesSchemaVersion {
		return nil, fmt.Errorf("unsupported series-source version %d (want %d)", version, SeriesSchemaVersion)
	}
	revision, err := xmlInt(root.attrs["revision"], 0)
	if err != nil {
		return nil, fmt.Errorf("<series>: revision: %w", err)
	}
	s := &Series{
		Version:  version,
		Name:     strings.TrimSpace(root.attrs["name"]),
		Revision: revision,
		Episodes: []SeriesEpisode{},
	}
	for _, ch := range root.children {
		if ch.name != "episode" {
			return nil, fmt.Errorf("<series>: unknown element <%s>", ch.name)
		}
		if err := checkXMLAttrs(ch, "id", "path", "title"); err != nil {
			return nil, fmt.Errorf("<episode>: %w", err)
		}
		if err := requireLeaf(ch); err != nil {
			return nil, fmt.Errorf("<episode>: %w", err)
		}
		s.Episodes = append(s.Episodes, SeriesEpisode{
			ID:    strings.TrimSpace(ch.attrs["id"]),
			Path:  strings.TrimSpace(ch.attrs["path"]),
			Title: strings.TrimSpace(ch.attrs["title"]),
		})
	}
	return s, nil
}

// LoadSeriesFile reads and validates a series manifest.
func LoadSeriesFile(file string) (*Series, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	s, err := ParseSeriesXML(raw)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	if err := s.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return s, nil
}

// SaveSeriesFile writes the series manifest as canonical XML.
func SaveSeriesFile(file string, s *Series) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if dir := filepath.Dir(file); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	perm := os.FileMode(0o644)
	if info, err := os.Stat(file); err == nil {
		perm = info.Mode().Perm()
	}
	return os.WriteFile(file, []byte(PrintSeriesXML(s)), perm)
}

// ApplySeries applies one atomic ops batch to a copy of the series manifest
// and returns it with Revision incremented (same CAS pattern as story docs).
func ApplySeries(s *Series, ops []Op) (*Series, []string, error) {
	if s == nil {
		return nil, nil, errors.New("no series given")
	}
	if len(ops) == 0 {
		return nil, nil, errors.New("no operations given")
	}
	if len(ops) > MaxOpsPerApply {
		return nil, nil, fmt.Errorf("too many operations in one batch (%d > %d)", len(ops), MaxOpsPerApply)
	}
	next := s.clone()
	if next.Episodes == nil {
		next.Episodes = []SeriesEpisode{}
	}
	notes := make([]string, 0, len(ops))
	for i, op := range ops {
		name := opName(op)
		if name == "" {
			return nil, nil, fmt.Errorf("operation %d: missing op name", i+1)
		}
		if err := applySeriesOp(next, name, op, &notes); err != nil {
			return nil, nil, fmt.Errorf("operation %d (%s): %w", i+1, name, err)
		}
	}
	if err := next.Validate(); err != nil {
		return nil, nil, fmt.Errorf("result is invalid: %w", err)
	}
	next.Revision++
	return next, notes, nil
}

func seriesEpisodeIDs(s *Series) []string {
	ids := make([]string, len(s.Episodes))
	for i := range s.Episodes {
		ids[i] = s.Episodes[i].ID
	}
	return ids
}

func findSeriesEpisode(s *Series, id string) (*SeriesEpisode, int, error) {
	for i := range s.Episodes {
		if strings.TrimSpace(s.Episodes[i].ID) == id {
			return &s.Episodes[i], i, nil
		}
	}
	return nil, -1, fmt.Errorf("episode %q not found", id)
}

func applySeriesOp(s *Series, name string, op Op, notes *[]string) error {
	switch name {
	case "set_meta":
		if v, present, err := opStrVal(op, "name"); err != nil {
			return err
		} else if present {
			s.Name = v
		}
		*notes = append(*notes, "meta updated")
		return nil
	case "add_episode":
		used := map[string]bool{}
		for i := range s.Episodes {
			used[s.Episodes[i].ID] = true
		}
		ep := SeriesEpisode{}
		if id, ok := opString(op, "id"); ok {
			if used[id] {
				return fmt.Errorf("episode id %q is already in use", id)
			}
			ep.ID = id
		} else {
			ep.ID = pickID("ep", used)
		}
		path, ok := opString(op, "path")
		if !ok {
			return errors.New("path is required")
		}
		ep.Path = path
		if title, present, err := opStrVal(op, "title"); err != nil {
			return err
		} else if present {
			ep.Title = title
		}
		idx, _, err := insertIndex(op, seriesEpisodeIDs(s), "episode")
		if err != nil {
			return err
		}
		s.Episodes = insertAt(s.Episodes, idx, ep)
		*notes = append(*notes, fmt.Sprintf("added episode %s (%s)", ep.ID, ep.Path))
		return nil
	case "update_episode":
		id, ok := opString(op, "episode")
		if !ok {
			return errors.New("episode is required")
		}
		ep, _, err := findSeriesEpisode(s, id)
		if err != nil {
			return err
		}
		if path, present, err := opStrVal(op, "path"); err != nil {
			return err
		} else if present {
			if path == "" {
				return errors.New("path must not be empty")
			}
			ep.Path = path
		}
		if title, present, err := opStrVal(op, "title"); err != nil {
			return err
		} else if present {
			ep.Title = title
		}
		*notes = append(*notes, fmt.Sprintf("updated episode %s", ep.ID))
		return nil
	case "move_episode":
		id, ok := opString(op, "episode")
		if !ok {
			return errors.New("episode is required")
		}
		_, cur, err := findSeriesEpisode(s, id)
		if err != nil {
			return err
		}
		ep := s.Episodes[cur]
		rest := make([]SeriesEpisode, 0, len(s.Episodes)-1)
		rest = append(rest, s.Episodes[:cur]...)
		rest = append(rest, s.Episodes[cur+1:]...)
		ids := make([]string, len(rest))
		for i := range rest {
			ids[i] = rest[i].ID
		}
		target, used, err := insertIndex(op, ids, "episode")
		if err != nil {
			return err
		}
		if !used {
			return errors.New("after or index is required")
		}
		s.Episodes = insertAt(rest, target, ep)
		*notes = append(*notes, fmt.Sprintf("moved episode %s to index %d", id, target))
		return nil
	case "remove_episode":
		id, ok := opString(op, "episode")
		if !ok {
			return errors.New("episode is required")
		}
		_, idx, err := findSeriesEpisode(s, id)
		if err != nil {
			return err
		}
		s.Episodes = append(s.Episodes[:idx], s.Episodes[idx+1:]...)
		*notes = append(*notes, fmt.Sprintf("removed episode %s", id))
		return nil
	}
	return fmt.Errorf("unknown op %q", name)
}
