// Package draft keeps an optional, plain-file scratch manifest inside a working
// directory (draft.json). A draft is not a global entity: it lives beside the
// files it describes, has no registry and no unique name — the directory is the
// context. Items reference immutable assets (asset_…), jobs (job_…) or a
// timeline directory; the draft never stores media copies.
package draft

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/pathx"
)

// Format is the draft manifest format identifier.
const Format = "vivat.draft@1"

// FileName is the manifest file looked up in a draft directory.
const FileName = "draft.json"

// Item is one entry of a draft.
type Item struct {
	// ID is the draft-local handle (d1, d2, …) used by pick / rm.
	ID string `json:"id"`
	// Kind is asset | job | timeline.
	Kind    string    `json:"kind"`
	Asset   string    `json:"asset,omitempty"`
	Job     string    `json:"job,omitempty"`
	Path    string    `json:"path,omitempty"` // relative to the draft directory
	Role    string    `json:"role,omitempty"` // free-form: input | ref | take | final | note …
	Note    string    `json:"note,omitempty"`
	AddedAt time.Time `json:"addedAt"`
}

// Draft is the manifest stored as draft.json.
type Draft struct {
	Format    string    `json:"format"`
	Name      string    `json:"name,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	// Selected is the item id the draft currently points at ("" = none).
	Selected string `json:"selected,omitempty"`
	Items    []Item `json:"items"`
}

// Path returns the manifest path in dir.
func Path(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	return filepath.Join(dir, FileName)
}

// Init creates a new draft.json in dir (dir must exist or be created).
func Init(dir, name string, force bool) (*Draft, string, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	abs, err := pathx.Abs(dir)
	if err != nil {
		return nil, "", err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, "", err
	}
	path := filepath.Join(abs, FileName)
	if _, serr := os.Stat(path); serr == nil && !force {
		return nil, path, fmt.Errorf("%s already exists (use --force to start over)", path)
	}
	now := time.Now().UTC()
	name = strings.TrimSpace(name)
	if name == "" {
		name = filepath.Base(abs)
	}
	d := &Draft{Format: Format, Name: name, CreatedAt: now, UpdatedAt: now, Items: []Item{}}
	if err := Save(abs, d); err != nil {
		return nil, path, err
	}
	return d, path, nil
}

// Load reads draft.json from dir.
func Load(dir string) (*Draft, string, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	abs, err := pathx.Abs(dir)
	if err != nil {
		return nil, "", err
	}
	path := filepath.Join(abs, FileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, path, fmt.Errorf("no %s in %s — run `vivat draft init` there first", FileName, abs)
		}
		return nil, path, err
	}
	d := &Draft{}
	if err := json.Unmarshal(raw, d); err != nil {
		return nil, path, fmt.Errorf("parse %s: %w", path, err)
	}
	if d.Format == "" {
		d.Format = Format
	}
	if d.Items == nil {
		d.Items = []Item{}
	}
	d.CreatedAt = d.CreatedAt.UTC()
	d.UpdatedAt = d.UpdatedAt.UTC()
	return d, path, nil
}

// Save writes draft.json atomically.
func Save(dir string, d *Draft) error {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	abs, err := pathx.Abs(dir)
	if err != nil {
		return err
	}
	if d.Format == "" {
		d.Format = Format
	}
	d.UpdatedAt = time.Now().UTC()
	d.CreatedAt = d.CreatedAt.UTC()
	if d.Items == nil {
		d.Items = []Item{}
	}
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(abs, FileName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (d *Draft) nextID() string {
	used := map[string]bool{}
	for _, item := range d.Items {
		used[item.ID] = true
	}
	for n := 1; ; n++ {
		id := fmt.Sprintf("d%d", n)
		if !used[id] {
			return id
		}
	}
}

// AddItem appends an item (assigning its id, role default "ref").
func (d *Draft) AddItem(item Item) Item {
	item.ID = d.nextID()
	if strings.TrimSpace(item.Role) == "" {
		item.Role = "ref"
	}
	item.AddedAt = time.Now().UTC()
	d.Items = append(d.Items, item)
	return item
}

// Find resolves a reference: a draft-local item id (d1), or the asset / job id
// / path an item points at.
func (d *Draft) Find(ref string) (int, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return -1, errors.New("an item id is required")
	}
	for i, item := range d.Items {
		if item.ID == ref {
			return i, nil
		}
	}
	for i, item := range d.Items {
		if item.Asset != "" && (item.Asset == ref || "asset:"+item.Asset == ref) {
			return i, nil
		}
		if item.Job != "" && item.Job == ref {
			return i, nil
		}
		if item.Path != "" && filepath.ToSlash(item.Path) == filepath.ToSlash(ref) {
			return i, nil
		}
	}
	return -1, fmt.Errorf("no item %q in this draft", ref)
}

// Remove deletes one item by index and clears Selected when it pointed there.
func (d *Draft) Remove(index int) Item {
	item := d.Items[index]
	d.Items = append(d.Items[:index], d.Items[index+1:]...)
	if d.Selected == item.ID {
		d.Selected = ""
	}
	return item
}
