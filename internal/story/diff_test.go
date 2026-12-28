package story

import (
	"fmt"
	"strings"
	"testing"
)

// applyUnifiedLines rebuilds the "after" text from the "before" lines and a
// unified diff produced by DiffLines, checking hunk headers line up.
func applyUnifiedLines(before, diff string) (string, error) {
	a := strings.Split(before, "\n")
	var out []string
	pos := 0 // 0-based index into a
	lines := strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
	for i := 0; i < len(lines); {
		if !strings.HasPrefix(lines[i], "@@ ") {
			return "", fmt.Errorf("expected hunk header, got %q", lines[i])
		}
		var oldStart, oldCount, newStart, newCount int
		if _, err := fmt.Sscanf(lines[i], "@@ -%d,%d +%d,%d @@", &oldStart, &oldCount, &newStart, &newCount); err != nil {
			return "", fmt.Errorf("bad hunk header %q", lines[i])
		}
		if oldStart-1 < pos {
			return "", fmt.Errorf("hunk starts before cursor: %q", lines[i])
		}
		out = append(out, a[pos:oldStart-1]...)
		pos = oldStart - 1
		i++
		seenOld, seenNew := 0, 0
		for i < len(lines) && !strings.HasPrefix(lines[i], "@@ ") {
			if lines[i] == "" {
				return "", fmt.Errorf("empty diff line")
			}
			body := lines[i][1:]
			switch lines[i][0] {
			case ' ':
				if pos >= len(a) || a[pos] != body {
					return "", fmt.Errorf("context mismatch at line %d: %q", pos+1, body)
				}
				out = append(out, body)
				pos++
				seenOld++
				seenNew++
			case '-':
				if pos >= len(a) || a[pos] != body {
					return "", fmt.Errorf("removed line mismatch at line %d: %q", pos+1, body)
				}
				pos++
				seenOld++
			case '+':
				out = append(out, body)
				seenNew++
			default:
				return "", fmt.Errorf("unexpected diff prefix %q", lines[i])
			}
			i++
		}
		if seenOld != oldCount || seenNew != newCount {
			return "", fmt.Errorf("hunk counts say -%d,+%d but saw -%d,+%d", oldCount, newCount, seenOld, seenNew)
		}
	}
	out = append(out, a[pos:]...)
	return strings.Join(out, "\n"), nil
}

func diffRoundTrip(t *testing.T, before, after string) string {
	t.Helper()
	diff := DiffLines(before, after)
	if diff == "" {
		t.Fatalf("expected a diff")
	}
	got, err := applyUnifiedLines(before, diff)
	if err != nil {
		t.Fatalf("diff does not apply: %v\n%s", err, diff)
	}
	if got != after {
		t.Fatalf("rebuilt text differs from after:\n%s", diff)
	}
	return diff
}

func TestDiffLinesRoundTrip(t *testing.T) {
	if DiffLines("a\nb", "a\nb") != "" {
		t.Fatal("identical input must give an empty diff")
	}
	diffRoundTrip(t, "a\nb\nc\nd\n", "a\nB\nc\nd\n")
	diffRoundTrip(t, "a\nb", "a\nnew\nb")
	diffRoundTrip(t, "", "x\ny")
	diffRoundTrip(t, "x\ny", "")
	diffRoundTrip(t, "a\nb\nc\nd\ne\nf\ng\nh\ni\nj\n", "a\nb\nc\nd\nE\nf\ng\nh\ni\nj\nk\n")

	// Large inputs take the anchor path (product over the LCS cap): lines are
	// mostly unique, a few are edited / inserted / deleted.
	var before, after []string
	for i := 0; i < 3000; i++ {
		before = append(before, fmt.Sprintf("<node id=\"n%d\" />", i))
	}
	for i := 0; i < 3000; i++ {
		switch i {
		case 100:
			after = append(after, "<node id=\"n100\" edited=\"1\" />")
		case 1500:
			after = append(after, "<node id=\"inserted\" />", before[i])
		case 2000:
			// deleted
		default:
			after = append(after, before[i])
		}
	}
	b := strings.Join(before, "\n")
	af := strings.Join(after, "\n")
	diff := diffRoundTrip(t, b, af)
	if strings.Count(diff, "@@ ") != 3 {
		t.Fatalf("expected 3 hunks, got:\n%s", diff)
	}
	if !strings.Contains(diff, "-<node id=\"n100\" />") || !strings.Contains(diff, "+<node id=\"n100\" edited=\"1\" />") {
		t.Fatalf("edit not shown:\n%s", diff)
	}
	if strings.Contains(diff, `-<node id="n0" />`) {
		t.Fatalf("unchanged line marked removed:\n%s", diff)
	}
}

func TestDiffLinesScale(t *testing.T) {
	// ~30k lines (a very large script) with a couple of edits: must be fast.
	var before, after []string
	for i := 0; i < 30000; i++ {
		before = append(before, fmt.Sprintf("  <prose id=\"p%d\">line %d</prose>", i, i))
	}
	after = append(after, before...)
	after[100] = after[100] + "<prose id=\"p100b\">x</prose>"
	after = append(after[:20000], after[20001:]...)
	diff := DiffLines(strings.Join(before, "\n"), strings.Join(after, "\n"))
	if strings.Count(diff, "@@ ") != 2 {
		t.Fatalf("expected 2 hunks for a large diff")
	}
}
