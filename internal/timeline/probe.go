package timeline

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
)

// SourceInfo is what ProbeFile reads from a media file's container headers.
type SourceInfo struct {
	Path       string   `json:"path"`
	Duration   *float64 `json:"duration"`
	Width      int      `json:"width,omitempty"`
	Height     int      `json:"height,omitempty"`
	FPS        float64  `json:"fps,omitempty"`
	FrameCount int      `json:"frameCount,omitempty"`
	Codec      string   `json:"codec,omitempty"`
	HasAudio   bool     `json:"hasAudio,omitempty"`
	Message    string   `json:"message,omitempty"`
}

func durPtr(v float64) *float64 { return &v }

// ProbeFile reads the container metadata of a media file (mp4/mov, webm/mkv, wav,
// mp3) without decoding it. Failures are reported in SourceInfo.Message instead
// of an error so one bad file does not abort a batch.
func ProbeFile(path string) SourceInfo {
	info := SourceInfo{Path: path}
	f, err := os.Open(path)
	if err != nil {
		info.Message = err.Error()
		return info
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		info.Message = err.Error()
		return info
	}
	size := st.Size()
	head := make([]byte, 12)
	if _, err := f.ReadAt(head, 0); err != nil && !errors.Is(err, io.EOF) {
		info.Message = err.Error()
		return info
	}
	switch {
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		if err := probeMP4(f, size, &info); err != nil {
			info.Message = err.Error()
		}
	case len(head) >= 4 && string(head[0:4]) == "RIFF":
		if err := probeWAV(f, size, &info); err != nil {
			info.Message = err.Error()
		}
	case len(head) >= 4 && binary.BigEndian.Uint32(head[0:4]) == 0x1A45DFA3:
		if err := probeWebM(f, size, &info); err != nil {
			info.Message = err.Error()
		}
	default:
		// ID3-tagged or bare mp3
		if len(head) >= 3 && string(head[0:3]) == "ID3" || (len(head) >= 2 && head[0] == 0xFF && head[1]&0xE0 == 0xE0) {
			if err := probeMP3(f, size, &info); err != nil {
				info.Message = err.Error()
			}
		} else {
			info.Message = "unsupported media container (supported: mp4, mov, webm, mkv, wav, mp3)"
		}
	}
	if info.Duration == nil && info.Message == "" {
		info.Message = "container header carries no duration"
	}
	if info.Duration != nil && *info.Duration <= 0 {
		info.Duration = nil
		if info.Message == "" {
			info.Message = "container duration is not positive"
		}
	}
	return info
}

// ------------------------------------------------------------------ MP4/MOV

type mp4Box struct {
	typ   string
	start int64 // payload start
	end   int64
}

func readAt(f *os.File, off int64, n int) ([]byte, error) {
	if n <= 0 {
		return nil, nil
	}
	buf := make([]byte, n)
	_, err := f.ReadAt(buf, off)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(buf) < n {
		return buf, nil
	}
	return buf, nil
}

func mp4Children(f *os.File, start, end int64) []mp4Box {
	var out []mp4Box
	off := start
	for off+8 <= end {
		hdr, err := readAt(f, off, 8)
		if err != nil || len(hdr) < 8 {
			break
		}
		size := int64(binary.BigEndian.Uint32(hdr[0:4]))
		typ := string(hdr[4:8])
		header := int64(8)
		if size == 1 {
			ext, _ := readAt(f, off+8, 8)
			if len(ext) >= 8 {
				size = int64(binary.BigEndian.Uint64(ext))
				header = 16
			}
		} else if size == 0 {
			size = end - off
		}
		if size < header || off+size > end {
			// tolerate truncated last atom
			if off+header > end {
				break
			}
			size = end - off
		}
		out = append(out, mp4Box{typ: typ, start: off + header, end: off + size})
		off += size
	}
	return out
}

func mp4Find(f *os.File, box mp4Box, typ string) *mp4Box {
	for _, child := range mp4Children(f, box.start, box.end) {
		if child.typ == typ {
			c := child
			return &c
		}
	}
	return nil
}

var mp4Codecs = map[string]string{
	"avc1": "avc", "avc3": "avc", "hvc1": "hevc", "hev1": "hevc", "vp09": "vp9", "av01": "av1",
	"mp4v": "mp4v", "jpeg": "mjpeg", "mp4a": "aac", "Opus": "opus", "fLaC": "flac", "ac-3": "ac3",
	"alac": "alac", "samr": "amr", "sowt": "pcm", "twos": "pcm", "lpcm": "pcm",
}

