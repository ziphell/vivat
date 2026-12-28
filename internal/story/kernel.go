package story

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/pathx"
)

// KernelSchemaVersion is the ip-source@1 document version.
const KernelSchemaVersion = 1

// DefaultKernelFile is the IP kernel file inside a story directory (XML source).
const DefaultKernelFile = "ip.xml"

// Kernel is the IP core (ip-source@1): the medium-agnostic canon that several
// adaptations (novel, script, game…) anchor to — character sheets, truth facts
// and the event graph (canon events plus optional variant-route events).
type Kernel struct {
	Version    int         `json:"version"`
	Name       string      `json:"name,omitempty"`
	Revision   int         `json:"revision,omitempty"`
	Characters []Character `json:"characters,omitempty"`
	Facts      []Fact      `json:"facts,omitempty"`
	Events     []Event     `json:"events"`
}

// Event is one canon event: what happens, who takes part, which earlier events
// it requires, and whether it belongs to the main canon or an alternate route
// (Variant). Adaptations anchor to events by id (Beat.Covers / Document.Omits).
type Event struct {
	ID         string   `json:"id"`
	Title      string   `json:"title,omitempty"`
	Summary    string   `json:"summary,omitempty"`
	StoryTime  string   `json:"storyTime,omitempty"`
	Characters []string `json:"characters,omitempty"` // participants
	Requires   []string `json:"requires,omitempty"`   // prerequisite event ids
	Variant    bool     `json:"variant,omitempty"`    // alternate-route event, not main canon
}

// KernelCounts is the kernel size summary.
type KernelCounts struct {
	Characters int `json:"characters"`
	Facts      int `json:"facts"`
	Events     int `json:"events"`
	Variants   int `json:"variants"`
}

// NewKernel returns an empty ip-source document at revision 0.
func NewKernel(name string) *Kernel {
	return &Kernel{Version: KernelSchemaVersion, Name: strings.TrimSpace(name), Events: []Event{}}
}

// Counts walks the kernel once.
func (k *Kernel) Counts() KernelCounts {
	c := KernelCounts{Characters: len(k.Characters), Facts: len(k.Facts), Events: len(k.Events)}
	for i := range k.Events {
		if k.Events[i].Variant {
			c.Variants++
		}
	}
	return c
}

// ResolveKernelSource resolves a kernel argument: a directory holding ip.xml
// or the kernel file itself.
func ResolveKernelSource(arg string) (file string, dir string, err error) {
	arg = pathx.Normalize(strings.TrimSpace(arg))
	if arg == "" {
		return "", "", errors.New("kernel path is required")
	}
	info, err := os.Stat(arg)
	if err == nil {
		if info.IsDir() {
			return filepath.Join(arg, DefaultKernelFile), arg, nil
		}
		return arg, filepath.Dir(arg), nil
	}
	if !os.IsNotExist(err) {
		return "", "", err
	}
	if strings.EqualFold(filepath.Ext(arg), ".xml") {
		return arg, filepath.Dir(arg), nil
	}
	return filepath.Join(arg, DefaultKernelFile), arg, nil
}

// ResolveKernelCreatePath returns the file to write for `story kernel create`.
func ResolveKernelCreatePath(arg string) (string, error) {
	arg = pathx.Normalize(strings.TrimSpace(arg))
	if arg == "" {
		return "", errors.New("kernel path is required")
	}
	if info, err := os.Stat(arg); err == nil {
		if info.IsDir() {
			return filepath.Join(arg, DefaultKernelFile), nil
		}
		return arg, nil
	}
	if strings.EqualFold(filepath.Ext(arg), ".xml") {
		return arg, nil
	}
	return filepath.Join(arg, DefaultKernelFile), nil
}

// LoadKernelFile reads and validates an ip-source XML kernel.
func LoadKernelFile(file string) (*Kernel, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	k, err := ParseKernelXML(raw)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	if err := k.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return k, nil
}

// Marshal returns the canonical XML source bytes.
func (k *Kernel) Marshal() ([]byte, error) {
	k.normalize()
	return []byte(PrintKernelXML(k)), nil
}

// SaveKernelFile writes the kernel as canonical XML, creating parent dirs.
func SaveKernelFile(file string, k *Kernel) error {
	raw, err := k.Marshal()
	if err != nil {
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
	return os.WriteFile(file, raw, perm)
}

func (k *Kernel) normalize() {
	if k.Version == 0 {
		k.Version = KernelSchemaVersion
	}
	if k.Events == nil {
		k.Events = []Event{}
	}
}

// Validate checks the structural invariants of a kernel: version, unique ids,
// event requires references, and participants declared when the cast is
// declared.
func (k *Kernel) Validate() error {
	if k == nil {
		return errors.New("nil kernel")
	}
	if k.Version != KernelSchemaVersion {
		return fmt.Errorf("unsupported ip-source version %d (want %d)", k.Version, KernelSchemaVersion)
	}
	charIDs := map[string]bool{}
	for i := range k.Characters {
		c := &k.Characters[i]
		c.ID = strings.TrimSpace(c.ID)
		if c.ID == "" {
			return fmt.Errorf("character %d: id is required", i+1)
		}
		if charIDs[c.ID] {
			return fmt.Errorf("duplicate character id %q", c.ID)
		}
		charIDs[c.ID] = true
	}
	factIDs := map[string]bool{}
	for i := range k.Facts {
		f := &k.Facts[i]
		f.ID = strings.TrimSpace(f.ID)
		if f.ID == "" {
			return fmt.Errorf("fact %d: id is required", i+1)
		}
		if factIDs[f.ID] {
			return fmt.Errorf("duplicate fact id %q", f.ID)
		}
		factIDs[f.ID] = true
	}
	eventIDs := map[string]bool{}
	for i := range k.Events {
		ev := &k.Events[i]
		ev.ID = strings.TrimSpace(ev.ID)
		if ev.ID == "" {
			return fmt.Errorf("event %d: id is required", i+1)
		}
		if eventIDs[ev.ID] {
			return fmt.Errorf("duplicate event id %q", ev.ID)
		}
		eventIDs[ev.ID] = true
	}
	for i := range k.Events {
		ev := &k.Events[i]
		for _, req := range ev.Requires {
			if !eventIDs[req] {
				return fmt.Errorf("event %s: requires unknown event %q", ev.ID, req)
			}
			if req == ev.ID {
				return fmt.Errorf("event %s: requires itself", ev.ID)
			}
		}
		if len(k.Characters) > 0 {
			for _, cid := range ev.Characters {
				if !charIDs[cid] {
					return fmt.Errorf("event %s: unknown character %q", ev.ID, cid)
				}
			}
		}
	}
	return nil
}
