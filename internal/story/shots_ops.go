package story

import (
	"errors"
	"fmt"
	"strings"
)

// ApplyShots applies one atomic ops batch to a copy of the ledger, validates
// the result and returns it with Revision incremented. The input is untouched.
// script may be nil (block-kind validation is skipped then); when given, a new
// or updated entry must target a shot block of that script — entries whose
// block disappeared after a script edit stay valid and are reported by the
// checker instead.
func ApplyShots(s *Shots, script *Document, ops []Op) (*Shots, []string, error) {
	if s == nil {
		return nil, nil, errors.New("no shots ledger given")
	}
	if len(ops) == 0 {
		return nil, nil, errors.New("no operations given")
	}
	if len(ops) > MaxOpsPerApply {
		return nil, nil, fmt.Errorf("too many operations in one batch (%d > %d)", len(ops), MaxOpsPerApply)
	}
	next := s.clone()
	notes := make([]string, 0, len(ops))
	for i, op := range ops {
		name := opName(op)
		if name == "" {
			return nil, nil, fmt.Errorf("operation %d: missing op name", i+1)
		}
		if err := applyShotsOp(next, script, name, op, &notes); err != nil {
			return nil, nil, fmt.Errorf("operation %d (%s): %w", i+1, name, err)
		}
	}
	if err := next.Validate(); err != nil {
		return nil, nil, fmt.Errorf("result is invalid: %w", err)
	}
	next.Revision++
	return next, notes, nil
}

// shotBlockKind finds a block by id in the script and returns its kind.
func shotBlockKind(doc *Document, id string) (kind string, exists bool) {
	if doc == nil {
		return "", false
	}
	id = strings.TrimSpace(id)
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			for ki := range doc.Scenes[si].Beats[bi].Blocks {
				if doc.Scenes[si].Beats[bi].Blocks[ki].ID == id {
					return doc.Scenes[si].Beats[bi].Blocks[ki].Kind, true
				}
			}
		}
	}
	return "", false
}

// requireShotBlockForWrite checks that block is a shot block of script when a
// script is available. Dangling entries (block missing from the script) are
// allowed for updates, not for new entries.
func requireShotBlockForWrite(script *Document, block string, allowDangling bool) error {
	if script == nil {
		return nil
	}
	kind, exists := shotBlockKind(script, block)
	if !exists {
		if allowDangling {
			return nil
		}
		return fmt.Errorf("block %q not found in the script", block)
	}
	if kind != KindShot {
		return fmt.Errorf("block %q is a %s block, not a shot block", block, kind)
	}
	return nil
}

func findShotEntry(s *Shots, block string) (int, error) {
	block = strings.TrimSpace(block)
	for i := range s.Entries {
		if strings.TrimSpace(s.Entries[i].Block) == block {
			return i, nil
		}
	}
	return -1, fmt.Errorf("shot entry %q not found", block)
}

