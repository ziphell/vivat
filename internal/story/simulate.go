package story

import (
	"fmt"
	"sort"
	"strings"
)

// SimStep is one beat visited by the replay simulation.
type SimStep struct {
	Scene   string   `json:"scene"`
	Beat    string   `json:"beat"`
	When    []string `json:"when,omitempty"`
	Met     bool     `json:"met"`
	Unmet   []string `json:"unmet,omitempty"`
	Applied []string `json:"applied,omitempty"` // "+flag" set, "-flag" cleared
}

// SimArcTurn is one turning beat of an arc in the replay: whether it changed
// anything for the character (and what).
type SimArcTurn struct {
	Beat    string   `json:"beat"`
	Changed bool     `json:"changed"`
	Reasons []string `json:"reasons,omitempty"`
}

// SimArc is the replay progress of one arc.
type SimArc struct {
	ID        string       `json:"id"`
	Character string       `json:"character"`
	Changed   int          `json:"changed"`
	Total     int          `json:"total"`
	Turns     []SimArcTurn `json:"turns"`
}

// SimulationReport is the answer of `vivat story simulate`: the world-state
// replay over the document's beats in discourse order.
type SimulationReport struct {
	OK          bool         `json:"ok"`
	Name        string       `json:"name,omitempty"`
	Revision    int          `json:"revision"`
	Flags       int          `json:"flags"`
	Beats       int          `json:"beats"`
	Reachable   int          `json:"reachable"`
	Unreachable int          `json:"unreachable"`
	Initial     []string     `json:"initial"`
	Final       []string     `json:"final"`
	Issues      []CheckIssue `json:"issues"`
	Steps       []SimStep    `json:"steps"`
	Arcs        []SimArc     `json:"arcs,omitempty"`
}

