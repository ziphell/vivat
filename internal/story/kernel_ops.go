package story

import (
	"errors"
	"fmt"
	"strings"
)

// CreatedKernelIDs lists the ids a kernel batch added, by entity kind.
type CreatedKernelIDs struct {
	Characters []string `json:"characters"`
	Facts      []string `json:"facts"`
	Events     []string `json:"events"`
}

func (ids CreatedKernelIDs) HasAny() bool {
	return len(ids.Characters)+len(ids.Facts)+len(ids.Events) > 0
}

// ApplyKernel applies one atomic ops batch to a copy of k, validates the
// result and returns it with Revision incremented. The input is untouched.
func ApplyKernel(k *Kernel, ops []Op) (*Kernel, []string, error) {
	if k == nil {
		return nil, nil, errors.New("no kernel given")
	}
	if len(ops) == 0 {
		return nil, nil, errors.New("no operations given")
	}
	if len(ops) > MaxOpsPerApply {
		return nil, nil, fmt.Errorf("too many operations in one batch (%d > %d)", len(ops), MaxOpsPerApply)
	}
	next := k.clone()
	next.normalize()
	notes := make([]string, 0, len(ops))
	for i, op := range ops {
		name := opName(op)
		if name == "" {
			return nil, nil, fmt.Errorf("operation %d: missing op name", i+1)
		}
		if err := applyKernelOne(next, name, op, &notes); err != nil {
			return nil, nil, fmt.Errorf("operation %d (%s): %w", i+1, name, err)
		}
	}
	if err := next.Validate(); err != nil {
		return nil, nil, fmt.Errorf("result is invalid: %w", err)
	}
	next.Revision++
	return next, notes, nil
}

// CreatedKernelIDsBetween diffs the ids present before and after one batch.
func CreatedKernelIDsBetween(before, after *Kernel) CreatedKernelIDs {
	out := CreatedKernelIDs{Characters: []string{}, Facts: []string{}, Events: []string{}}
	if after == nil {
		return out
	}
	chars, facts, events := map[string]bool{}, map[string]bool{}, map[string]bool{}
	if before != nil {
		for i := range before.Characters {
			chars[before.Characters[i].ID] = true
		}
		for i := range before.Facts {
			facts[before.Facts[i].ID] = true
		}
		for i := range before.Events {
			events[before.Events[i].ID] = true
		}
	}
	for i := range after.Characters {
		if !chars[after.Characters[i].ID] {
			out.Characters = append(out.Characters, after.Characters[i].ID)
		}
	}
	for i := range after.Facts {
		if !facts[after.Facts[i].ID] {
			out.Facts = append(out.Facts, after.Facts[i].ID)
		}
	}
	for i := range after.Events {
		if !events[after.Events[i].ID] {
			out.Events = append(out.Events, after.Events[i].ID)
		}
	}
	return out
}

func findKernelCharacter(k *Kernel, id string) (*Character, error) {
	for i := range k.Characters {
		if strings.TrimSpace(k.Characters[i].ID) == id {
			return &k.Characters[i], nil
		}
	}
	return nil, fmt.Errorf("character %q not found", id)
}

func findKernelEvent(k *Kernel, id string) (*Event, int, error) {
	for i := range k.Events {
		if strings.TrimSpace(k.Events[i].ID) == id {
			return &k.Events[i], i, nil
		}
	}
	return nil, -1, fmt.Errorf("event %q not found", id)
}

func eventIDs(k *Kernel) []string {
	ids := make([]string, len(k.Events))
	for i := range k.Events {
		ids[i] = k.Events[i].ID
	}
	return ids
}

func applyKernelOne(k *Kernel, name string, op Op, notes *[]string) error {
	switch name {
	case "set_meta":
		if v, present, err := opStrVal(op, "name"); err != nil {
			return err
		} else if present {
			k.Name = v
		}
		*notes = append(*notes, "meta updated")
		return nil
	case "add_character":
		return kernelAddCharacter(k, op, notes)
	case "update_character":
		return kernelUpdateCharacter(k, op, notes)
	case "remove_character":
		return kernelRemoveCharacter(k, op, notes)
	case "add_fact":
		return kernelAddFact(k, op, notes)
	case "update_fact":
		return kernelUpdateFact(k, op, notes)
	case "remove_fact":
		return kernelRemoveFact(k, op, notes)
	case "add_event":
		return kernelAddEvent(k, op, notes)
	case "update_event":
		return kernelUpdateEvent(k, op, notes)
	case "remove_event":
		return kernelRemoveEvent(k, op, notes)
	}
	return fmt.Errorf("unknown op %q", name)
}

func kernelAddCharacter(k *Kernel, op Op, notes *[]string) error {
	used := map[string]bool{}
	for i := range k.Characters {
		used[k.Characters[i].ID] = true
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
	} {
		v, _, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		*dest = v
	}
	k.Characters = append(k.Characters, ch)
	*notes = append(*notes, fmt.Sprintf("added character %s", ch.ID))
	return nil
}