func applyShotsOp(s *Shots, script *Document, name string, op Op, notes *[]string) error {
	switch name {
	case "set_meta":
		if v, present, err := opStrVal(op, "name"); err != nil {
			return err
		} else if present {
			s.Name = v
		}
		if v, present, err := opStrVal(op, "stylePrompt"); err != nil {
			return err
		} else if present {
			s.StylePrompt = v
		}
		if v, present, err := opStrList(op, "styleRefs"); err != nil {
			return err
		} else if present {
			s.StyleRefs = v
		}
		if v, present, err := opStrVal(op, "provider"); err != nil {
			return err
		} else if present {
			s.Provider = v
		}
		if v, present, err := opStrVal(op, "model"); err != nil {
			return err
		} else if present {
			s.Model = v
		}
		*notes = append(*notes, "meta updated")
		return nil

	case "add_shot":
		block, ok := opString(op, "block")
		if !ok {
			return errors.New("block is required")
		}
		if _, err := findShotEntry(s, block); err == nil {
			return fmt.Errorf("shot entry for block %q already exists", block)
		}
		if err := requireShotBlockForWrite(script, block, false); err != nil {
			return err
		}
		e := ShotEntry{Block: block}
		if err := applyShotEntryFields(&e, op, false); err != nil {
			return err
		}
		s.Entries = append(s.Entries, e)
		*notes = append(*notes, fmt.Sprintf("added shot entry %s", block))
		return nil

	case "update_shot":
		block, ok := opString(op, "block")
		if !ok {
			return errors.New("block is required")
		}
		idx, err := findShotEntry(s, block)
		if err != nil {
			return err
		}
		if err := requireShotBlockForWrite(script, block, true); err != nil {
			return err
		}
		e := &s.Entries[idx]
		selBefore := e.Selected
		if err := applyShotEntryFields(e, op, true); err != nil {
			return err
		}
		// Clearing the selection clears approval unless the op set it explicitly.
		if e.Selected == "" && selBefore != "" {
			if _, present := op["approved"]; !present {
				e.Approved = false
			}
		}
		*notes = append(*notes, fmt.Sprintf("updated shot entry %s", block))
		return nil

	case "remove_shot":
		block, ok := opString(op, "block")
		if !ok {
			return errors.New("block is required")
		}
		idx, err := findShotEntry(s, block)
		if err != nil {
			return err
		}
		s.Entries = append(s.Entries[:idx], s.Entries[idx+1:]...)
		*notes = append(*notes, fmt.Sprintf("removed shot entry %s", block))
		return nil

	case "add_take":
		// Attach media to a shot directly: an asset (upload / stock / manual
		// pick) or an existing job (an ordinary generation linked after the
		// fact). A job take records the requirement fingerprint the link is
		// made against (default: the block's current requirement) so a later
		// script edit still marks the take stale.
		block, ok := opString(op, "block")
		if !ok {
			return errors.New("block is required")
		}
		asset, hasAsset := opString(op, "asset")
		jobID, hasJob := opString(op, "job")
		if !hasAsset && !hasJob {
			return errors.New("asset or job is required")
		}
		if hasAsset && hasJob {
			return errors.New("pass either asset or job, not both")
		}
		// Attaching to a block without an entry creates the entry (it is the
		// ledger record of the link); a new entry must target a shot block.
		idx, ferr := findShotEntry(s, block)
		if ferr != nil {
			if err := requireShotBlockForWrite(script, block, false); err != nil {
				return ferr
			}
			s.Entries = append(s.Entries, ShotEntry{Block: block})
			idx = len(s.Entries) - 1
		}
		e := &s.Entries[idx]
		take := ExplicitTake{Asset: asset, Job: jobID}
		if v, present, verr := opStrVal(op, "note"); verr != nil {
			return verr
		} else if present {
			take.Note = v
		}
		if hasJob {
			if v, present, verr := opStrVal(op, "requirement"); verr != nil {
				return verr
			} else if present && v != "" {
				take.Requirement = v
			} else if ref, ok := findShotBlock(script, block); ok && script != nil {
				take.Requirement = deriveShotRequirement(script, ref, s, e).Fingerprint()
			}
		}
		key := "asset:" + take.Asset
		if take.Job != "" {
			key = "job:" + take.Job
		}
		for _, t := range e.Takes {
			k := "asset:" + t.Asset
			if t.Job != "" {
				k = "job:" + t.Job
			}
			if k == key {
				return fmt.Errorf("shot %s already has take %s", block, key)
			}
		}
		e.Takes = append(e.Takes, take)
		what := take.Asset
		if take.Job != "" {
			what = take.Job
		}
		*notes = append(*notes, fmt.Sprintf("added take %s to shot %s", what, block))
		return nil

	case "remove_take":
		block, ok := opString(op, "block")
		if !ok {
			return errors.New("block is required")
		}
		asset, hasAsset := opString(op, "asset")
		jobID, hasJob := opString(op, "job")
		if !hasAsset && !hasJob {
			return errors.New("asset or job is required")
		}
		idx, err := findShotEntry(s, block)
		if err != nil {
			return err
		}
		e := &s.Entries[idx]
		out := e.Takes[:0]
		found := false
		what := asset
		if hasJob {
			what = jobID
		}
		for _, t := range e.Takes {
			match := (hasAsset && t.Asset == asset) || (hasJob && t.Job == jobID)
			if match {
				found = true
				continue
			}
			out = append(out, t)
		}
		if !found {
			return fmt.Errorf("shot %s has no take %q", block, what)
		}
		if len(out) == 0 {
			out = nil
		}
		e.Takes = out
		*notes = append(*notes, fmt.Sprintf("removed take %s from shot %s", what, block))
		return nil
	}
	return fmt.Errorf("unknown op %q", name)
}

// applyShotEntryFields applies the entry fields present in op (add: absent
// fields keep zero values; update: an explicit "" / 0 / false clears).
func applyShotEntryFields(e *ShotEntry, op Op, _ bool) error {
	if v, present, err := opStrVal(op, "selected"); err != nil {
		return err
	} else if present {
		e.Selected = v
	}
	if v, present, err := opBoolVal(op, "approved"); err != nil {
		return err
	} else if present {
		e.Approved = v
	}
	if v, present, err := opStrVal(op, "prompt"); err != nil {
		return err
	} else if present {
		e.Prompt = v
	}
	if v, present, err := opStrList(op, "refs"); err != nil {
		return err
	} else if present {
		e.Refs = v
	}
	if v, present, err := opStrVal(op, "provider"); err != nil {
		return err
	} else if present {
		e.Provider = v
	}
	if v, present, err := opStrVal(op, "model"); err != nil {
		return err
	} else if present {
		e.Model = v
	}
	if v, present, err := opNumVal(op, "durationSec"); err != nil {
		return err
	} else if present {
		if v < 0 {
			return errors.New("durationSec must be >= 0")
		}
		e.DurationSec = v
	}
	if v, present, err := opStrVal(op, "note"); err != nil {
		return err
	} else if present {
		e.Note = v
	}
	return nil
}
