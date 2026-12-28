package story

import (
	"errors"
	"fmt"
	"strings"
)

func findMemory(doc *Document, character, at string) (*Memory, int, error) {
	for i := range doc.Memory {
		m := &doc.Memory[i]
		if strings.TrimSpace(m.Character) == character && strings.TrimSpace(m.At) == at {
			return m, i, nil
		}
	}
	return nil, -1, fmt.Errorf("memory for character %q at %q not found", character, at)
}

func opAddMemory(doc *Document, op Op, notes *[]string) error {
	character, ok := opString(op, "character")
	if !ok {
		return errors.New("character is required")
	}
	at, ok := opString(op, "at")
	if !ok {
		return errors.New("at (scene or beat id) is required")
	}
	text, ok := opString(op, "text")
	if !ok {
		return errors.New("text is required")
	}
	if _, _, err := findMemory(doc, character, at); err == nil {
		return fmt.Errorf("memory for character %q at %q already exists (use update_memory)", character, at)
	}
	m := Memory{Character: character, At: at, Text: text}
	for key, dest := range map[string]*string{
		"feeling": &m.Feeling, "distortion": &m.Distortion, "event": &m.Event, "via": &m.Via,
	} {
		v, _, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		*dest = v
	}
	if sal, present, err := opNumVal(op, "salience"); err != nil {
		return err
	} else if present {
		if sal < 0 || sal > 1 {
			return fmt.Errorf("salience must be between 0 and 1 (got %g)", sal)
		}
		m.Salience = sal
	}
	doc.Memory = append(doc.Memory, m)
	*notes = append(*notes, fmt.Sprintf("added memory %s at %s", character, at))
	return nil
}

func opUpdateMemory(doc *Document, op Op, notes *[]string) error {
	character, ok := opString(op, "character")
	if !ok {
		return errors.New("character is required")
	}
	at, ok := opString(op, "at")
	if !ok {
		return errors.New("at is required")
	}
	m, _, err := findMemory(doc, character, at)
	if err != nil {
		return err
	}
	if text, present, err := opStrVal(op, "text"); err != nil {
		return err
	} else if present {
		if text == "" {
			return errors.New("text must not be empty")
		}
		m.Text = text
	}
	for key, dest := range map[string]*string{
		"feeling": &m.Feeling, "distortion": &m.Distortion, "event": &m.Event, "via": &m.Via,
	} {
		v, present, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		if present {
			*dest = v
		}
	}
	if sal, present, err := opNumVal(op, "salience"); err != nil {
		return err
	} else if present {
		if sal < 0 || sal > 1 {
			return fmt.Errorf("salience must be between 0 and 1 (got %g)", sal)
		}
		m.Salience = sal
	}
	*notes = append(*notes, fmt.Sprintf("updated memory %s at %s", character, at))
	return nil
}

func opRemoveMemory(doc *Document, op Op, notes *[]string) error {
	character, ok := opString(op, "character")
	if !ok {
		return errors.New("character is required")
	}
	at, ok := opString(op, "at")
	if !ok {
		return errors.New("at is required")
	}
	_, idx, err := findMemory(doc, character, at)
	if err != nil {
		return err
	}
	doc.Memory = append(doc.Memory[:idx], doc.Memory[idx+1:]...)
	*notes = append(*notes, fmt.Sprintf("removed memory %s at %s", character, at))
	return nil
}
