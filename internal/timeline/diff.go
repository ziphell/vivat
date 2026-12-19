package timeline

import (
	"fmt"
	"strings"
)

type diffOp struct {
	kind byte // ' ' same, '-' removed, '+' added
	line string
}

// DiffLines returns a unified-style line diff between two strings.
// It returns "" when the inputs are identical.
func DiffLines(before, after string) string {
	if before == after {
		return ""
	}
	a := strings.Split(before, "\n")
	b := strings.Split(after, "\n")
	n, m := len(a), len(b)
	// LCS table; timelines are small (a few hundred lines at most).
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
	var ops []diffOp
	i, j := 0, 0
	for i < n && j < m {
		if a[i] == b[j] {
			ops = append(ops, diffOp{' ', a[i]})
			i++
			j++
		} else if lcs[i+1][j] >= lcs[i][j+1] {
			ops = append(ops, diffOp{'-', a[i]})
			i++
		} else {
			ops = append(ops, diffOp{'+', b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{'-', a[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{'+', b[j]})
	}

	const ctx = 3
	var out strings.Builder
	k := 0
	for k < len(ops) {
		// find next change
		start := k
		for start < len(ops) && ops[start].kind == ' ' {
			start++
		}
		if start == len(ops) {
			break
		}
		hunkStart := start - ctx
		if hunkStart < 0 {
			hunkStart = 0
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
		if end > hunkEnd {
			end = hunkEnd
		}
		if hunkEnd < end {
			hunkEnd = end
		}
		// compute old/new line offsets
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
