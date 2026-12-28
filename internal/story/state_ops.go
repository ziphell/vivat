package story

import (
	"errors"
	"fmt"
	"strings"
)

func findState(doc *Document, character, at string) (*State, int, error) {
	for i := range doc.States {
		st := &doc.States[i]
		if strings.TrimSpace(st.Character) == character && strings.TrimSpace(st.At) == at {
			return st, i, nil
		}
	}
	return nil, -1, fmt.Errorf("state for character %q at %q not found", character, at)
}

func findArc(doc *Document, id string) (*Arc, int, error) {
	for i := range doc.Arcs {
		if strings.TrimSpace(doc.Arcs[i].ID) == id {
			return &doc.Arcs[i], i, nil
		}
	}
	return nil, -1, fmt.Errorf("arc %q not found", id)
}

func opAddState(doc *Document, op Op, notes *[]string) error {
	character, ok := opString(op, "character")
	if !ok {
		return errors.New("character is required")
	}
	at, ok := opString(op, "at")
	if !ok {
		return errors.New("at (scene or beat id) is required")
	}
	if _, _, err := findState(doc, character, at); err == nil {
		return fmt.Errorf("state for character %q at %q already exists (use update_state)", character, at)
	}
	st := State{Character: character, At: at}
	for key, dest := range map[string]*string{"goal": &st.Goal, "mask": &st.Mask, "tension": &st.Tension} {
		v, _, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		*dest = v
	}
	if st.Goal == "" && st.Mask == "" && st.Tension == "" {
		return errors.New("state needs at least one of goal, mask, tension")
	}
	doc.States = append(doc.States, st)
	*notes = append(*notes, fmt.Sprintf("added state %s at %s", character, at))
	return nil
}

func opUpdateState(doc *Document, op Op, notes *[]string) error {
	character, ok := opString(op, "character")
	if !ok {
		return errors.New("character is required")
	}
	at, ok := opString(op, "at")
	if !ok {
		return errors.New("at is required")
	}
	st, _, err := findState(doc, character, at)
	if err != nil {
		return err
	}
	for key, dest := range map[string]*string{"goal": &st.Goal, "mask": &st.Mask, "tension": &st.Tension} {
		v, present, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		if present {
			*dest = v
		}
	}
	*notes = append(*notes, fmt.Sprintf("updated state %s at %s", character, at))
	return nil
}

func opRemoveState(doc *Document, op Op, notes *[]string) error {
	character, ok := opString(op, "character")
	if !ok {
		return errors.New("character is required")
	}
	at, ok := opString(op, "at")
	if !ok {
		return errors.New("at is required")
	}
	_, idx, err := findState(doc, character, at)
	if err != nil {
		return err
	}
	doc.States = append(doc.States[:idx], doc.States[idx+1:]...)
	*notes = append(*notes, fmt.Sprintf("removed state %s at %s", character, at))
	return nil
}

func opAddArc(doc *Document, op Op, notes *[]string) error {
	used := map[string]bool{}
	for i := range doc.Arcs {
		used[doc.Arcs[i].ID] = true
	}
	a := Arc{}
	if id, ok := opString(op, "id"); ok {
		if used[id] {
			return fmt.Errorf("arc id %q is already in use", id)
		}
		a.ID = id
	} else {
		a.ID = pickID("arc", used)
	}
	character, ok := opString(op, "character")
	if !ok {
		return errors.New("character is required")
	}
	from, ok := opString(op, "from")
	if !ok {
		return errors.New("from is required")
	}
	to, ok := opString(op, "to")
	if !ok {
		return errors.New("to is required")
	}
	a.Character, a.From, a.To = character, from, to
	for key, dest := range map[string]*string{"want": &a.Want, "need": &a.Need, "lie": &a.Lie, "truth": &a.Truth} {
		v, _, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		*dest = v
	}
	if turns, _, err := opStrList(op, "turns"); err != nil {
		return err
	} else {
		a.Turns = turns
	}
	doc.Arcs = append(doc.Arcs, a)
	*notes = append(*notes, fmt.Sprintf("added arc %s for %s", a.ID, a.Character))
	return nil
}

func opUpdateArc(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "arc")
	if !ok {
		return errors.New("arc is required")
	}
	a, _, err := findArc(doc, id)
	if err != nil {
		return err
	}
	for key, dest := range map[string]*string{
		"character": &a.Character, "from": &a.From, "to": &a.To,
		"want": &a.Want, "need": &a.Need, "lie": &a.Lie, "truth": &a.Truth,
	} {
		v, present, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		if present {
			*dest = v
		}
	}
	if turns, present, err := opStrList(op, "turns"); err != nil {
		return err
	} else if present {
		a.Turns = turns
	}
	*notes = append(*notes, fmt.Sprintf("updated arc %s", a.ID))
	return nil
}

func opRemoveArc(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "arc")
	if !ok {
		return errors.New("arc is required")
	}
	_, idx, err := findArc(doc, id)
	if err != nil {
		return err
	}
	doc.Arcs = append(doc.Arcs[:idx], doc.Arcs[idx+1:]...)
	*notes = append(*notes, fmt.Sprintf("removed arc %s", id))
	return nil
}
