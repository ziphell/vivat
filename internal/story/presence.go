package story

import "strings"

// beatHasCharacter reports whether a character is present in one beat.
//
// When the beat carries an explicit Characters list, that list decides
// presence. Otherwise presence is derived from the beat's own content: the
// character is the scene POV, speaks in one of the beat's dialogue blocks, or
// — as a member of the scene cast — is present for a block of the beat that
// reveals a fact.
func beatHasCharacter(sc *Scene, beat *Beat, character string) bool {
	character = strings.TrimSpace(character)
	if character == "" {
		return false
	}
	if len(beat.Characters) > 0 {
		for _, c := range beat.Characters {
			if strings.TrimSpace(c) == character {
				return true
			}
		}
		return false
	}
	if strings.TrimSpace(sc.POV) == character {
		return true
	}
	inCast := false
	for _, c := range sc.Characters {
		if strings.TrimSpace(c) == character {
			inCast = true
			break
		}
	}
	for ki := range beat.Blocks {
		blk := &beat.Blocks[ki]
		if blk.Kind == KindDialogue && strings.TrimSpace(blk.Character) == character {
			return true
		}
		if inCast && len(blk.Reveals) > 0 {
			return true
		}
	}
	return false
}

// beatReveals reports whether any block of the beat reveals a fact.
func beatReveals(beat *Beat) bool {
	for ki := range beat.Blocks {
		if len(beat.Blocks[ki].Reveals) > 0 {
			return true
		}
	}
	return false
}
