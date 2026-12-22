package timeline

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// buildTestFont returns a minimal sfnt (TTF) with one Unicode cmap subtable
// (format 12) covering exactly the given code points with glyph ids 1..n.
func buildTestFont(t *testing.T, covered []rune) []byte {
	t.Helper()
	groups := len(covered)
	subLen := 16 + groups*12
	cmapLen := 12 + subLen
	fontLen := 28 + cmapLen
	b := make([]byte, fontLen)
	binary.BigEndian.PutUint32(b[0:], 0x00010000)
	binary.BigEndian.PutUint16(b[4:], 1)
	copy(b[12:16], "cmap")
	binary.BigEndian.PutUint32(b[16:], 0)
	binary.BigEndian.PutUint32(b[20:], 28)
	binary.BigEndian.PutUint32(b[24:], uint32(cmapLen))
	// cmap header
	c := 28
	binary.BigEndian.PutUint16(b[c:], 0)
	binary.BigEndian.PutUint16(b[c+2:], 1)
	binary.BigEndian.PutUint16(b[c+4:], 3)
	binary.BigEndian.PutUint16(b[c+6:], 10)
	binary.BigEndian.PutUint32(b[c+8:], 12)
	// format 12 subtable
	s := c + 12
	binary.BigEndian.PutUint16(b[s:], 12)
	binary.BigEndian.PutUint16(b[s+2:], 0)
	binary.BigEndian.PutUint32(b[s+4:], uint32(subLen))
	binary.BigEndian.PutUint32(b[s+8:], 0)
	binary.BigEndian.PutUint32(b[s+12:], uint32(groups))
	for i, r := range covered {
		at := s + 16 + i*12
		binary.BigEndian.PutUint32(b[at:], uint32(r))
		binary.BigEndian.PutUint32(b[at+4:], uint32(r))
		binary.BigEndian.PutUint32(b[at+8:], uint32(i+1))
	}
	return b
}

func TestReadFontCoverage(t *testing.T) {
	data := buildTestFont(t, []rune{'A', '你'})
	cov, err := ReadFontCoverage(data)
	if err != nil {
		t.Fatalf("ReadFontCoverage: %v", err)
	}
	if !cov.Covers('A') || !cov.Covers('你') || cov.Covers('好') || cov.Covers('B') {
		t.Fatalf("coverage wrong: A=%v 你=%v 好=%v B=%v", cov.Covers('A'), cov.Covers('你'), cov.Covers('好'), cov.Covers('B'))
	}
	missing := MissingTextCodePoints(cov, "你 好\nA你 好")
	if len(missing) != 1 || missing[0] != '好' {
		t.Fatalf("missing = %q", string(missing))
	}
	if got := DescribeMissingGlyphs(missing); got != "好 (U+597D)" {
		t.Fatalf("describe = %q", got)
	}
	if MissingTextCodePoints(cov, "A\u200b你") != nil && len(MissingTextCodePoints(cov, "A\u200b你")) != 0 {
		t.Fatal("ignorable code points must be skipped")
	}
	if _, err := ReadFontCoverage([]byte("wOFF0000000000")); err == nil || !strings.Contains(err.Error(), "WOFF") {
		t.Fatalf("woff err = %v", err)
	}
	if _, err := ReadFontCoverage([]byte("short")); err == nil || !strings.Contains(err.Error(), "too small") {
		t.Fatalf("small err = %v", err)
	}
	if _, err := ReadFontCoverage([]byte("0123456789abcdef")); err == nil || !strings.Contains(err.Error(), "not a TrueType") {
		t.Fatalf("garbage err = %v", err)
	}
}

func TestCheckFontFilesAndGlyphCoverage(t *testing.T) {
	root := t.TempDir()
	fontsDir := filepath.Join(root, "fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fontFile := filepath.Join(fontsDir, "noto-sans-sc.ttf")
	if err := os.WriteFile(fontFile, buildTestFont(t, []rune{'A', '你'}), 0o644); err != nil {
		t.Fatal(err)
	}
	cutDir := filepath.Join(root, "cut")
	if err := os.MkdirAll(cutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeSrc := func(text string) {
		src := `<timeline width="640" height="360"><track kind="caption"><cue id="q1" at="0s" for="1s">` + text + `</cue></track></timeline>`
		if err := os.WriteFile(filepath.Join(cutDir, DefaultSourceFile), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// covered text → OK
	writeSrc("你 A")
	if report := CheckFile(cutDir); !report.OK {
		t.Fatalf("covered text report = %+v", report.Issues)
	}
	// missing glyph → missing-glyph
	writeSrc("你好 A")
	report := CheckFile(cutDir)
	codes := map[string]string{}
	for _, issue := range report.Issues {
		codes[issue.Code] = issue.Message
	}
	if report.OK || !strings.Contains(codes["missing-glyph"], "好 (U+597D)") || !strings.Contains(codes["missing-glyph"], "noto-sans-sc") {
		t.Fatalf("missing-glyph report = %+v", report.Issues)
	}
	// missing font file → missing-font
	if err := os.WriteFile(fontFile, []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeSrc("A")
	report = CheckFile(cutDir)
	if report.OK || !strings.Contains(report.Issues[0].Code, "bad-font") {
		t.Fatalf("bad-font report = %+v", report.Issues)
	}
	if err := os.Remove(fontFile); err != nil {
		t.Fatal(err)
	}
	report = CheckFile(cutDir)
	found := false
	for _, issue := range report.Issues {
		if issue.Code == "missing-font" {
			found = true
		}
	}
	if report.OK || !found {
		t.Fatalf("missing-font report = %+v", report.Issues)
	}
	// the same catalog font installed on this machine satisfies the check
	stubInstalledFonts(t, []string{"Noto Sans SC"})
	if report := CheckFile(cutDir); !report.OK {
		t.Fatalf("installed catalog font report = %+v", report.Issues)
	}
}
