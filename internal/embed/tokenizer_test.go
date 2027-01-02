package embed

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// TestBPETokenizerGolden compares the Go tokenizer with ids produced by
// HuggingFace tokenizers for the installed embeddinggemma tokenizer.
// Skipped unless the embedding model is installed under VIVAT_HOME.
func TestBPETokenizerGolden(t *testing.T) {
	tokPath := filepath.Join(os.Getenv("VIVAT_HOME"), "models", "embed", "embeddinggemma-2-q4", "tokenizer.json")
	if _, err := os.Stat(tokPath); err != nil {
		t.Skip("embedding model tokenizer not installed (set VIVAT_HOME):", err)
	}
	t0 := time.Now()
	tok, err := loadBPETokenizer(tokPath)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	t.Logf("tokenizer load: %s (vocab=%d merges=%d)", time.Since(t0), len(tok.vocab), len(tok.merges))

	raw, err := os.ReadFile(filepath.Join("testdata", "tokenizer_golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]struct {
		IDs []int32 `json:"ids"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	for text, want := range golden {
		got := tok.Encode(text)
		if !reflect.DeepEqual(got, want.IDs) {
			t.Errorf("Encode(%q)\n got  %v\n want %v", text, got, want.IDs)
		}
	}
}
