package story

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/pathx"
)

// LoadKernelFor resolves and loads the IP kernel referenced by doc:
//   - doc.IP set → that path (relative to the document's directory);
//   - doc.IP empty → the sibling DefaultKernelFile (ip.xml) when it exists;
//   - otherwise nil, "", nil (no kernel: kernel checks are skipped).
//
// A referenced but missing/invalid kernel is returned as an error.
func LoadKernelFor(doc *Document, docPath string) (*Kernel, string, error) {
	if doc == nil {
		return nil, "", nil
	}
	dir := ""
	if strings.TrimSpace(docPath) != "" {
		if info, err := os.Stat(docPath); err == nil && !info.IsDir() {
			dir = filepath.Dir(docPath)
		}
	}
	if ip := strings.TrimSpace(doc.IP); ip != "" {
		p := pathx.Normalize(ip)
		if !filepath.IsAbs(p) && dir != "" {
			p = filepath.Join(dir, p)
		}
		k, err := LoadKernelFile(p)
		if err != nil {
			return nil, p, err
		}
		return k, p, nil
	}
	if dir == "" {
		return nil, "", nil
	}
	p := filepath.Join(dir, DefaultKernelFile)
	if _, err := os.Stat(p); err != nil {
		return nil, "", nil
	}
	k, err := LoadKernelFile(p)
	if err != nil {
		return nil, p, err
	}
	return k, p, nil
}

// checkKernelFor loads the document's kernel (if any) and applies the
// adaptation checks: event references, coverage/omissions, participants,
// undeclared cast, fact drift and the kernel anchor.
func checkKernelFor(report *CheckReport, doc *Document, docPath string) {
	k, kpath, kerr := LoadKernelFor(doc, docPath)
	if kerr != nil {
		code := "kernel_invalid"
		if errors.Is(kerr, os.ErrNotExist) || os.IsNotExist(kerr) {
			code = "kernel_missing"
		}
		report.addIssue("error", code, fmt.Sprintf("IP kernel %s: %v", kpath, kerr), "", "", "")
		return
	}
	if k == nil {
		return
	}
	report.Kernel = kpath
	if docPath != "" {
		if rel, err := filepath.Rel(filepath.Dir(docPath), kpath); err == nil && !strings.HasPrefix(rel, "..") {
			report.Kernel = rel
		}
	}

	events := map[string]*Event{}
	for i := range k.Events {
		events[k.Events[i].ID] = &k.Events[i]
	}
	kernelCast := map[string]bool{}
	for i := range k.Characters {
		kernelCast[strings.TrimSpace(k.Characters[i].ID)] = true
	}
	localCast := map[string]bool{}
	for i := range doc.Characters {
		localCast[strings.TrimSpace(doc.Characters[i].ID)] = true
	}

	covered := map[string]int{}
	anyAnchor := false
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		present := map[string]bool{}
		for _, c := range sc.Characters {
			present[c] = true
		}
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			for _, evID := range beat.Covers {
				anyAnchor = true
				ev, ok := events[evID]
				if !ok {
					report.addIssue("error", "kernel_unknown_event",
						fmt.Sprintf("beat %s covers unknown kernel event %q", beat.ID, evID), sc.ID, beat.ID, "")
					continue
				}
				covered[evID]++
				for _, cid := range ev.Characters {
					if len(sc.Characters) > 0 && !present[cid] {
						report.addIssue("warning", "kernel_participant_missing",
							fmt.Sprintf("beat %s covers kernel event %q, but participant %q is not in scene %s's cast", beat.ID, evID, cid, sc.ID),
							sc.ID, beat.ID, "")
					}
				}
			}
		}
	}
	omitted := map[string]bool{}
	for _, evID := range doc.Omits {
		anyAnchor = true
		if _, ok := events[evID]; !ok {
			report.addIssue("error", "kernel_unknown_event",
				fmt.Sprintf("omits unknown kernel event %q", evID), "", "", "")
			continue
		}
		omitted[evID] = true
	}
	scope := doc.SeriesScope
	for i := range k.Events {
		ev := &k.Events[i]
		if ev.Variant || covered[ev.ID] > 0 || omitted[ev.ID] {
			continue
		}
		if scope != nil {
			// Series-wide coverage: an event another episode adapts (or omits)
			// is not missing from this one.
			if len(scope.Covered[ev.ID]) > 0 || len(scope.Omitted[ev.ID]) > 0 {
				continue
			}
		}
		label := ev.ID
		if t := strings.TrimSpace(ev.Title); t != "" {
			label += " (" + t + ")"
		}
		report.addIssue("warning", "kernel_uncovered",
			fmt.Sprintf("kernel event %s is neither covered by a beat nor omitted", label), "", "", "")
	}

	// When the script declares no cast of its own, the kernel's cast is the
	// declared cast (the local cast_unknown check stays quiet without doc.Characters).
	if len(doc.Characters) == 0 && len(k.Characters) > 0 {
		for si := range doc.Scenes {
			sc := &doc.Scenes[si]
			seen := map[string]bool{}
			checkCast := func(id, where string) {
				id = strings.TrimSpace(id)
				if id == "" || kernelCast[id] || seen[id] {
					return
				}
				seen[id] = true
				report.addIssue("warning", "cast_unknown",
					fmt.Sprintf("scene %s: %s %q is not declared in the IP kernel", sc.ID, where, id), sc.ID, "", "")
			}
			checkCast(sc.POV, "POV")
			for _, c := range sc.Characters {
				checkCast(c, "character")
			}
			for bi := range sc.Beats {
				for ki := range sc.Beats[bi].Blocks {
					blk := &sc.Beats[bi].Blocks[ki]
					if blk.Kind == KindDialogue {
						checkCast(blk.Character, "speaker")
					}
				}
			}
		}
	}

	// Fact drift: local facts that the kernel does not define.
	if len(k.Facts) > 0 {
		kernelFacts := map[string]bool{}
		for i := range k.Facts {
			kernelFacts[strings.TrimSpace(k.Facts[i].ID)] = true
		}
		for i := range doc.Facts {
			fid := strings.TrimSpace(doc.Facts[i].ID)
			if !kernelFacts[fid] {
				report.addIssue("warning", "kernel_fact_unknown",
					fmt.Sprintf("fact %q is not defined in the IP kernel", fid), "", "", "")
			}
		}
	}

	if len(k.Events) > 0 && !anyAnchor {
		report.addIssue("warning", "kernel_no_anchor",
			fmt.Sprintf("IP kernel %s has events, but no beat covers any kernel event and nothing is omitted", report.Kernel), "", "", "")
	}
}

