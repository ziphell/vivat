package story

import (
	"fmt"
	"strings"
)

type lineDiffOp struct {
	kind byte // ' ' same, '-' removed, '+' added
	line string
}

// DiffLines returns a unified-style line diff between two script.xml sources
// (3 lines of context, `@@ -old,count +new,count @@` hunks) for the apply
// receipt. It returns "" when the inputs are identical.
//
// A plain LCS table is quadratic and a big script is tens of thousands of
// lines, so the middle is only LCS-diffed when it is small: larger stretches
// are cut at unique anchor lines (patience-style, linear) and each piece is
// diffed on its own. A piece without anchors falls back to a replace hunk.
func DiffLines(before, after string) string {
	if before == after {
		return ""
	}
	ops := diffLineOps(strings.Split(before, "\n"), strings.Split(after, "\n"))
	return formatLineDiff(ops)
}

const diffLCSCap = 2_000_000

func diffLineOps(a, b []string) []lineDiffOp {
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	out := make([]lineDiffOp, 0, p+s+8)
	for i := 0; i < p; i++ {
		out = append(out, lineDiffOp{' ', a[i]})
	}
	out = append(out, diffMiddleOps(a[p:len(a)-s], b[p:len(b)-s])...)
	for i := len(a) - s; i < len(a); i++ {
		out = append(out, lineDiffOp{' ', a[i]})
	}
	return out
}

func diffMiddleOps(a, b []string) []lineDiffOp {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	if len(a) == 0 {
		out := make([]lineDiffOp, 0, len(b))
		for _, l := range b {
			out = append(out, lineDiffOp{'+', l})
		}
		return out
	}
	if len(b) == 0 {
		out := make([]lineDiffOp, 0, len(a))
		for _, l := range a {
			out = append(out, lineDiffOp{'-', l})
		}
		return out
	}
	if len(a)*len(b) <= diffLCSCap {
		return diffLCSOps(a, b)
	}
	// patience-style anchors: lines occurring exactly once on each side.
	idxA, dupA := uniqueLineIndex(a)
	_, dupB := uniqueLineIndex(b)
	type anchor struct{ ai, bi int }
	var anchors []anchor
	lastA := -1
	for j, l := range b {
		if dupB[l] {
			continue
		}
		ai, ok := idxA[l]
		if !ok || dupA[l] || ai <= lastA {
			continue
		}
		anchors = append(anchors, anchor{ai, j})
		lastA = ai
	}
	if len(anchors) == 0 {
		out := make([]lineDiffOp, 0, len(a)+len(b))
		for _, l := range a {
			out = append(out, lineDiffOp{'-', l})
		}
		for _, l := range b {
			out = append(out, lineDiffOp{'+', l})
		}
		return out
	}
	var out []lineDiffOp
	prevA, prevB := 0, 0
	for _, an := range anchors {
		if an.ai > prevA || an.bi > prevB {
			out = append(out, diffSegmentOps(a[prevA:an.ai], b[prevB:an.bi])...)
		}
		out = append(out, lineDiffOp{' ', a[an.ai]})
		prevA, prevB = an.ai+1, an.bi+1
	}
	if prevA < len(a) || prevB < len(b) {
		out = append(out, diffSegmentOps(a[prevA:], b[prevB:])...)
	}
	return out
}

// diffSegmentOps diffs one anchor-delimited segment: LCS when small, else a
// plain replace hunk (never recurses further).
func diffSegmentOps(a, b []string) []lineDiffOp {
	if len(a) == 0 {
		out := make([]lineDiffOp, 0, len(b))
		for _, l := range b {
			out = append(out, lineDiffOp{'+', l})
		}
		return out
	}
	if len(b) == 0 {
		out := make([]lineDiffOp, 0, len(a))
		for _, l := range a {
			out = append(out, lineDiffOp{'-', l})
		}
		return out
	}
	if len(a)*len(b) <= diffLCSCap {
		return diffLCSOps(a, b)
	}
	out := make([]lineDiffOp, 0, len(a)+len(b))
	for _, l := range a {
		out = append(out, lineDiffOp{'-', l})
	}
	for _, l := range b {
		out = append(out, lineDiffOp{'+', l})
	}
	return out
}

func uniqueLineIndex(lines []string) (map[string]int, map[string]bool) {
	idx := make(map[string]int, len(lines))
	dup := map[string]bool{}
	for i, l := range lines {
		if _, seen := idx[l]; seen {
			dup[l] = true
			continue
		}
		idx[l] = i
	}
	return idx, dup
}

func diffLCSOps(a, b []string) []lineDiffOp {
	n, m := len(a), len(b)
	lcs := make([][]int32, n+1)
	for i := range lcs {
		lcs[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	out := make([]lineDiffOp, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		if a[i] == b[j] {
			out = append(out, lineDiffOp{' ', a[i]})
			i++
			j++
		} else if lcs[i+1][j] >= lcs[i][j+1] {
			out = append(out, lineDiffOp{'-', a[i]})
			i++
		} else {
			out = append(out, lineDiffOp{'+', b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, lineDiffOp{'-', a[i]})
	}
	for ; j < m; j++ {
		out = append(out, lineDiffOp{'+', b[j]})
	}
	return out
}

func formatLineDiff(ops []lineDiffOp) string {
	const ctx = 3
	var out strings.Builder
	k := 0
	for k < len(ops) {
		start := k
		for start < len(ops) && ops[start].kind == ' ' {
			start++
		}
		if start == len(ops) {
			break
		}
		hunkStart := start - ctx
		if hunkStart < k {
			hunkStart = k // never repeat context already emitted
		}
		end := start
		lastChange := start
		for end < len(ops) {
			if ops[end].kind != ' ' {
				lastChange = end
			}
			if end-lastChange > ctx && ops[end].kind == ' ' {
				break
			}
			end++
		}
		hunkEnd := lastChange + 1 + ctx
		if hunkEnd > len(ops) {
			hunkEnd = len(ops)
		}
		if hunkEnd < end {
			hunkEnd = end
		}
		oldLine, newLine := 1, 1
		for x := 0; x < hunkStart; x++ {
			if ops[x].kind != '+' {
				oldLine++
			}
			if ops[x].kind != '-' {
				newLine++
			}
		}
		oldCount, newCount := 0, 0
		for x := hunkStart; x < hunkEnd; x++ {
			if ops[x].kind != '+' {
				oldCount++
			}
			if ops[x].kind != '-' {
				newCount++
			}
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", oldLine, oldCount, newLine, newCount)
		for x := hunkStart; x < hunkEnd; x++ {
			out.WriteByte(ops[x].kind)
			out.WriteString(ops[x].line)
			out.WriteByte('\n')
		}
		k = hunkEnd
	}
	return out.String()
}
