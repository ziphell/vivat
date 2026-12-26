package ocr

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLookupModelTierAliases(t *testing.T) {
	for _, alias := range []string{"small", "pp-ocrv6-small", "PP-OCRv6-SMALL"} {
		if spec, ok := LookupModel(alias); !ok || spec.ID != "pp-ocrv6-small" {
			t.Fatalf("LookupModel(%q) = %+v, %v", alias, spec, ok)
		}
	}
	for _, removed := range []string{"tiny", "pp-ocrv6-tiny", "nope"} {
		if _, ok := LookupModel(removed); ok {
			t.Fatalf("LookupModel(%q) should not resolve (only pp-ocrv6-small is registered)", removed)
		}
	}
}

func TestNormalizeOptions(t *testing.T) {
	opts, id, err := NormalizeOptions(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if id != DefaultModel || opts.Model != DefaultModel || opts.Mode != "subtitle" || opts.FPS != DefaultFPS ||
		opts.MaxFrames != DefaultMaxFrames || opts.MinScore != DefaultMinScore || opts.MinDuration != DefaultMinDuration ||
		opts.MaxEdge != DefaultMaxEdge || opts.Timeout <= 0 {
		t.Fatalf("defaults = %+v id=%s", opts, id)
	}
	if _, _, err := NormalizeOptions(Options{Mode: "weird"}); err == nil {
		t.Fatal("expected invalid mode error")
	}
	if _, _, err := NormalizeOptions(Options{FPS: 20}); err == nil {
		t.Fatal("expected fps error")
	}
	if _, _, err := NormalizeOptions(Options{From: 5, To: 3}); err == nil {
		t.Fatal("expected window error")
	}
	if _, _, err := NormalizeOptions(Options{Model: "nope"}); err == nil {
		t.Fatal("expected unknown model error")
	}
}

func TestFrameTextFiltersAndGroupsLines(t *testing.T) {
	items := []pageItem{
		{Text: "第二行", Score: 0.9, Box: []int{100, 200, 300, 240}},
		{Text: "First", Score: 0.95, Box: []int{50, 100, 150, 140}},
		{Text: "word", Score: 0.9, Box: []int{160, 104, 260, 140}},
		{Text: "low", Score: 0.2, Box: []int{10, 10, 50, 40}},
		{Text: "  ", Score: 0.99, Box: []int{10, 10, 50, 40}},
	}
	got := frameText(items, 0.5)
	want := "First word\n第二行"
	if got != want {
		t.Fatalf("frameText = %q, want %q", got, want)
	}
}

func TestBuildCuesMergesFramesAndDropsNoise(t *testing.T) {
	item := func(text string, score float64) []pageItem {
		return []pageItem{{Text: text, Score: score, Box: []int{10, 10, 100, 50}}}
	}
	frames := []pageFrameResult{
		{T: 0.0, Items: item("你好", 0.9)},
		{T: 0.25, Items: item("你好", 0.95)},
		{T: 0.5, Items: item("你好！", 0.9)},
		{T: 0.75, Items: nil},
		{T: 1.0, Items: item("噪", 0.45)}, // below default min score
		{T: 1.25, Items: item("一闪", 0.9)},
		{T: 1.5, Items: nil},
		{T: 1.75, Items: item("下一句", 0.9)},
		{T: 2.0, Items: item("下一句", 0.9)},
	}
	cues := buildCues(frames, 0.25, 2.5, 0.5, 0.4, false, 0)
	if len(cues) != 2 {
		t.Fatalf("cues = %+v, want 2", cues)
	}
	if cues[0].StartMs != 0 || cues[0].EndMs != 750 || cues[0].Text != "你好！" {
		t.Fatalf("cue0 = %+v", cues[0])
	}
	if cues[1].StartMs != 1750 || cues[1].EndMs != 2250 || cues[1].Text != "下一句" {
		t.Fatalf("cue1 = %+v", cues[1])
	}
}

func TestParseCharacterDict(t *testing.T) {
	yml := "PostProcess:\n  name: CTCLabelDecode\n  character_dict:\n  - '!'\n  - '''\n  - '#''x'\n  - A\n  - '🚩'\n  - ' '\nOther:\n  - ignored\n"
	got := parseCharacterDict([]byte(yml))
	want := []string{"!", "'", "#'x", "A", "🚩", " "}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("dict = %#v, want %#v", got, want)
	}
}

func TestExtractArchiveVerifiesAndWritesFiles(t *testing.T) {
	dir := t.TempDir()
	onnx := []byte("fake-onnx-bytes")
	yml := []byte("Global:\n  model_name: test\n")
	mkTarball := func(path string) {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		tw := tar.NewWriter(f)
		for name, data := range map[string][]byte{
			"folder/inference.onnx": onnx,
			"folder/inference.yml":  yml,
		} {
			if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data))}); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write(data); err != nil {
				t.Fatal(err)
			}
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
	}
	sum := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	arc := ArchiveSpec{
		Prefix: "det", ONNXSize: int64(len(onnx)), ONNXSHA: sum(onnx),
		YMLSize: int64(len(yml)), YMLSHA: sum(yml),
	}
	tarPath := filepath.Join(dir, "det.tar")
	mkTarball(tarPath)
	onnxPath := filepath.Join(dir, "det.onnx")
	ymlPath := filepath.Join(dir, "det.yml")
	if err := extractArchive(tarPath, arc, onnxPath, ymlPath); err != nil {
		t.Fatalf("extractArchive: %v", err)
	}
	got, _ := os.ReadFile(onnxPath)
	if !reflect.DeepEqual(got, onnx) {
		t.Fatalf("onnx mismatch: %q", got)
	}
	gotYML, _ := os.ReadFile(ymlPath)
	if !reflect.DeepEqual(gotYML, yml) {
		t.Fatalf("yml mismatch: %q", gotYML)
	}
	// A mismatched digest must fail and must not leave a valid-looking file behind.
	bad := arc
	bad.ONNXSHA = strings.Repeat("0", 64)
	if err := extractArchive(tarPath, bad, filepath.Join(dir, "bad.onnx"), filepath.Join(dir, "bad.yml")); err == nil {
		t.Fatal("expected sha mismatch error")
	}
}