func kernelUpdateCharacter(k *Kernel, op Op, notes *[]string) error {
	id, ok := opString(op, "character")
	if !ok {
		return errors.New("character is required")
	}
	ch, err := findKernelCharacter(k, id)
	if err != nil {
		return err
	}
	for key, dest := range map[string]*string{
		"name": &ch.Name, "goal": &ch.Goal, "voice": &ch.Voice, "notes": &ch.Notes,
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

func kernelRemoveCharacter(k *Kernel, op Op, notes *[]string) error {
	id, ok := opString(op, "character")
	if !ok {
		return errors.New("character is required")
	}
	if _, err := findKernelCharacter(k, id); err != nil {
		return err
	}
	for i := range k.Events {
		for _, cid := range k.Events[i].Characters {
			if cid == id {
				return fmt.Errorf("character %q participates in event %q; clear it first", id, k.Events[i].ID)
			}
		}
	}
	for i := range k.Characters {
		if k.Characters[i].ID == id {
			k.Characters = append(k.Characters[:i], k.Characters[i+1:]...)
			break
		}
	}
	*notes = append(*notes, fmt.Sprintf("removed character %s", id))
	return nil
}

func kernelAddFact(k *Kernel, op Op, notes *[]string) error {
	used := map[string]bool{}
	for i := range k.Facts {
		used[k.Facts[i].ID] = true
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
	k.Facts = append(k.Facts, f)
	*notes = append(*notes, fmt.Sprintf("added fact %s", f.ID))
	return nil
}

func kernelUpdateFact(k *Kernel, op Op, notes *[]string) error {
	id, ok := opString(op, "fact")
	if !ok {
		return errors.New("fact is required")
	}
	var f *Fact
	for i := range k.Facts {
		if strings.TrimSpace(k.Facts[i].ID) == id {
			f = &k.Facts[i]
			break
		}
	}
	if f == nil {
		return fmt.Errorf("fact %q not found", id)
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

func kernelRemoveFact(k *Kernel, op Op, notes *[]string) error {
	id, ok := opString(op, "fact")
	if !ok {
		return errors.New("fact is required")
	}
	for i := range k.Facts {
		if k.Facts[i].ID == id {
			k.Facts = append(k.Facts[:i], k.Facts[i+1:]...)
			*notes = append(*notes, fmt.Sprintf("removed fact %s", id))
			return nil
		}
	}
	return fmt.Errorf("fact %q not found", id)
}

func kernelAddEvent(k *Kernel, op Op, notes *[]string) error {
	used := map[string]bool{}
	for i := range k.Events {
		used[k.Events[i].ID] = true
	}
	ev := Event{}
	if id, ok := opString(op, "id"); ok {
		if used[id] {
			return fmt.Errorf("event id %q is already in use", id)
		}
		ev.ID = id
	} else {
		ev.ID = pickID("e", used)
	}
	for key, dest := range map[string]*string{
		"title": &ev.Title, "summary": &ev.Summary, "storyTime": &ev.StoryTime,
	} {
		v, _, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		*dest = v
	}
	if chars, _, err := opStrList(op, "characters"); err != nil {
		return err
	} else {
		ev.Characters = chars
	}
	if req, _, err := opStrList(op, "requires"); err != nil {
		return err
	} else {
		ev.Requires = req
	}
	if v, present, err := opBoolVal(op, "variant"); err != nil {
		return err
	} else if present {
		ev.Variant = v
	}
	idx, _, err := insertIndex(op, eventIDs(k), "event")
	if err != nil {
		return err
	}
	k.Events = insertAt(k.Events, idx, ev)
	*notes = append(*notes, fmt.Sprintf("added event %s", ev.ID))
	return nil
}

func kernelUpdateEvent(k *Kernel, op Op, notes *[]string) error {
	id, ok := opString(op, "event")
	if !ok {
		return errors.New("event is required")
	}
	ev, _, err := findKernelEvent(k, id)
	if err != nil {
		return err
	}
	for key, dest := range map[string]*string{
		"title": &ev.Title, "summary": &ev.Summary, "storyTime": &ev.StoryTime,
	} {
		v, present, err := opStrVal(op, key)
		if err != nil {
			return err
		}
		if present {
			*dest = v
		}
	}
	if chars, present, err := opStrList(op, "characters"); err != nil {
		return err
	} else if present {
		ev.Characters = chars
	}
	if req, present, err := opStrList(op, "requires"); err != nil {
		return err
	} else if present {
		ev.Requires = req
	}
	if v, present, err := opBoolVal(op, "variant"); err != nil {
		return err
	} else if present {
		ev.Variant = v
	}
	*notes = append(*notes, fmt.Sprintf("updated event %s", ev.ID))
	return nil
}

func kernelRemoveEvent(k *Kernel, op Op, notes *[]string) error {
	id, ok := opString(op, "event")
	if !ok {
		return errors.New("event is required")
	}
	_, idx, err := findKernelEvent(k, id)
	if err != nil {
		return err
	}
	for i := range k.Events {
		for _, req := range k.Events[i].Requires {
			if req == id && k.Events[i].ID != id {
				return fmt.Errorf("event %q is required by event %q; clear that requires first", id, k.Events[i].ID)
			}
		}
	}
	k.Events = append(k.Events[:idx], k.Events[idx+1:]...)
	*notes = append(*notes, fmt.Sprintf("removed event %s", id))
	return nil
}
