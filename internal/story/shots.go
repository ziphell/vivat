package story

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ShotsSchemaVersion is the shot production ledger format version.
const ShotsSchemaVersion = 1

// DefaultShotsFile is the shot production ledger beside script.xml.
const DefaultShotsFile = "shots.xml"

// Shots is a shots-source@1 production ledger (shots.xml): an attached sidecar
// of one episode script. It stores decisions only — which take is selected /
// approved, requirement overrides (prompt / refs / provider / model /
// durationSec), and explicit takes for media without a generation job.
// Requirement text, candidate takes derived from jobs, staleness and coverage
// are computed at read time (see shots_board.go).
//
// Entries are keyed by the script's shot block id; the ledger has no id space
// of its own and script.xml never points at it.
type Shots struct {
	Version     int         `json:"version"`
	Name        string      `json:"name,omitempty"`
	Revision    int         `json:"revision,omitempty"`
	StylePrompt string      `json:"stylePrompt,omitempty"`
	StyleRefs   []string    `json:"styleRefs,omitempty"`
	Provider    string      `json:"provider,omitempty"`
	Model       string      `json:"model,omitempty"`
	Entries     []ShotEntry `json:"shots"`
}

// ShotEntry is the ledger record of one shot block.
type ShotEntry struct {
	Block       string         `json:"block"`
	Selected    string         `json:"selected,omitempty"`
	Approved    bool           `json:"approved,omitempty"`
	Prompt      string         `json:"prompt,omitempty"`
	Refs        []string       `json:"refs,omitempty"`
	Provider    string         `json:"provider,omitempty"`
	Model       string         `json:"model,omitempty"`
	DurationSec float64        `json:"durationSec,omitempty"`
	Note        string         `json:"note,omitempty"`
	Takes       []ExplicitTake `json:"takes,omitempty"`
}

// ExplicitTake is media attached to a shot directly in the ledger: an asset
// without a generation job (an upload, stock footage, a manual pick) or a
// link to an existing job (attaching an ordinary generation after the fact).
// Asset or Job is required; Job takes carry the requirement fingerprint the
// link was made against so a later script edit still marks them stale.
type ExplicitTake struct {
	Asset       string `json:"asset,omitempty"`
	Job         string `json:"job,omitempty"`
	Requirement string `json:"requirement,omitempty"`
	Note        string `json:"note,omitempty"`
}

// NewShots returns an empty shots-source ledger at revision 0.
func NewShots(name string) *Shots {
	return &Shots{Version: ShotsSchemaVersion, Name: strings.TrimSpace(name), Entries: []ShotEntry{}}
}

// entry returns the entry for a block id, or nil.
func (s *Shots) entry(block string) *ShotEntry {
	if s == nil {
		return nil
	}
	block = strings.TrimSpace(block)
	for i := range s.Entries {
		if strings.TrimSpace(s.Entries[i].Block) == block {
			return &s.Entries[i]
		}
	}
	return nil
}

// clone returns a deep copy of the ledger for ApplyShots's copy-on-write batch.
func (s *Shots) clone() *Shots {
	if s == nil {
		return nil
	}
	n := *s
	n.StyleRefs = cpStrings(s.StyleRefs)
	n.Entries = nil
	if len(s.Entries) > 0 {
		n.Entries = make([]ShotEntry, len(s.Entries))
		for i := range s.Entries {
			e := s.Entries[i]
			e.Refs = cpStrings(e.Refs)
			if len(e.Takes) > 0 {
				e.Takes = append([]ExplicitTake(nil), e.Takes...)
			} else {
				e.Takes = nil
			}
			n.Entries[i] = e
		}
	}
	return &n
}