func probeMP4(f *os.File, size int64, info *SourceInfo) error {
	root := mp4Box{start: 0, end: size}
	moov := mp4Find(f, root, "moov")
	if moov == nil {
		return errors.New("mp4: no moov atom (video may be unfinalized)")
	}
	if mvhd := mp4Find(f, *moov, "mvhd"); mvhd != nil {
		payload, _ := readAt(f, mvhd.start, int(mvhd.end-mvhd.start))
		if len(payload) >= 20 {
			version := payload[0]
			if version == 1 && len(payload) >= 32 {
				timescale := binary.BigEndian.Uint32(payload[20:24])
				duration := binary.BigEndian.Uint64(payload[24:32])
				if timescale > 0 {
					info.Duration = durPtr(float64(duration) / float64(timescale))
				}
			} else {
				timescale := binary.BigEndian.Uint32(payload[12:16])
				duration := binary.BigEndian.Uint32(payload[16:20])
				if timescale > 0 {
					info.Duration = durPtr(float64(duration) / float64(timescale))
				}
			}
		}
	}
	var (
		videoTicks float64
		videoScale float64
	)
	for _, child := range mp4Children(f, moov.start, moov.end) {
		if child.typ != "trak" {
			continue
		}
		trak := child
		handler := ""
		mdia := mp4Find(f, trak, "mdia")
		if mdia == nil {
			continue
		}
		if hdlr := mp4Find(f, *mdia, "hdlr"); hdlr != nil {
			payload, _ := readAt(f, hdlr.start, 12)
			if len(payload) >= 12 {
				handler = string(payload[8:12])
			}
		}
		var trackScale float64
		var trackSamples, trackTicks int64
		if mdhd := mp4Find(f, *mdia, "mdhd"); mdhd != nil {
			payload, _ := readAt(f, mdhd.start, int(mdhd.end-mdhd.start))
			if len(payload) >= 20 {
				if payload[0] == 1 && len(payload) >= 32 {
					trackScale = float64(binary.BigEndian.Uint32(payload[20:24]))
				} else {
					trackScale = float64(binary.BigEndian.Uint32(payload[12:16]))
				}
			}
		}
		if minf := mp4Find(f, *mdia, "minf"); minf != nil {
			if stbl := mp4Find(f, *minf, "stbl"); stbl != nil {
				if stts := mp4Find(f, *stbl, "stts"); stts != nil {
					payload, _ := readAt(f, stts.start, int(stts.end-stts.start))
					if len(payload) >= 8 {
						n := int(binary.BigEndian.Uint32(payload[4:8]))
						for i := 0; i < n && 8+i*8+8 <= len(payload); i++ {
							count := int64(binary.BigEndian.Uint32(payload[8+i*8 : 12+i*8]))
							delta := int64(binary.BigEndian.Uint32(payload[12+i*8 : 16+i*8]))
							trackSamples += count
							trackTicks += count * delta
						}
					}
				}
				if stsd := mp4Find(f, *stbl, "stsd"); stsd != nil {
					payload, _ := readAt(f, stsd.start, int(min(64, stsd.end-stsd.start)))
					if len(payload) >= 16 {
						entryCount := int(binary.BigEndian.Uint32(payload[4:8]))
						if entryCount > 0 && len(payload) >= 16 {
							fourcc := string(payload[12:16])
							if codec, ok := mp4Codecs[fourcc]; ok && info.Codec == "" {
								info.Codec = codec
							} else if info.Codec == "" {
								info.Codec = strings.TrimSpace(fourcc)
							}
							if handler == "vide" && len(payload) >= 44 && info.Width == 0 && info.Height == 0 {
								info.Width = int(binary.BigEndian.Uint16(payload[40:42]))
								info.Height = int(binary.BigEndian.Uint16(payload[42:44]))
							}
						}
					}
				}
			}
		}
		switch handler {
		case "vide":
			if info.Width == 0 {
				if tkhd := mp4Find(f, trak, "tkhd"); tkhd != nil {
					payload, _ := readAt(f, tkhd.start, int(tkhd.end-tkhd.start))
					if len(payload) >= 8 {
						info.Width = int(binary.BigEndian.Uint32(payload[len(payload)-8:len(payload)-4]) >> 16)
						info.Height = int(binary.BigEndian.Uint32(payload[len(payload)-4:]) >> 16)
					}
				}
			}
			info.FrameCount = int(trackSamples)
			if trackScale > 0 && trackTicks > 0 {
				seconds := float64(trackTicks) / trackScale
				if trackSamples > 0 && seconds > 0 {
					info.FPS = math.Round(float64(trackSamples)/seconds*1000) / 1000
				}
			}
			videoTicks, videoScale = float64(trackTicks), trackScale
		case "soun":
			info.HasAudio = true
		}
	}
	if info.Duration == nil && videoScale > 0 && videoTicks > 0 {
		info.Duration = durPtr(videoTicks / videoScale)
	}
	if info.Duration == nil {
		return errors.New("mp4: no readable duration")
	}
	return nil
}

