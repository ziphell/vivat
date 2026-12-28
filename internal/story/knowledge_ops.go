package story

import (
	"errors"
	"fmt"
	"strings"
)

// findCharacter looks up a cast member by id.
func findCharacter(doc *Document, id string) (*Character, error) {
	for i := range doc.Characters {
		if strings.TrimSpace(doc.Characters[i].ID) == id {
			return &doc.Characters[i], nil
		}
	}
	return nil, fmt.Errorf("character %q not found", id)
}

// findFact looks up a fact by id.
func findFact(doc *Document, id string) (*Fact, error) {
	for i := range doc.Facts {
		if strings.TrimSpace(doc.Facts[i].ID) == id {
			return &doc.Facts[i], nil
		}
	}
	return nil, fmt.Errorf("fact %q not found", id)
}

// findKnowledgeAt looks up the knowledge entry for (character, fact) anchored
// at at ("" = known from the start).
func findKnowledgeAt(doc *Document, character, fact, at string) (*Knowledge, int, error) {
	for i := range doc.Knowledge {
		k := &doc.Knowledge[i]
		if strings.TrimSpace(k.Character) == character && strings.TrimSpace(k.Fact) == fact && strings.TrimSpace(k.At) == at {
			return k, i, nil
		}
	}
	if at == "" {
		return nil, -1, fmt.Errorf("knowledge for character %q / fact %q (at start) not found", character, fact)
	}
	return nil, -1, fmt.Errorf("knowledge for character %q / fact %q at %q not found", character, fact, at)
}

// selectKnowledge resolves the knowledge entry an update/remove op names. An
// explicit at (present, possibly "") selects that anchor; without at the
// character/fact pair must have exactly one entry (the entry's at is its key,
// so re-anchoring is a remove + add).
func selectKnowledge(doc *Document, op Op) (*Knowledge, int, error) {
	character, ok := opString(op, "character")
	if !ok {
		return nil, -1, errors.New("character is required")
	}
	fact, ok := opString(op, "fact")
	if !ok {
		return nil, -1, errors.New("fact is required")
	}
	at, atGiven, err := opStrVal(op, "at")
	if err != nil {
		return nil, -1, err
	}
	if atGiven {
		return findKnowledgeAt(doc, character, fact, at)
	}
	matches := []int{}
	for i := range doc.Knowledge {
		k := &doc.Knowledge[i]
		if strings.TrimSpace(k.Character) == character && strings.TrimSpace(k.Fact) == fact {
			matches = append(matches, i)
		}
	}
	switch len(matches) {
	case 0:
		return nil, -1, fmt.Errorf("knowledge for character %q / fact %q not found", character, fact)
	case 1:
		return &doc.Knowledge[matches[0]], matches[0], nil
	default:
		return nil, -1, fmt.Errorf("character %q has %d knowledge entries for fact %q; give at to pick one", character, len(matches), fact)
	}
}

func opAddCharacter(doc *Document, op Op, notes *[]string) error {
	used := map[string]bool{}
	for i := range doc.Characters {
		used[doc.Characters[i].ID] = true
	}
	ch := Character{}
	if id, ok := opString(op, "id"); ok {
		if used[id] {
			return fmt.Errorf("character id %q is already in use", id)
		}
		ch.ID = id
	} else {
		ch.ID = pickID("c", used)
	}
	for key, dest := range map[string]*string{
		"name": &ch.Name, "goal": &ch.Goal, "voice": &ch.Voice, "notes": &ch.Notes,
		"want": &ch.Want, "need": &ch.Need, "lie": &ch.Lie, "truth": &ch.Truth, "wound": &ch.Wound,
	} {
		v, _, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		*dest = v
	}
	doc.Characters = append(doc.Characters, ch)
	*notes = append(*notes, fmt.Sprintf("added character %s", ch.ID))
	return nil
}

func opUpdateCharacter(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "character")
	if !ok {
		return errors.New("character is required")
	}
	ch, err := findCharacter(doc, id)
	if err != nil {
		return err
	}
	for key, dest := range map[string]*string{
		"name": &ch.Name, "goal": &ch.Goal, "voice": &ch.Voice, "notes": &ch.Notes,
		"want": &ch.Want, "need": &ch.Need, "lie": &ch.Lie, "truth": &ch.Truth, "wound": &ch.Wound,
	} {
		v, present, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		if present {
			*dest = v
		}
	}
	*notes = append(*notes, fmt.Sprintf("updated character %s", ch.ID))
	return nil
}

func opRemoveCharacter(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "character")
	if !ok {
		return errors.New("character is required")
	}
	if _, err := findCharacter(doc, id); err != nil {
		return err
	}
	for i := range doc.Knowledge {
		if strings.TrimSpace(doc.Knowledge[i].Character) == id {
			return fmt.Errorf("character %q is referenced by knowledge (%s); remove that knowledge first", id, doc.Knowledge[i].Fact)
		}
	}
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		if sc.POV == id {
			return fmt.Errorf("character %q is the POV of scene %q; clear it first", id, sc.ID)
		}
		for _, c := range sc.Characters {
			if c == id {
				return fmt.Errorf("character %q is in the cast of scene %q; clear it first", id, sc.ID)
			}
		}
		for bi := range sc.Beats {
			for ki := range sc.Beats[bi].Blocks {
				blk := &sc.Beats[bi].Blocks[ki]
				if blk.Kind == KindDialogue && blk.Character == id {
					return fmt.Errorf("character %q speaks dialogue block %s in scene %q; clear it first", id, blk.ID, sc.ID)
				}
			}
		}
	}
	for i := range doc.Characters {
		if doc.Characters[i].ID == id {
			doc.Characters = append(doc.Characters[:i], doc.Characters[i+1:]...)
			break
		}
	}
	*notes = append(*notes, fmt.Sprintf("removed character %s", id))
	return nil
}

