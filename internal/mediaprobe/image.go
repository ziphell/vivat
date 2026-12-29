package mediaprobe

import "encoding/binary"

// jpegOrientation returns the EXIF orientation (1–8) from JPEG bytes, defaulting
// to 1 when absent or unparseable.
func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(data); {
		if data[i] != 0xFF {
			break
		}
		marker := data[i+1]
		if marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			i += 2
			continue
		}
		if marker == 0xD9 || marker == 0xDA {
			break
		}
		segLen := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		if segLen < 2 {
			break
		}
		segStart := i + 4
		segEnd := i + 2 + segLen
		if segEnd > len(data) {
			break
		}
		if marker == 0xE1 && segEnd-segStart >= 6 && string(data[segStart:segStart+6]) == "Exif\x00\x00" {
			if o := tiffOrientation(data[segStart+6 : segEnd]); o >= 1 && o <= 8 {
				return o
			}
		}
		i = segEnd
	}
	return 1
}

func tiffOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifd := int(bo.Uint32(tiff[4:8]))
	if ifd < 0 || ifd+2 > len(tiff) {
		return 1
	}
	n := int(bo.Uint16(tiff[ifd : ifd+2]))
	pos := ifd + 2
	for j := 0; j < n && pos+12 <= len(tiff); j++ {
		tag := bo.Uint16(tiff[pos : pos+2])
		typ := bo.Uint16(tiff[pos+2 : pos+4])
		count := bo.Uint32(tiff[pos+4 : pos+8])
		if tag == 0x0112 && typ == 3 && count >= 1 {
			val := bo.Uint16(tiff[pos+8 : pos+10])
			if val >= 1 && val <= 8 {
				return int(val)
			}
		}
		pos += 12
	}
	return 1
}
