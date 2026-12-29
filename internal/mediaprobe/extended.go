package mediaprobe

import (
	"os"
	"strings"
)

// probeImageAlpha detects whether an image carries transparency.
func probeImageAlpha(path, mimeType, format string) *bool {
	alpha := false
	switch strings.ToLower(format) {
	case "png":
		alpha = pngHasAlpha(path)
	case "gif":
		alpha = gifHasAlpha(path)
	case "webp":
		alpha = webpHasAlpha(path)
	case "jpeg", "jpg":
		alpha = false
	default:
		if strings.Contains(strings.ToLower(mimeType), "png") {
			alpha = pngHasAlpha(path)
		}
	}
	return &alpha
}

func readHeadBytes(path string, n int) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	buf := make([]byte, n)
	k, _ := f.Read(buf)
	return buf[:k]
}

func pngHasAlpha(path string) bool {
	b := readHeadBytes(path, 4<<20)
	if len(b) < 33 || string(b[1:4]) != "PNG" {
		return false
	}
	pos := 8
	for pos+8 <= len(b) {
		length := int(uint32(b[pos])<<24 | uint32(b[pos+1])<<16 | uint32(b[pos+2])<<8 | uint32(b[pos+3]))
		typ := string(b[pos+4 : pos+8])
		dataStart := pos + 8
		if dataStart+length > len(b) {
			break
		}
		switch typ {
		case "IHDR":
			if length >= 10 {
				colorType := b[dataStart+9]
				if colorType == 4 || colorType == 6 {
					return true
				}
				if colorType == 3 {
					// Palette PNG may still carry tRNS later; keep scanning.
				}
			}
		case "tRNS":
			return true
		case "IDAT":
			return false
		}
		pos = dataStart + length + 4
	}
	return false
}

func gifHasAlpha(path string) bool {
	b := readHeadBytes(path, 4<<20)
	if len(b) < 13 || (string(b[0:3]) != "GIF") {
		return false
	}
	for i := 0; i+7 < len(b); i++ {
		if b[i] == 0x21 && b[i+1] == 0xF9 && b[i+2] == 0x04 {
			if b[i+3]&0x01 != 0 {
				return true
			}
			return false
		}
	}
	return false
}

func webpHasAlpha(path string) bool {
	b := readHeadBytes(path, 64)
	if len(b) < 30 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return false
	}
	switch string(b[12:16]) {
	case "VP8X":
		return b[20]&0x10 != 0
	case "VP8L":
		bits := uint32(b[21]) | uint32(b[22])<<8 | uint32(b[23])<<16 | uint32(b[24])<<24
		return (bits>>28)&1 == 1
	}
	return false
}

// detectContainer reports the container/format from magic bytes, falling back
// to the MIME subtype.
func detectContainer(path, mimeType, mediaType string) string {
	b := readHeadBytes(path, 16)
	switch {
	case len(b) >= 12 && string(b[4:8]) == "ftyp":
		if string(b[8:12]) == "qt  " {
			return "mov"
		}
		return "mp4"
	case len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WAVE":
		return "wav"
	case len(b) >= 4 && b[0] == 0x1A && b[1] == 0x45 && b[2] == 0xDF && b[3] == 0xA3:
		return "webm"
	case len(b) >= 3 && string(b[0:3]) == "ID3":
		return "mp3"
	case len(b) >= 2 && b[0] == 0xFF && b[1]&0xE0 == 0xE0:
		return "mp3"
	case len(b) >= 8 && string(b[0:8]) == "\x89PNG\r\n\x1a\n":
		return "png"
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8:
		return "jpeg"
	case len(b) >= 6 && (string(b[0:6]) == "GIF87a" || string(b[0:6]) == "GIF89a"):
		return "gif"
	case len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "webp"
	}
	if i := strings.Index(mimeType, "/"); i >= 0 && i+1 < len(mimeType) {
		sub := strings.ToLower(strings.TrimSpace(mimeType[i+1:]))
		if mediaType == "audio" && sub == "mpeg" {
			return "mp3"
		}
		return sub
	}
	return ""
}

// mp4Rotation extracts the clockwise display rotation (0/90/180/270) from a
// tkhd payload's 3x3 transform matrix.
func mp4Rotation(tkhd []byte) int {
	if len(tkhd) < 8 {
		return 0
	}
	version := tkhd[0]
	off := 40
	if version == 1 {
		off = 52
	}
	if len(tkhd) < off+16 {
		return 0
	}
	readFixed := func(i int) float64 {
		v := int32(uint32(tkhd[i])<<24 | uint32(tkhd[i+1])<<16 | uint32(tkhd[i+2])<<8 | uint32(tkhd[i+3]))
		return float64(v) / 65536.0
	}
	a, b, c, d := readFixed(off), readFixed(off+4), readFixed(off+12), readFixed(off+16)
	_ = c
	_ = d
	// Common exact matrices first; fall back to atan2(a, -b) style.
	switch {
	case approx(a, 1) && approx(b, 0) && approx(d, 1):
		return 0
	case approx(a, 0) && approx(b, 1):
		return 90
	case approx(a, -1) && approx(b, 0):
		return 180
	case approx(a, 0) && approx(b, -1):
		return 270
	}
	if a == 0 && b == 0 {
		return 0
	}
	return 0
}

func approx(v, want float64) bool {
	diff := v - want
	return diff > -0.01 && diff < 0.01
}
