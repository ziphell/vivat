package timeline

import (
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// FontCoverage is the set of code points a font file can draw, as merged ranges.
type FontCoverage struct {
	ranges [][2]uint32
}

func (c *FontCoverage) add(start, end uint32) {
	if end < start || start > 0x10ffff {
		return
	}
	if start > 0x10ffff {
		return
	}
	if end > 0x10ffff {
		end = 0x10ffff
	}
	c.ranges = append(c.ranges, [2]uint32{start, end})
}

// Covers reports whether codePoint is mapped to a non-zero glyph.
func (c *FontCoverage) Covers(codePoint rune) bool {
	cp := uint32(codePoint)
	low, high := 0, len(c.ranges)-1
	for low <= high {
		mid := (low + high) / 2
		r := c.ranges[mid]
		if cp < r[0] {
			high = mid - 1
		} else if cp > r[1] {
			low = mid + 1
		} else {
			return true
		}
	}
	return false
}

func fcU16(b []byte, off int) (int, error) {
	if off < 0 || off+2 > len(b) {
		return 0, errors.New("font table is truncated")
	}
	return int(binary.BigEndian.Uint16(b[off : off+2])), nil
}

func fcU32(b []byte, off int) (uint32, error) {
	if off < 0 || off+4 > len(b) {
		return 0, errors.New("font table is truncated")
	}
	return binary.BigEndian.Uint32(b[off : off+4]), nil
}

func fcTag(b []byte, off int) (string, error) {
	if off < 0 || off+4 > len(b) {
		return "", errors.New("font table is truncated")
	}
	return string(b[off : off+4]), nil
}

func fcParseFormat4(b []byte, base int, out *FontCoverage) error {
	segCount, err := fcU16(b, base+6)
	if err != nil {
		return err
	}
	segCount >>= 1
	endCodes := base + 14
	startCodes := endCodes + segCount*2 + 2
	idDeltas := startCodes + segCount*2
	idRangeOffsets := idDeltas + segCount*2
	for index := 0; index < segCount; index++ {
		start, err := fcU16(b, startCodes+index*2)
		if err != nil {
			return err
		}
		end, err := fcU16(b, endCodes+index*2)
		if err != nil {
			return err
		}
		if start == 0xffff && end == 0xffff {
			continue
		}
		if end < start {
			continue
		}
		delta, err := fcU16(b, idDeltas+index*2)
		if err != nil {
			return err
		}
		rangeOffset, err := fcU16(b, idRangeOffsets+index*2)
		if err != nil {
			return err
		}
		runStart := -1
		for cp := start; cp <= end && cp <= 0xfffe; cp++ {
			var glyph int
			if rangeOffset == 0 {
				glyph = (cp + delta) & 0xffff
			} else {
				at := idRangeOffsets + index*2 + rangeOffset + (cp-start)*2
				if at+2 <= len(b) {
					g, _ := fcU16(b, at)
					glyph = g
				}
				if glyph != 0 {
					glyph = (glyph + delta) & 0xffff
				}
			}
			if glyph != 0 {
				if runStart < 0 {
					runStart = cp
				}
			} else if runStart >= 0 {
				out.add(uint32(runStart), uint32(cp-1))
				runStart = -1
			}
		}
		if runStart >= 0 {
			limit := end
			if limit > 0xfffe {
				limit = 0xfffe
			}
			out.add(uint32(runStart), uint32(limit))
		}
	}
	return nil
}

func fcParseFormat12(b []byte, base int, out *FontCoverage) error {
	groups, err := fcU32(b, base+12)
	if err != nil {
		return err
	}
	for index := uint32(0); index < groups; index++ {
		at := base + 16 + int(index)*12
		start, err := fcU32(b, at)
		if err != nil {
			return err
		}
		end, err := fcU32(b, at+4)
		if err != nil {
			return err
		}
		startGlyph, err := fcU32(b, at+8)
		if err != nil {
			return err
		}
		if end < start {
			continue
		}
		first := start
		if startGlyph == 0 {
			first = start + 1
		}
		out.add(first, end)
	}
	return nil
}

func fcParseFormat6(b []byte, base int, out *FontCoverage) error {
	first, err := fcU16(b, base+6)
	if err != nil {
		return err
	}
	count, err := fcU16(b, base+8)
	if err != nil {
		return err
	}
	for index := 0; index < count; index++ {
		glyph, err := fcU16(b, base+10+index*2)
		if err != nil {
			return err
		}
		if glyph != 0 {
			out.add(uint32(first+index), uint32(first+index))
		}
	}
	return nil
}

func fcParseFormat0(b []byte, base int, out *FontCoverage) error {
	if base+6+256 > len(b) {
		return errors.New("font table is truncated")
	}
	for cp := 0; cp < 256; cp++ {
		if b[base+6+cp] != 0 {
			out.add(uint32(cp), uint32(cp))
		}
	}
	return nil
}

// ReadFontCoverage parses the cmap of a TTF/OTF/TTC font file. WOFF/WOFF2 are
// refused (they need a Brotli decompressor).
func ReadFontCoverage(data []byte) (*FontCoverage, error) {
	if len(data) < 12 {
		return nil, errors.New("the file is too small to be a font")
	}
	signature, _ := fcTag(data, 0)
	if signature == "wOFF" || signature == "wOF2" {
		return nil, errors.New("WOFF/WOFF2 fonts cannot be checked; use a .ttf or .otf file")
	}
	sfnt := 0
	if signature == "ttcf" {
		count, err := fcU32(data, 8)
		if err != nil || count < 1 {
			return nil, errors.New("the TrueType collection has no fonts")
		}
		off, err := fcU32(data, 12)
		if err != nil {
			return nil, err
		}
		sfnt = int(off)
	} else {
		version, _ := fcU32(data, 0)
		if version != 0x00010000 && signature != "OTTO" && signature != "true" && signature != "typ1" {
			return nil, errors.New("the file is not a TrueType/OpenType font")
		}
	}
	numTables, err := fcU16(data, sfnt+4)
	if err != nil {
		return nil, err
	}
	cmap := -1
	for index := 0; index < numTables; index++ {
		at := sfnt + 12 + index*16
		tag, err := fcTag(data, at)
		if err != nil {
			return nil, err
		}
		if tag == "cmap" {
			off, err := fcU32(data, at+8)
			if err != nil {
				return nil, err
			}
			cmap = int(off)
			break
		}
	}
	if cmap < 0 {
		return nil, errors.New("the font has no cmap table")
	}
	count, err := fcU16(data, cmap+2)
	if err != nil {
		return nil, err
	}
	out := &FontCoverage{}
	parsed := 0
	for index := 0; index < count; index++ {
		at := cmap + 4 + index*8
		platform, err := fcU16(data, at)
		if err != nil {
			return nil, err
		}
		encoding, err := fcU16(data, at+2)
		if err != nil {
			return nil, err
		}
		off, err := fcU32(data, at+4)
		if err != nil {
			return nil, err
		}
		subtable := cmap + int(off)
		if !(platform == 0 || (platform == 3 && (encoding == 1 || encoding == 10))) {
			continue
		}
		format, err := fcU16(data, subtable)
		if err != nil {
			return nil, err
		}
		switch format {
		case 4:
			if err := fcParseFormat4(data, subtable, out); err != nil {
				return nil, err
			}
			parsed++
		case 12:
			if err := fcParseFormat12(data, subtable, out); err != nil {
				return nil, err
			}
			parsed++
		case 6:
			if err := fcParseFormat6(data, subtable, out); err != nil {
				return nil, err
			}
			parsed++
		case 0:
			if err := fcParseFormat0(data, subtable, out); err != nil {
				return nil, err
			}
			parsed++
		}
	}
	if parsed == 0 {
		return nil, errors.New("the font has no supported Unicode cmap subtable")
	}
	sort.Slice(out.ranges, func(i, j int) bool {
		if out.ranges[i][0] != out.ranges[j][0] {
			return out.ranges[i][0] < out.ranges[j][0]
		}
		return out.ranges[i][1] < out.ranges[j][1]
	})
	merged := make([][2]uint32, 0, len(out.ranges))
	for _, r := range out.ranges {
		if n := len(merged); n > 0 && r[0] <= merged[n-1][1]+1 {
			if r[1] > merged[n-1][1] {
				merged[n-1][1] = r[1]
			}
		} else {
			merged = append(merged, r)
		}
	}
	out.ranges = merged
	return out, nil
}

// IsIgnorableCodePoint reports code points that shape text but carry no glyph
// of their own (joiners, selectors, controls).
func IsIgnorableCodePoint(cp rune) bool {
	if cp < 0x20 || (cp >= 0x7f && cp <= 0x9f) {
		return true
	}
	switch {
	case cp == 0x00ad || cp == 0x034f || cp == 0x061c:
		return true
	case cp >= 0x115f && cp <= 0x1160:
		return true
	case cp >= 0x17b4 && cp <= 0x17b5:
		return true
	case cp >= 0x180b && cp <= 0x180e:
		return true
	case cp >= 0x200b && cp <= 0x200f:
		return true
	case cp >= 0x202a && cp <= 0x202e:
		return true
	case cp >= 0x2060 && cp <= 0x206f:
		return true
	case cp == 0x3164:
		return true
	case cp >= 0xfe00 && cp <= 0xfe0f:
		return true
	case cp == 0xfeff || cp == 0xffa0:
		return true
	case cp >= 0xfff0 && cp <= 0xfff8:
		return true
	case cp >= 0x1bca0 && cp <= 0x1bca3:
		return true
	case cp >= 0x1d173 && cp <= 0x1d17a:
		return true
	case cp >= 0xe0000 && cp <= 0xe0fff:
		return true
	}
	return false
}

// MissingTextCodePoints lists unique visible characters of text the font cannot draw.
func MissingTextCodePoints(coverage *FontCoverage, text string) []rune {
	missing := make([]rune, 0)
	seen := map[rune]bool{}
	for _, char := range text {
		if IsIgnorableCodePoint(char) || unicode.IsSpace(char) {
			continue
		}
		if seen[char] {
			continue
		}
		seen[char] = true
		if !coverage.Covers(char) {
			missing = append(missing, char)
		}
	}
	return missing
}

// DescribeMissingGlyphs renders a readable list: `你 (U+4F60), 好 (U+597D)`.
func DescribeMissingGlyphs(chars []rune) string {
	limit := len(chars)
	if limit > 12 {
		limit = 12
	}
	parts := make([]string, 0, limit)
	for _, char := range chars[:limit] {
		parts = append(parts, fmt.Sprintf("%c (U+%04X)", char, char))
	}
	return strings.Join(parts, ", ")
}

// ProjectFontDir is the directory holding a bundle's project font files
// (<parent of the timeline directory>/fonts).
func ProjectFontDir(baseDir string) string {
	if strings.TrimSpace(baseDir) == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(baseDir), "fonts")
}
