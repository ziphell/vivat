package story

import (
	"errors"
	"fmt"
	"strings"
)

func findFlag(doc *Document, id string) (*Flag, int, error) {
	for i := range doc.Flags {
		if strings.TrimSpace(doc.Flags[i].ID) == id {
			return &doc.Flags[i], i, nil
		}
	}
	return nil, -1, fmt.Errorf("flag %q not found", id)
}

func opAddFlag(doc *Document, op Op, notes *[]string) error {
	used := map[string]bool{}
	for i := range doc.Flags {
		used[doc.Flags[i].ID] = true
	}
	f := Flag{}
	if id, ok := opString(op, "id"); ok {
		if used[id] {
			return fmt.Errorf("flag id %q is already in use", id)
		}
		f.ID = id
	} else {
		f.ID = pickID("fl", used)
	}
	if desc, _, err := opStrVal(op, "desc"); err != nil {
		return err
	} else {
		f.Desc = desc
	}
	if init, present, err := opBoolVal(op, "initial"); err != nil {
		return err
	} else if present {
		f.Initial = init
	}
	doc.Flags = append(doc.Flags, f)
	*notes = append(*notes, fmt.Sprintf("added flag %s", f.ID))
	return nil
}

func opUpdateFlag(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "flag")
	if !ok {
		return errors.New("flag is required")
	}
	f, _, err := findFlag(doc, id)
	if err != nil {
		return err
	}
	if desc, present, err := opStrVal(op, "desc"); err != nil {
		return err
	} else if present {
		f.Desc = desc
	}
	if init, present, err := opBoolVal(op, "initial"); err != nil {
		return err
	} else if present {
		f.Initial = init
	}
	*notes = append(*notes, fmt.Sprintf("updated flag %s", f.ID))
	return nil
}

func opRemoveFlag(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "flag")
	if !ok {
		return errors.New("flag is required")
	}
	_, idx, err := findFlag(doc, id)
	if err != nil {
		return err
	}
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			beat := &doc.Scenes[si].Beats[bi]
			for _, list := range [][]string{beat.When, beat.Sets, beat.Clears} {
				for _, ref := range list {
					if ref == id {
						return fmt.Errorf("flag %q is referenced by beat %q; clear it first", id, beat.ID)
					}
				}
			}
		}
	}
	doc.Flags = append(doc.Flags[:idx], doc.Flags[idx+1:]...)
	*notes = append(*notes, fmt.Sprintf("removed flag %s", id))
	return nil
}