// ------------------------------------------------------------------ WAV

func probeWAV(f *os.File, size int64, info *SourceInfo) error {
	head, _ := readAt(f, 0, int(min(12, size)))
	if len(head) < 12 || string(head[8:12]) != "WAVE" {
		return errors.New("wav: not a RIFF/WAVE file")
	}
	var byteRate uint32
	var dataSize uint32
	off := int64(12)
	for off+8 <= size {
		hdr, _ := readAt(f, off, 8)
		if len(hdr) < 8 {
			break
		}
		id := string(hdr[0:4])
		csize := int64(binary.LittleEndian.Uint32(hdr[4:8]))
		switch id {
		case "fmt ":
			body, _ := readAt(f, off+8, int(min(16, csize)))
			if len(body) >= 12 {
				byteRate = binary.LittleEndian.Uint32(body[8:12])
			}
		case "data":
			dataSize = uint32(csize)
		}
		off += 8 + csize + (csize & 1)
	}
	info.HasAudio = true
	info.Codec = "pcm"
	if dataSize == 0 {
		dataSize = uint32(max(0, size-off))
	}
	if byteRate > 0 && dataSize > 0 {
		info.Duration = durPtr(float64(dataSize) / float64(byteRate))
		return nil
	}
	return errors.New("wav: missing fmt or data chunk")
}

// ------------------------------------------------------------------ MP3

func probeMP3(f *os.File, size int64, info *SourceInfo) error {
	info.HasAudio = true
	info.Codec = "mp3"
	start := int64(0)
	head, _ := readAt(f, 0, 10)
	if len(head) >= 10 && string(head[0:3]) == "ID3" {
		s := head[6:10]
		tagSize := int64(s[0]&0x7F)<<21 | int64(s[1]&0x7F)<<14 | int64(s[2]&0x7F)<<7 | int64(s[3]&0x7F)
		start = 10 + tagSize
		if head[5]&0x10 != 0 {
			start += 10
		}
	}
	frame, _ := readAt(f, start, 4)
	if len(frame) < 4 || frame[0] != 0xFF || frame[1]&0xE0 != 0xE0 {
		// scan for first sync
		found := int64(-1)
		chunk, _ := readAt(f, start, int(min(65536, size-start)))
		for i := 0; i+3 < len(chunk); i++ {
			if chunk[i] == 0xFF && chunk[i+1]&0xE0 == 0xE0 {
				found = start + int64(i)
				break
			}
		}
		if found < 0 {
			return errors.New("mp3: no MPEG frame sync found")
		}
		start = found
		frame, _ = readAt(f, start, 4)
	}
	verBits := (frame[1] >> 3) & 3 // 3 = MPEG1, 2 = MPEG2, 0 = MPEG2.5
	layerBits := (frame[1] >> 1) & 3
	bitrateIdx := (frame[2] >> 4) & 0xF
	sampleRates := map[int]int{3: 44100, 2: 22050, 0: 11025}
	sampleRate := sampleRates[int(verBits)]
	if sampleRate == 0 {
		return errors.New("mp3: unknown sample rate")
	}
	// Layer III bitrate tables (kbps)
	mpeg1 := []int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	mpeg2 := []int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
	bitrate := 0
	if verBits == 3 {
		bitrate = mpeg1[bitrateIdx]
	} else {
		bitrate = mpeg2[bitrateIdx]
	}
	if bitrate == 0 {
		return errors.New("mp3: free-format or invalid bitrate")
	}
	if layerBits != 1 {
		// Only Layer III durations are offered; others fall back to bitrate math.
	}
	samplesPerFrame := 1152
	if verBits != 3 {
		samplesPerFrame = 576
	}
	mono := (frame[3] >> 6) == 3
	// Xing/Info header sits after the frame header + side info.
	sideLen := 17
	if !mono {
		sideLen = 32
	}
	if verBits != 3 {
		sideLen = 9
		if !mono {
			sideLen = 17
		}
	}
	var frames int64
	xing, _ := readAt(f, start+4+int64(sideLen), 12)
	if len(xing) >= 12 && (string(xing[0:4]) == "Xing" || string(xing[0:4]) == "Info") {
		flags := binary.BigEndian.Uint32(xing[4:8])
		if flags&1 != 0 {
			frames = int64(binary.BigEndian.Uint32(xing[8:12]))
		}
	}
	var seconds float64
	if frames > 0 {
		seconds = float64(frames) * float64(samplesPerFrame) / float64(sampleRate)
	} else {
		seconds = float64(size-start) * 8 / float64(bitrate*1000)
	}
	if seconds <= 0 {
		return errors.New("mp3: no duration")
	}
	info.Duration = durPtr(seconds)
	return nil
}

