package pricing

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Dir returns the directory holding installed price packs ($VIVAT_HOME/prices).
func Dir(home string) string {
	return filepath.Join(home, "prices")
}

// PackFile is one file found in the price directory. Broken files carry Error
// instead of Pack and do not hide the valid packs.
type PackFile struct {
	File    string `json:"file"`
	Path    string `json:"path"`
	Pack    *Pack  `json:"pack,omitempty"`
	Error   string `json:"error,omitempty"`
	Entries int    `json:"entries,omitempty"`
	Tiers   int    `json:"tiers,omitempty"`
}

// List reads every *.json file under Dir(home) in file-name order.
func List(home string) []PackFile {
	entries, err := os.ReadDir(Dir(home))
	if err != nil {
		return nil
	}
	out := make([]PackFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		path := filepath.Join(Dir(home), entry.Name())
		pf := PackFile{File: entry.Name(), Path: path}
		data, err := os.ReadFile(path)
		if err != nil {
			pf.Error = err.Error()
			out = append(out, pf)
			continue
		}
		pack, perr := ParseAndValidate(data)
		if perr != nil {
			pf.Error = perr.Error()
			out = append(out, pf)
			continue
		}
		pf.Pack = pack
		pf.Entries = len(pack.Entries)
		for _, e := range pack.Entries {
			pf.Tiers += len(e.Tiers)
		}
		out = append(out, pf)
	}
	return out
}

// Index is the in-memory lookup over the installed price packs.
type Index struct {
	packs []*Pack
	errs  []string
}

// Load builds the lookup index from Dir(home). Price packs are installed by
// `vivat connect` / `vivat price refresh` or supplied by the user.
func Load(home string) *Index {
	ix := &Index{}
	for _, pf := range List(home) {
		if pf.Pack != nil {
			ix.packs = append(ix.packs, pf.Pack)
		} else if pf.Error != "" {
			ix.errs = append(ix.errs, pf.File+": "+pf.Error)
		}
	}
	return ix
}

// SnapshotFor returns a minimal Pack containing only the matched entry for
// keys, preserving pack metadata. Jobs store it at submission so pre-run quote
// and post-run local billing use the same locked price configuration even if
// packs are refreshed/updated while the job is in flight.
func (ix *Index) SnapshotFor(keys []string) *Pack {
	pack, entry, key := ix.findEntry(keys)
	if pack == nil || entry == nil {
		return nil
	}
	cp := *pack
	cp.Entries = map[string]Entry{key: *entry}
	return &cp
}

// IndexFromPacks builds an in-memory index from explicit packs (used to
// evaluate billing against a job's locked price snapshot).
func IndexFromPacks(packs ...*Pack) *Index {
	ix := &Index{}
	for _, p := range packs {
		if p != nil {
			ix.packs = append(ix.packs, p)
		}
	}
	return ix
}

// Empty reports whether there is no installed pricing at all.
func (ix *Index) Empty() bool {
	return ix == nil || len(ix.packs) == 0
}

// Packs returns the loaded packs in file-name order.
func (ix *Index) Packs() []*Pack {
	if ix == nil {
		return nil
	}
	return ix.packs
}

// Errors returns load errors for broken pack files.
func (ix *Index) Errors() []string {
	if ix == nil {
		return nil
	}
	return ix.errs
}

// EntryView is one "<provider>/<model>" entry from an installed pack.
type EntryView struct {
	Pack  string `json:"pack"`
	Key   string `json:"key"`
	Entry Entry  `json:"entry"`
}

// FindEntries returns installed entries whose key equals query, or (when no
// exact match exists) contains it. Empty query returns every entry.
func (ix *Index) FindEntries(query string) []EntryView {
	if ix == nil {
		return nil
	}
	query = strings.TrimSpace(query)
	var exact, partial []EntryView
	for _, pack := range ix.packs {
		keys := make([]string, 0, len(pack.Entries))
		for key := range pack.Entries {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			ev := EntryView{Pack: pack.Name, Key: key, Entry: pack.Entries[key]}
			if query == "" || strings.EqualFold(key, query) {
				exact = append(exact, ev)
			} else if strings.Contains(strings.ToLower(key), strings.ToLower(query)) {
				partial = append(partial, ev)
			}
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return partial
}

// Slug turns a pack name into a safe file stem.
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case r == ' ' || r == '-' || r == '_' || r == '.':
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// Install validates a price pack and writes it to Dir(home)/<slug>.json,
// replacing an existing pack with the same name. It returns the parsed pack
// and the installed path.
func Install(home string, data []byte) (*Pack, string, error) {
	pack, err := ParseAndValidate(data)
	if err != nil {
		return nil, "", err
	}
	slug := Slug(pack.Name)
	if slug == "" {
		return nil, "", fmt.Errorf("pack name %q needs ASCII letters or digits for its file name", pack.Name)
	}
	dir := Dir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "", err
	}
	path := filepath.Join(dir, slug+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return nil, "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return nil, "", err
	}
	return pack, path, nil
}

// Remove deletes an installed pack by file name (with or without .json).
func Remove(home, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return "", fmt.Errorf("invalid price pack name %q", name)
	}
	if !strings.HasSuffix(strings.ToLower(name), ".json") {
		name += ".json"
	}
	path := filepath.Join(Dir(home), name)
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("price pack %q is not installed", strings.TrimSuffix(name, ".json"))
	}
	if err := os.Remove(path); err != nil {
		return "", err
	}
	return path, nil
}
