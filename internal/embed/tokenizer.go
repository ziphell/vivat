package embed

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// bpeTokenizer is the local embedding model's tokenizer, read from the
// model's tokenizer.json: normalizer Replace " " → "▁", BPE with byte fallback
// (Gemma-style), added special tokens matched on the raw text, and the
// TemplateProcessing wrapper <bos> … <eos>.
//
// It reproduces HuggingFace tokenizers' output for the installed
// embeddinggemma tokenizer (verified against golden ids in tokenizer_test.go).
type bpeTokenizer struct {
	vocab        map[string]int32
	merges       map[[2]string]int32
	added        []bpeAddedToken // longest content first
	byteTokens   [256]int32
	bosID        int32
	eosID        int32
	unkID        int32
	byteFallback bool
	maxSeq       int
}

type bpeAddedToken struct {
	id      int32
	content string
}

type tokenizerMerge struct{ a, b string }

func (m *tokenizerMerge) UnmarshalJSON(data []byte) error {
	// tokenizers 0.20+ writes ["a","b"]; older files write "a b".
	if len(data) > 0 && data[0] == '[' {
		var pair [2]string
		if err := json.Unmarshal(data, &pair); err != nil {
			return err
		}
		m.a, m.b = pair[0], pair[1]
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	a, b, ok := strings.Cut(s, " ")
	if !ok {
		return fmt.Errorf("merge %q has no space", s)
	}
	m.a, m.b = a, b
	return nil
}

type tokenizerFile struct {
	AddedTokens []struct {
		ID      int32  `json:"id"`
		Content string `json:"content"`
	} `json:"added_tokens"`
	Normalizer struct {
		Type    string `json:"type"`
		Pattern struct {
			String string `json:"String"`
		} `json:"pattern"`
		Content string `json:"content"`
	} `json:"normalizer"`
	PostProcessor struct {
		Type string `json:"type"`
	} `json:"post_processor"`
	Model struct {
		Type         string           `json:"type"`
		Vocab        map[string]int32 `json:"vocab"`
		Merges       []tokenizerMerge `json:"merges"`
		ByteFallback bool             `json:"byte_fallback"`
	} `json:"model"`
}

// loadBPETokenizer reads and compiles tokenizer.json.
func loadBPETokenizer(path string) (*bpeTokenizer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var tf tokenizerFile
	if err := json.Unmarshal(data, &tf); err != nil {
		return nil, fmt.Errorf("tokenizer.json: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(tf.Model.Type), "BPE") {
		return nil, fmt.Errorf("tokenizer.json: unsupported model type %q", tf.Model.Type)
	}
	if tf.Normalizer.Type != "Replace" || tf.Normalizer.Pattern.String != " " || tf.Normalizer.Content == "" {
		return nil, fmt.Errorf("tokenizer.json: unsupported normalizer (%q %q → %q)", tf.Normalizer.Type, tf.Normalizer.Pattern.String, tf.Normalizer.Content)
	}
	t := &bpeTokenizer{
		vocab:        tf.Model.Vocab,
		merges:       make(map[[2]string]int32, len(tf.Model.Merges)),
		byteFallback: tf.Model.ByteFallback,
		bosID:        2,
		eosID:        1,
		unkID:        3,
		maxSeq:       8192,
	}
	for i, m := range tf.Model.Merges {
		pair := [2]string{m.a, m.b}
		if _, exists := t.merges[pair]; !exists {
			t.merges[pair] = int32(i)
		}
	}
	if id, ok := t.vocab["<bos>"]; ok {
		t.bosID = id
	}
	if id, ok := t.vocab["<eos>"]; ok {
		t.eosID = id
	}
	if id, ok := t.vocab["<unk>"]; ok {
		t.unkID = id
	}
	for b := 0; b < 256; b++ {
		id, ok := t.vocab[fmt.Sprintf("<0x%02X>", b)]
		if !ok {
			return nil, fmt.Errorf("tokenizer.json: byte fallback token <0x%02X> missing from vocab", b)
		}
		t.byteTokens[b] = id
	}
	for _, a := range tf.AddedTokens {
		if a.Content == "" {
			continue
		}
		t.added = append(t.added, bpeAddedToken{id: a.ID, content: a.Content})
	}
	sort.SliceStable(t.added, func(i, j int) bool { return len(t.added[i].content) > len(t.added[j].content) })
	return t, nil
}

// Encode returns token ids for one text with the model wrapper tokens
// (<bos> … <eos>), matching tokenizers' encode() output.
func (t *bpeTokenizer) Encode(text string) []int32 {
	ids := make([]int32, 0, 24)
	ids = append(ids, t.bosID)
	// Added (special) tokens are matched on the raw text, leftmost-longest;
	// the text between them goes through normalization + BPE.
	rest := text
	for len(rest) > 0 {
		pos, tok := t.findAdded(rest)
		if pos < 0 {
			ids = append(ids, t.encodeSegment(rest)...)
			break
		}
		if pos > 0 {
			ids = append(ids, t.encodeSegment(rest[:pos])...)
		}
		ids = append(ids, tok.id)
		rest = rest[pos+len(tok.content):]
	}
	ids = append(ids, t.eosID)
	if len(ids) > t.maxSeq {
		ids = ids[:t.maxSeq]
		ids[len(ids)-1] = t.eosID
	}
	return ids
}

func (t *bpeTokenizer) findAdded(s string) (int, bpeAddedToken) {
	bestPos := -1
	var best bpeAddedToken
	for _, a := range t.added {
		i := strings.Index(s, a.content)
		if i < 0 {
			continue
		}
		if bestPos < 0 || i < bestPos || (i == bestPos && len(a.content) > len(best.content)) {
			bestPos, best = i, a
		}
	}
	return bestPos, best
}

// encodeSegment normalizes (space → ▁) and runs BPE with byte fallback.
func (t *bpeTokenizer) encodeSegment(s string) []int32 {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, " ", "▁")
	type symbol struct {
		text string
	}
	// Initial symbols are Unicode scalar values (SentencePiece style: the
	// metaspace was introduced by the normalizer above).
	syms := make([]string, 0, len(s))
	for _, r := range s {
		syms = append(syms, string(r))
	}
	for len(syms) > 1 {
		bestRank := int32(-1)
		bestIdx := -1
		for i := 0; i+1 < len(syms); i++ {
			if r, ok := t.merges[[2]string{syms[i], syms[i+1]}]; ok {
				if bestRank < 0 || r < bestRank {
					bestRank, bestIdx = r, i
				}
			}
		}
		if bestIdx < 0 {
			break
		}
		left, right := syms[bestIdx], syms[bestIdx+1]
		merged := make([]string, 0, len(syms))
		for i := 0; i < len(syms); i++ {
			if i+1 < len(syms) && syms[i] == left && syms[i+1] == right {
				merged = append(merged, left+right)
				i++
				continue
			}
			merged = append(merged, syms[i])
		}
		syms = merged
	}
	out := make([]int32, 0, len(syms))
	for _, sym := range syms {
		if id, ok := t.vocab[sym]; ok {
			out = append(out, id)
			continue
		}
		if t.byteFallback {
			for _, b := range []byte(sym) {
				out = append(out, t.byteTokens[b])
			}
			continue
		}
		out = append(out, t.unkID)
	}
	return out
}

// padBatch encodes texts and right-pads them with pad id 0 / attention mask 0
// (matching the tokenizer's padding_side=right), like the browser page does
// for batches.
func (t *bpeTokenizer) padBatch(texts []string) (ids [][]int64, mask [][]int64) {
	encoded := make([][]int32, len(texts))
	maxLen := 0
	for i, s := range texts {
		encoded[i] = t.Encode(s)
		if len(encoded[i]) > maxLen {
			maxLen = len(encoded[i])
		}
	}
	ids = make([][]int64, len(texts))
	mask = make([][]int64, len(texts))
	for i := range texts {
		ids[i] = make([]int64, maxLen)
		mask[i] = make([]int64, maxLen)
		for j, id := range encoded[i] {
			ids[i][j] = int64(id)
			mask[i][j] = 1
		}
	}
	return ids, mask
}