// ------------------------------------------------------------------ WebM/MKV (EBML)

func probeWebM(f *os.File, size int64, info *SourceInfo) error {
	limit := int(min(size, 8<<20))
	data, err := readAt(f, 0, limit)
	if err != nil {
		return err
	}
	reader := &ebmlReader{data: data}
	// top-level: EBML header then Segment
	for reader.pos < len(data) {
		id, err := reader.readID()
		if err != nil {
			break
		}
		sz, unknown, err := reader.readSize()
		if err != nil {
			break
		}
		if id == 0x18538067 { // Segment
			segEnd := len(data)
			if !unknown && reader.pos+int(sz) < segEnd {
				segEnd = reader.pos + int(sz)
			}
			probeEBMLSegment(reader, segEnd, info)
			break
		}
		if unknown {
			break
		}
		reader.pos += int(sz)
	}
	if info.Duration == nil {
		return errors.New("webm: no duration in Info")
	}
	return nil
}

type ebmlReader struct {
	data []byte
	pos  int
}

func (r *ebmlReader) readVint(keepMarker bool) (uint64, bool, error) {
	if r.pos >= len(r.data) {
		return 0, false, io.EOF
	}
	first := r.data[r.pos]
	if first == 0 {
		return 0, false, errors.New("ebml: invalid vint")
	}
	length := 1
	mask := byte(0x80)
	for length <= 8 && first&mask == 0 {
		length++
		mask >>= 1
	}
	if length > 8 || r.pos+length > len(r.data) {
		return 0, false, io.EOF
	}
	var v uint64
	if keepMarker {
		for i := 0; i < length; i++ {
			v = v<<8 | uint64(r.data[r.pos+i])
		}
		r.pos += length
		return v, false, nil
	}
	v = uint64(first &^ mask)
	for i := 1; i < length; i++ {
		v = v<<8 | uint64(r.data[r.pos+i])
	}
	r.pos += length
	allOnes := (uint64(1) << (7 * uint64(length))) - 1
	return v, v == allOnes, nil
}

func (r *ebmlReader) readID() (uint64, error) {
	v, _, err := r.readVint(true)
	return v, err
}

func (r *ebmlReader) readSize() (uint64, bool, error) {
	return r.readVint(false)
}

func (r *ebmlReader) readUint() (uint64, error) {
	sz, _, err := r.readSize()
	if err != nil {
		return 0, err
	}
	if r.pos+int(sz) > len(r.data) {
		return 0, io.EOF
	}
	var v uint64
	for i := 0; i < int(sz); i++ {
		v = v<<8 | uint64(r.data[r.pos+i])
	}
	r.pos += int(sz)
	return v, nil
}

func (r *ebmlReader) readFloat() (float64, error) {
	sz, _, err := r.readSize()
	if err != nil {
		return 0, err
	}
	if r.pos+int(sz) > len(r.data) {
		return 0, io.EOF
	}
	slice := r.data[r.pos : r.pos+int(sz)]
	r.pos += int(sz)
	switch len(slice) {
	case 4:
		return float64(math.Float32frombits(binary.BigEndian.Uint32(slice))), nil
	case 8:
		return math.Float64frombits(binary.BigEndian.Uint64(slice)), nil
	default:
		return 0, fmt.Errorf("ebml: float size %d", len(slice))
	}
}

