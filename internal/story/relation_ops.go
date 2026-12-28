package story

import (
	"errors"
	"fmt"
	"strings"
)

func opAddRelation(doc *Document, op Op, notes *[]string) error {
	from, ok := opString(op, "from")
	if !ok {
		return errors.New("from is required")
	}
	to, ok := opString(op, "to")
	if !ok {
		return errors.New("to is required")
	}
	if from == to {
		return errors.New("a character cannot have a relation to themselves")
	}
	at, _, err := opStrVal(op, "at")
	if err != nil {
		return err
	}
	if _, _, err := findRelation(doc, from, to, at); err == nil {
		return fmt.Errorf("relation %s → %s at %q already exists (use update_relation)", from, to, at)
	}
	r := Relation{From: from, To: to, At: at}
	for key, dest := range map[string]*string{"kind": &r.Kind, "stance": &r.Stance} {
		v, _, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		*dest = v
	}
	if r.Kind == "" && r.Stance == "" {
		return errors.New("relation needs kind or stance")
	}
	doc.Relations = append(doc.Relations, r)
	where := r.At
	if where == "" {
		where = "start"
	}
	*notes = append(*notes, fmt.Sprintf("added relation %s → %s at %s", from, to, where))
	return nil
}

func opUpdateRelation(doc *Document, op Op, notes *[]string) error {
	from, ok := opString(op, "from")
	if !ok {
		return errors.New("from is required")
	}
	to, ok := opString(op, "to")
	if !ok {
		return errors.New("to is required")
	}
	at, _, err := opStrVal(op, "at")
	if err != nil {
		return err
	}
	r, _, err := findRelation(doc, from, to, at)
	if err != nil {
		return err
	}
	for key, dest := range map[string]*string{"kind": &r.Kind, "stance": &r.Stance} {
		v, present, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		if present {
			*dest = v
		}
	}
	*notes = append(*notes, fmt.Sprintf("updated relation %s → %s", from, to))
	return nil
}

func opRemoveRelation(doc *Document, op Op, notes *[]string) error {
	from, ok := opString(op, "from")
	if !ok {
		return errors.New("from is required")
	}
	to, ok := opString(op, "to")
	if !ok {
		return errors.New("to is required")
	}
	at, _, err := opStrVal(op, "at")
	if err != nil {
		return err
	}
	_, idx, err := findRelation(doc, from, to, at)
	if err != nil {
		return err
	}
	doc.Relations = append(doc.Relations[:idx], doc.Relations[idx+1:]...)
	*notes = append(*notes, fmt.Sprintf("removed relation %s → %s", from, to))
	return nil
}

// relationKeysEqual reports whether two relation anchors address the same entry.
func relationKeysEqual(a, b Relation) bool {
	return strings.TrimSpace(a.From) == strings.TrimSpace(b.From) &&
		strings.TrimSpace(a.To) == strings.TrimSpace(b.To) &&
		strings.TrimSpace(a.At) == strings.TrimSpace(b.At)
}
