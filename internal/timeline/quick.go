package timeline

import (
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var (
	quickRevisionRe    = regexp.MustCompile(`(?is)<timeline\b[^>]*\brevision\s*=\s*"(\d+)"`)
	quickTimelineTagRe = regexp.MustCompile(`(?i)<timeline\b`)
)

// QuickRevision returns a timeline's revision attribute without parsing the
// whole TLML document (the NLE polls it every couple of seconds). ok is false
// when the head of the file is inconclusive and the caller should Load it.
func QuickRevision(file string) (revision int, ok bool, err error) {
	f, err := os.Open(file)
	if err != nil {
		return 0, false, err
	}
	defer f.Close()
	buf := make([]byte, 32*1024)
	n, rerr := f.Read(buf)
	if rerr != nil && rerr != io.EOF {
		return 0, false, rerr
	}
	head := buf[:n]
	if m := quickRevisionRe.FindSubmatch(head); m != nil {
		if v, convErr := strconv.Atoi(string(m[1])); convErr == nil {
			return v, true, nil
		}
	}
	// A complete <timeline ...> tag with no revision attribute means revision 0.
	if quickTimelineTagRe.Match(head) && strings.IndexByte(string(head), '>') >= 0 {
		return 0, true, nil
	}
	return 0, false, nil
}