func (r *ebmlReader) skip(sz uint64) {
	r.pos += int(sz)
	if r.pos > len(r.data) {
		r.pos = len(r.data)
	}
}

func probeEBMLSegment(r *ebmlReader, end int, info *SourceInfo) {
	timecodeScale := uint64(1000000)
	var rawDuration float64
	var videoFPS float64
	for r.pos < end && r.pos < len(r.data) {
		id, err := r.readID()
		if err != nil {
			return
		}
		sz, unknown, err := r.readSize()
		if err != nil || unknown {
			return
		}
		next := r.pos + int(sz)
		switch id {
		case 0x1549A966: // Info
			infoEnd := min(next, len(r.data))
			for r.pos < infoEnd {
				cid, err := r.readID()
				if err != nil {
					break
				}
				csz, _, err := r.readSize()
				if err != nil {
					break
				}
				cend := r.pos + int(csz)
				switch cid {
				case 0x2AD7B1: // TimecodeScale
					if v, err := r.readUint(); err == nil {
						timecodeScale = v
					}
				case 0x4489: // Duration
					if v, err := r.readFloat(); err == nil {
						rawDuration = v
					}
				}
				r.pos = cend
				if r.pos > len(r.data) {
					r.pos = len(r.data)
				}
			}
		case 0x1654AE6B: // Tracks
			tracksEnd := min(next, len(r.data))
			for r.pos < tracksEnd {
				cid, err := r.readID()
				if err != nil {
					break
				}
				csz, _, err := r.readSize()
				if err != nil {
					break
				}
				cend := r.pos + int(csz)
				if cid != 0xAE { // TrackEntry
					r.pos = cend
					continue
				}
				var trackType uint64
				var defaultDuration uint64
				for r.pos < cend && r.pos < len(r.data) {
					fid, err := r.readID()
					if err != nil {
						break
					}
					fsz, _, err := r.readSize()
					if err != nil {
						break
					}
					fend := r.pos + int(fsz)
					switch fid {
					case 0x83: // TrackType
						if v, err := r.readUint(); err == nil {
							trackType = v
						}
					case 0x23E383: // DefaultDuration (ns)
						if v, err := r.readUint(); err == nil {
							defaultDuration = v
						}
					case 0xE0: // Video
						vend := min(fend, len(r.data))
						for r.pos < vend {
							vid, err := r.readID()
							if err != nil {
								break
							}
							vsz, _, err := r.readSize()
							if err != nil {
								break
							}
							vend2 := r.pos + int(vsz)
							switch vid {
							case 0xB0: // PixelWidth
								if v, err := r.readUint(); err == nil {
									info.Width = int(v)
								}
							case 0xBA: // PixelHeight
								if v, err := r.readUint(); err == nil {
									info.Height = int(v)
								}
							}
							r.pos = vend2
							if r.pos > len(r.data) {
								r.pos = len(r.data)
							}
						}
					}
					r.pos = fend
					if r.pos > len(r.data) {
						r.pos = len(r.data)
					}
				}
				switch trackType {
				case 1: // video
					if defaultDuration > 0 && videoFPS == 0 {
						videoFPS = 1e9 / float64(defaultDuration)
					}
				case 2: // audio
					info.HasAudio = true
				}
				r.pos = cend
				if r.pos > len(r.data) {
					r.pos = len(r.data)
				}
			}
		}
		r.pos = next
		if r.pos > len(r.data) {
			r.pos = len(r.data)
		}
	}
	if rawDuration > 0 {
		info.Duration = durPtr(rawDuration * float64(timecodeScale) / 1e9)
	}
	if videoFPS > 0 {
		info.FPS = math.Round(videoFPS*1000) / 1000
		if info.Duration != nil && *info.Duration > 0 {
			info.FrameCount = int(math.Round(*info.Duration * videoFPS))
		}
	}
}

// ProbeAndResolve probes a path resolved against a timeline directory.
func ProbeResolved(baseDir, src string) SourceInfo {
	path := ResolveSrc(baseDir, src)
	info := ProbeFile(path)
	if info.Path != "" {
		info.Path = path
	}
	return info
}

// SourceDuration returns the probed duration in seconds (0 when unknown).
func SourceDuration(info SourceInfo) float64 {
	if info.Duration == nil {
		return 0
	}
	return *info.Duration
}