// Validate checks the structural invariants of the ledger.
func (s *Shots) Validate() error {
	if s == nil {
		return errors.New("nil shots ledger")
	}
	if s.Version != ShotsSchemaVersion {
		return fmt.Errorf("unsupported shots-source version %d (want %d)", s.Version, ShotsSchemaVersion)
	}
	if s.Revision < 0 {
		return fmt.Errorf("revision must be >= 0")
	}
	seenBlock := map[string]bool{}
	for i := range s.Entries {
		e := &s.Entries[i]
		e.Block = strings.TrimSpace(e.Block)
		e.Selected = strings.TrimSpace(e.Selected)
		e.Prompt = strings.TrimSpace(e.Prompt)
		e.Provider = strings.TrimSpace(e.Provider)
		e.Model = strings.TrimSpace(e.Model)
		e.Note = strings.TrimSpace(e.Note)
		if e.Block == "" {
			return fmt.Errorf("shot entry %d: block is required", i+1)
		}
		if seenBlock[e.Block] {
			return fmt.Errorf("duplicate shot entry for block %q", e.Block)
		}
		seenBlock[e.Block] = true
		if e.Approved && e.Selected == "" {
			return fmt.Errorf("shot %s: approved requires selected", e.Block)
		}
		if e.DurationSec < 0 {
			return fmt.Errorf("shot %s: durationSec must be >= 0", e.Block)
		}
		for j, r := range e.Refs {
			if strings.TrimSpace(r) == "" {
				return fmt.Errorf("shot %s: refs[%d] is empty", e.Block, j)
			}
		}
		seenTake := map[string]bool{}
		for j := range e.Takes {
			t := &e.Takes[j]
			t.Asset = strings.TrimSpace(t.Asset)
			t.Job = strings.TrimSpace(t.Job)
			t.Requirement = strings.TrimSpace(t.Requirement)
			t.Note = strings.TrimSpace(t.Note)
			if (t.Asset == "") == (t.Job == "") {
				return fmt.Errorf("shot %s: take %d: exactly one of asset or job is required", e.Block, j+1)
			}
			key := "asset:" + t.Asset
			if t.Job != "" {
				key = "job:" + t.Job
			}
			if seenTake[key] {
				return fmt.Errorf("shot %s: duplicate take %s", e.Block, key)
			}
			seenTake[key] = true
		}
	}
	for j, r := range s.StyleRefs {
		if strings.TrimSpace(r) == "" {
			return fmt.Errorf("styleRefs[%d] is empty", j)
		}
	}
	return nil
}

// PrintShotsXML renders a shots-source@1 ledger as canonical XML.
func PrintShotsXML(s *Shots) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	var root attrBuf
	root.addAlways("version", strconv.Itoa(ShotsSchemaVersion))
	root.add("name", s.Name)
	root.addAlways("revision", strconv.Itoa(s.Revision))
	root.add("stylePrompt", s.StylePrompt)
	root.addCSV("styleRefs", s.StyleRefs)
	root.add("provider", s.Provider)
	root.add("model", s.Model)
	if len(s.Entries) == 0 {
		fmt.Fprintf(&b, "<shots%s/>\n", root.String())
		return b.String()
	}
	fmt.Fprintf(&b, "<shots%s>\n", root.String())
	for i := range s.Entries {
		e := &s.Entries[i]
		var a attrBuf
		a.add("block", e.Block)
		a.add("selected", e.Selected)
		a.addBool("approved", e.Approved)
		a.add("prompt", e.Prompt)
		a.addCSV("refs", e.Refs)
		a.add("provider", e.Provider)
		a.add("model", e.Model)
		a.addFloat("durationSec", e.DurationSec)
		a.add("note", e.Note)
		if len(e.Takes) == 0 {
			printXMLLeaf(&b, "  ", "shot", a.String(), "")
			continue
		}
		fmt.Fprintf(&b, "  <shot%s>\n", a.String())
		for j := range e.Takes {
			var ta attrBuf
			ta.add("asset", e.Takes[j].Asset)
			ta.add("job", e.Takes[j].Job)
			ta.add("requirement", e.Takes[j].Requirement)
			ta.add("note", e.Takes[j].Note)
			printXMLLeaf(&b, "    ", "take", ta.String(), "")
		}
		b.WriteString("  </shot>\n")
	}
	b.WriteString("</shots>\n")
	return b.String()
}