// KernelCheckReport is the answer of `vivat story kernel check`.
type KernelCheckReport struct {
	OK         bool         `json:"ok"`
	Path       string       `json:"path"`
	Name       string       `json:"name,omitempty"`
	Revision   int          `json:"revision"`
	Characters int          `json:"characters"`
	Facts      int          `json:"facts"`
	Events     int          `json:"events"`
	Variants   int          `json:"variants"`
	Issues     []CheckIssue `json:"issues"`
}

// CheckKernelFile loads an ip-source kernel file and runs the kernel checks:
// structural validation, untitled event warnings and requirement-cycle errors.
func CheckKernelFile(arg string) *KernelCheckReport {
	file, _, err := ResolveKernelSource(arg)
	if err != nil {
		report := &KernelCheckReport{Path: arg, Issues: []CheckIssue{}}
		report.addIssue("error", "path", err.Error())
		return report
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		report := &KernelCheckReport{Path: file, Issues: []CheckIssue{}}
		report.addIssue("error", "read", err.Error())
		return report
	}
	k, perr := ParseKernelXML(raw)
	if perr != nil {
		report := &KernelCheckReport{Path: file, Issues: []CheckIssue{}}
		report.addIssue("error", "parse", fmt.Sprintf("parse %s: %v", file, perr))
		return report
	}
	return CheckKernel(k, file)
}

// CheckKernel runs the kernel checks on an in-memory kernel.
func CheckKernel(k *Kernel, path string) *KernelCheckReport {
	counts := k.Counts()
	report := &KernelCheckReport{
		OK: true, Path: path, Name: k.Name, Revision: k.Revision,
		Characters: counts.Characters, Facts: counts.Facts, Events: counts.Events, Variants: counts.Variants,
		Issues: []CheckIssue{},
	}
	if err := k.Validate(); err != nil {
		report.addIssue("error", "invalid", err.Error())
	}
	if len(k.Characters) == 0 && len(k.Facts) == 0 && len(k.Events) == 0 {
		report.addIssue("error", "kernel_empty",
			"kernel has no characters, facts or events (empty document); add canon with add_character, add_fact or add_event before checking")
	}
	for i := range k.Events {
		if strings.TrimSpace(k.Events[i].Title) == "" {
			report.addIssue("warning", "event_untitled", fmt.Sprintf("event %s: no title", k.Events[i].ID))
		}
	}
	if cycle := kernelRequiresCycle(k); cycle != "" {
		report.addIssue("error", "event_cycle", cycle)
	}
	return report
}

func (r *KernelCheckReport) addIssue(severity, code, message string) {
	r.Issues = append(r.Issues, CheckIssue{Severity: severity, Code: code, Message: message})
	if severity == "error" {
		r.OK = false
	}
}

// IssueCounts returns (errors, warnings).
func (r *KernelCheckReport) IssueCounts() (errs, warns int) {
	for _, issue := range r.Issues {
		if issue.Severity == "error" {
			errs++
		} else {
			warns++
		}
	}
	return errs, warns
}

// kernelRequiresCycle returns a human-readable cycle description, if any.
func kernelRequiresCycle(k *Kernel) string {
	deps := map[string][]string{}
	for i := range k.Events {
		deps[k.Events[i].ID] = k.Events[i].Requires
	}
	const (
		white = 0
		gray  = 1
		black = 2
	)
	state := map[string]int{}
	var path []string
	var visit func(string) string
	visit = func(id string) string {
		state[id] = gray
		path = append(path, id)
		for _, dep := range deps[id] {
			switch state[dep] {
			case gray:
				return fmt.Sprintf("event requires form a cycle: %s → %s", strings.Join(path, " → "), dep)
			case white:
				if msg := visit(dep); msg != "" {
					return msg
				}
			}
		}
		path = path[:len(path)-1]
		state[id] = black
		return ""
	}
	for i := range k.Events {
		id := k.Events[i].ID
		if state[id] == white {
			if msg := visit(id); msg != "" {
				return msg
			}
		}
	}
	return ""
}