// Simulate replays the document's beats in order over a boolean world state:
//
//   - initial state = flags with Initial=true;
//   - a beat fires when all of its When flags are currently set; its Clears are
//     applied first, then its Sets;
//   - a beat whose precondition is unmet does not fire (its effects are not
//     applied) and reports precondition_unmet (or quest_chain_deadlock when it
//     is a quest-chain settlement beat);
//   - a declared flag that is neither initial nor set by any beat reports
//     flag_never_set.
func Simulate(doc *Document) *SimulationReport {
	report := &SimulationReport{
		Name:     doc.Name,
		Revision: doc.Revision,
		Flags:    len(doc.Flags),
		Initial:  []string{},
		Final:    []string{},
		Issues:   []CheckIssue{},
		Steps:    []SimStep{},
		OK:       true,
	}
	if err := doc.Validate(); err != nil {
		report.Issues = append(report.Issues, CheckIssue{Severity: "error", Code: "invalid", Message: err.Error()})
		report.OK = false
	}
	addIssue := func(severity, code, message, scene, beat string) {
		report.Issues = append(report.Issues, CheckIssue{Severity: severity, Code: code, Message: message, Scene: scene, Beat: beat})
		if severity == "error" {
			report.OK = false
		}
	}

	state := map[string]bool{}
	for i := range doc.Flags {
		if doc.Flags[i].Initial {
			state[doc.Flags[i].ID] = true
		}
	}
	setByAnyBeat := map[string]bool{}
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			for _, f := range doc.Scenes[si].Beats[bi].Sets {
				setByAnyBeat[f] = true
			}
		}
	}
	report.Initial = sortedKeys(state)
	metMap := map[string]bool{}

	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			report.Beats++
			step := SimStep{Scene: sc.ID, Beat: beat.ID, When: append([]string(nil), beat.When...)}
			var unmet []string
			for _, f := range beat.When {
				if !state[f] {
					unmet = append(unmet, f)
				}
			}
			if len(unmet) == 0 {
				step.Met = true
				metMap[beat.ID] = true
				report.Reachable++
				for _, f := range beat.Clears {
					if state[f] {
						delete(state, f)
						step.Applied = append(step.Applied, "-"+f)
					}
				}
				for _, f := range beat.Sets {
					if !state[f] {
						state[f] = true
						step.Applied = append(step.Applied, "+"+f)
					}
				}
			} else {
				step.Unmet = unmet
				report.Unreachable++
				role := strings.TrimSpace(beat.Role)
				if deviceIs(beat.Device, "quest-chain") && (role == RolePayoff || role == RoleTurn || role == RoleResolve) {
					addIssue("error", "quest_chain_deadlock",
						fmt.Sprintf("beat %s: quest-chain settlement requires flag(s) %s not set here (the chain deadlocks)", beat.ID, strings.Join(unmet, ", ")),
						sc.ID, beat.ID)
				} else {
					addIssue("error", "precondition_unmet",
						fmt.Sprintf("beat %s requires flag(s) %s not set here", beat.ID, strings.Join(unmet, ", ")),
						sc.ID, beat.ID)
				}
			}
			report.Steps = append(report.Steps, step)
		}
	}
	report.Final = sortedKeys(state)

	order := discourseOrder(doc)
	for i := range doc.Arcs {
		a := &doc.Arcs[i]
		sa := SimArc{ID: a.ID, Character: a.Character, Turns: []SimArcTurn{}}
		for _, tb := range a.Turns {
			pos, ok := order[tb]
			if !ok {
				continue
			}
			reasons := arcTurnReasons(doc, a.Character, pos[0], pos[1], metMap[tb])
			turn := SimArcTurn{Beat: tb, Changed: len(reasons) > 0, Reasons: reasons}
			if turn.Changed {
				sa.Changed++
			} else {
				addIssue("warning", "arc_turn_idle",
					fmt.Sprintf("arc %s (%s): turn beat %s changes nothing for the character (no flag change or reveal they are present for, and no state, relation, knowledge or memory of theirs at that beat or its scene)", a.ID, a.Character, tb),
					doc.Scenes[pos[0]].ID, tb)
			}
			sa.Turns = append(sa.Turns, turn)
		}
		sa.Total = len(a.Turns)
		report.Arcs = append(report.Arcs, sa)
	}

	for i := range doc.Flags {
		f := &doc.Flags[i]
		if !f.Initial && !setByAnyBeat[f.ID] {
			addIssue("warning", "flag_never_set",
				fmt.Sprintf("flag %q is never set (neither initial nor set by any beat)", f.ID), "", "")
		}
	}
	return report
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// IssueCounts returns (errors, warnings).
func (r *SimulationReport) IssueCounts() (errs, warns int) {
	for _, issue := range r.Issues {
		if issue.Severity == "error" {
			errs++
		} else {
			warns++
		}
	}
	return errs, warns
}

// arcTurnReasons lists what changes for the character at a turn beat: a flag
// change or a block reveal on the beat when they are present in it (beat-level
// presence — a reveal in a beat they are not in does not change them), or a
// state / relation / knowledge / memory of theirs anchored at that beat or
// its scene.
func arcTurnReasons(doc *Document, character string, si, bi int, met bool) []string {
	sc := &doc.Scenes[si]
	beat := &sc.Beats[bi]
	present := beatHasCharacter(sc, beat, character)
	reasons := []string{}
	if met && present && (len(beat.Sets) > 0 || len(beat.Clears) > 0) {
		reasons = append(reasons, "flag")
	}
	if present && beatReveals(beat) {
		reasons = append(reasons, "reveal")
	}
	matchAt := func(at string) bool {
		at = strings.TrimSpace(at)
		return at == beat.ID || at == sc.ID
	}
	for i := range doc.States {
		if doc.States[i].Character == character && matchAt(doc.States[i].At) {
			reasons = append(reasons, "state")
			break
		}
	}
	for i := range doc.Relations {
		if (doc.Relations[i].From == character || doc.Relations[i].To == character) && matchAt(doc.Relations[i].At) {
			reasons = append(reasons, "relation")
			break
		}
	}
	for i := range doc.Knowledge {
		if doc.Knowledge[i].Character == character && matchAt(doc.Knowledge[i].At) {
			reasons = append(reasons, "knowledge")
			break
		}
	}
	for i := range doc.Memory {
		if doc.Memory[i].Character == character && matchAt(doc.Memory[i].At) {
			reasons = append(reasons, "memory")
			break
		}
	}
	return reasons
}