// ParseShotsXML parses a shots-source@1 ledger. The parser is strict: unknown
// elements or attributes, stray text and invalid values are errors.
func ParseShotsXML(src []byte) (*Shots, error) {
	root, err := parseXMLTree(src)
	if err != nil {
		return nil, err
	}
	if root.name != "shots" {
		return nil, fmt.Errorf("root element is <%s>, want <shots>", root.name)
	}
	if err := checkXMLAttrs(root, "version", "name", "revision", "stylePrompt", "styleRefs", "provider", "model"); err != nil {
		return nil, err
	}
	if err := requireContainerText(root); err != nil {
		return nil, err
	}
	version, err := xmlInt(root.attrs["version"], ShotsSchemaVersion)
	if err != nil {
		return nil, fmt.Errorf("<shots>: version: %w", err)
	}
	if version != ShotsSchemaVersion {
		return nil, fmt.Errorf("unsupported shots-source version %d (want %d)", version, ShotsSchemaVersion)
	}
	revision, err := xmlInt(root.attrs["revision"], 0)
	if err != nil {
		return nil, fmt.Errorf("<shots>: revision: %w", err)
	}
	s := &Shots{
		Version:     version,
		Name:        strings.TrimSpace(root.attrs["name"]),
		Revision:    revision,
		StylePrompt: strings.TrimSpace(root.attrs["stylePrompt"]),
		StyleRefs:   xmlCSV(root.attrs["styleRefs"]),
		Provider:    strings.TrimSpace(root.attrs["provider"]),
		Model:       strings.TrimSpace(root.attrs["model"]),
		Entries:     []ShotEntry{},
	}
	for _, ch := range root.children {
		if ch.name != "shot" {
			return nil, fmt.Errorf("<shots>: unknown element <%s>", ch.name)
		}
		if err := checkXMLAttrs(ch, "block", "selected", "approved", "prompt", "refs", "provider", "model", "durationSec", "note"); err != nil {
			return nil, fmt.Errorf("<shot>: %w", err)
		}
		if err := requireContainerText(ch); err != nil {
			return nil, fmt.Errorf("<shot %s>: %w", ch.attrs["block"], err)
		}
		approved, berr := xmlBool(ch.attrs["approved"])
		if berr != nil {
			return nil, fmt.Errorf("<shot %s>: approved: %w", ch.attrs["block"], berr)
		}
		dur, derr := xmlFloat(ch.attrs["durationSec"])
		if derr != nil {
			return nil, fmt.Errorf("<shot %s>: durationSec: %w", ch.attrs["block"], derr)
		}
		e := ShotEntry{
			Block:       strings.TrimSpace(ch.attrs["block"]),
			Selected:    strings.TrimSpace(ch.attrs["selected"]),
			Approved:    approved,
			Prompt:      strings.TrimSpace(ch.attrs["prompt"]),
			Refs:        xmlCSV(ch.attrs["refs"]),
			Provider:    strings.TrimSpace(ch.attrs["provider"]),
			Model:       strings.TrimSpace(ch.attrs["model"]),
			DurationSec: dur,
			Note:        strings.TrimSpace(ch.attrs["note"]),
		}
		for _, tc := range ch.children {
			if tc.name != "take" {
				return nil, fmt.Errorf("<shot %s>: unknown element <%s>", e.Block, tc.name)
			}
			if err := checkXMLAttrs(tc, "asset", "job", "requirement", "note"); err != nil {
				return nil, fmt.Errorf("<take>: %w", err)
			}
			if err := requireLeaf(tc); err != nil {
				return nil, fmt.Errorf("<take>: %w", err)
			}
			if err := requireContainerText(tc); err != nil {
				return nil, fmt.Errorf("<take>: %w", err)
			}
			e.Takes = append(e.Takes, ExplicitTake{
				Asset:       strings.TrimSpace(tc.attrs["asset"]),
				Job:         strings.TrimSpace(tc.attrs["job"]),
				Requirement: strings.TrimSpace(tc.attrs["requirement"]),
				Note:        strings.TrimSpace(tc.attrs["note"]),
			})
		}
		s.Entries = append(s.Entries, e)
	}
	return s, nil
}

// LoadShotsFile reads and validates a shots ledger.
func LoadShotsFile(file string) (*Shots, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	s, err := ParseShotsXML(raw)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	if err := s.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return s, nil
}

// SaveShotsFile writes the ledger as canonical XML.
func SaveShotsFile(file string, s *Shots) error {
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
	return os.WriteFile(file, []byte(PrintShotsXML(s)), perm)
}

// ShotsForScript returns the sibling ledger path of a script.xml and whether
// it exists.
func ShotsForScript(scriptFile string) (path string, exists bool) {
	path = filepath.Join(filepath.Dir(scriptFile), DefaultShotsFile)
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return path, true
	}
	return path, false
}

// ShotsFileBeside returns the ledger path beside an episode argument (a story
// directory, a script.xml path, or a shots.xml path itself).
func ShotsFileBeside(arg string) string {
	arg = strings.TrimSpace(arg)
	if info, err := os.Stat(arg); err == nil {
		if info.IsDir() {
			return filepath.Join(arg, DefaultShotsFile)
		}
		if strings.EqualFold(filepath.Base(arg), DefaultShotsFile) {
			return arg
		}
		return filepath.Join(filepath.Dir(arg), DefaultShotsFile)
	}
	if strings.EqualFold(filepath.Ext(arg), ".xml") {
		if strings.EqualFold(filepath.Base(arg), DefaultShotsFile) {
			return arg
		}
		return filepath.Join(filepath.Dir(arg), DefaultShotsFile)
	}
	return filepath.Join(arg, DefaultShotsFile)
}