func opAddFact(doc *Document, op Op, notes *[]string) error {
	used := map[string]bool{}
	for i := range doc.Facts {
		used[doc.Facts[i].ID] = true
	}
	f := Fact{}
	if id, ok := opString(op, "id"); ok {
		if used[id] {
			return fmt.Errorf("fact id %q is already in use", id)
		}
		f.ID = id
	} else {
		f.ID = pickID("f", used)
	}
	text, ok := opString(op, "text")
	if !ok {
		return errors.New("text is required")
	}
	f.Text = text
	if pub, present, err := opBoolVal(op, "public"); err != nil {
		return err
	} else if present {
		f.Public = pub
	}
	doc.Facts = append(doc.Facts, f)
	*notes = append(*notes, fmt.Sprintf("added fact %s", f.ID))
	return nil
}

func opUpdateFact(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "fact")
	if !ok {
		return errors.New("fact is required")
	}
	f, err := findFact(doc, id)
	if err != nil {
		return err
	}
	if text, present, err := opStrVal(op, "text"); err != nil {
		return err
	} else if present {
		if text == "" {
			return errors.New("text must not be empty")
		}
		f.Text = text
	}
	if pub, present, err := opBoolVal(op, "public"); err != nil {
		return err
	} else if present {
		f.Public = pub
	}
	*notes = append(*notes, fmt.Sprintf("updated fact %s", f.ID))
	return nil
}

func opRemoveFact(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "fact")
	if !ok {
		return errors.New("fact is required")
	}
	if _, err := findFact(doc, id); err != nil {
		return err
	}
	for i := range doc.Knowledge {
		if strings.TrimSpace(doc.Knowledge[i].Fact) == id {
			return fmt.Errorf("fact %q is referenced by knowledge (character %q); remove that knowledge first", id, doc.Knowledge[i].Character)
		}
	}
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			for ki := range doc.Scenes[si].Beats[bi].Blocks {
				blk := &doc.Scenes[si].Beats[bi].Blocks[ki]
				for _, fid := range blk.Mentions {
					if fid == id {
						return fmt.Errorf("fact %q is mentioned by block %s; clear its mentions first", id, blk.ID)
					}
				}
				for _, fid := range blk.Reveals {
					if fid == id {
						return fmt.Errorf("fact %q is revealed by block %s; clear its reveals first", id, blk.ID)
					}
				}
			}
		}
	}
	for i := range doc.Facts {
		if doc.Facts[i].ID == id {
			doc.Facts = append(doc.Facts[:i], doc.Facts[i+1:]...)
			break
		}
	}
	*notes = append(*notes, fmt.Sprintf("removed fact %s", id))
	return nil
}

func opAddKnowledge(doc *Document, op Op, notes *[]string) error {
	character, ok := opString(op, "character")
	if !ok {
		return errors.New("character is required")
	}
	fact, ok := opString(op, "fact")
	if !ok {
		return errors.New("fact is required")
	}
	at, _, err := opStrVal(op, "at")
	if err != nil {
		return err
	}
	if _, _, err := findKnowledgeAt(doc, character, fact, at); err == nil {
		if at == "" {
			return fmt.Errorf("knowledge for character %q / fact %q (at start) already exists (use update_knowledge)", character, fact)
		}
		return fmt.Errorf("knowledge for character %q / fact %q at %q already exists (use update_knowledge)", character, fact, at)
	}
	k := Knowledge{Character: character, Fact: fact, At: at}
	for key, dest := range map[string]*string{
		"via": &k.Via, "belief": &k.Belief,
	} {
		v, _, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		*dest = v
	}
	doc.Knowledge = append(doc.Knowledge, k)
	*notes = append(*notes, fmt.Sprintf("added knowledge %s knows %s", character, fact))
	return nil
}

// opUpdateKnowledge updates via/belief of the entry named by character + fact
// (+ at when the character has several entries for the fact). The anchor (at)
// is the entry's key: to move an entry, remove it and add it at the new anchor
// in the same batch.
func opUpdateKnowledge(doc *Document, op Op, notes *[]string) error {
	k, _, err := selectKnowledge(doc, op)
	if err != nil {
		return err
	}
	for key, dest := range map[string]*string{
		"via": &k.Via, "belief": &k.Belief,
	} {
		v, present, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		if present {
			*dest = v
		}
	}
	*notes = append(*notes, fmt.Sprintf("updated knowledge %s knows %s", k.Character, k.Fact))
	return nil
}

func opRemoveKnowledge(doc *Document, op Op, notes *[]string) error {
	k, idx, err := selectKnowledge(doc, op)
	if err != nil {
		return err
	}
	character, fact := k.Character, k.Fact
	doc.Knowledge = append(doc.Knowledge[:idx], doc.Knowledge[idx+1:]...)
	*notes = append(*notes, fmt.Sprintf("removed knowledge %s knows %s", character, fact))
	return nil
}
