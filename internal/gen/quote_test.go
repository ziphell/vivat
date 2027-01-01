package gen

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func encodeQuoteDataURL(mimeType string, data []byte) string {
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// writeQuoteWAVBytes builds a silent 8 kHz mono 16-bit PCM WAV of the given
// length so the quote estimator can probe its duration.
func writeQuoteWAVBytes(seconds float64) []byte {
	const sampleRate = 8000
	n := int(seconds * sampleRate)
	var buf bytes.Buffer
	dataSize := uint32(n * 2)
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, dataSize)
	_ = binary.Write(&buf, binary.LittleEndian, make([]byte, n*2))
	return buf.Bytes()
}

func quoteMP4Box(typ string, payload []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, uint32(8+len(payload)))
	b.WriteString(typ)
	b.Write(payload)
	return b.Bytes()
}

// writeQuoteMP4Bytes builds a minimal video-only MP4 whose container headers
// report the given duration (mirrors internal/timeline's probe test fixture).
func writeQuoteMP4Bytes(t *testing.T, seconds float64) []byte {
	t.Helper()
	const timescale = 1000
	const videoTimescale = 90000
	mvhd := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhd[12:16], timescale)
	binary.BigEndian.PutUint32(mvhd[16:20], uint32(seconds*timescale))
	tkhd := make([]byte, 84)
	binary.BigEndian.PutUint32(tkhd[len(tkhd)-8:len(tkhd)-4], 1920<<16)
	binary.BigEndian.PutUint32(tkhd[len(tkhd)-4:], 1080<<16)
	mdhd := make([]byte, 20)
	binary.BigEndian.PutUint32(mdhd[12:16], videoTimescale)
	binary.BigEndian.PutUint32(mdhd[16:20], uint32(seconds*videoTimescale))
	hdlr := make([]byte, 24)
	copy(hdlr[8:12], "vide")
	stsdEntry := make([]byte, 96)
	copy(stsdEntry[4:8], "avc1")
	binary.BigEndian.PutUint16(stsdEntry[32:34], 1920)
	binary.BigEndian.PutUint16(stsdEntry[34:36], 1080)
	stsdPayload := make([]byte, 8)
	binary.BigEndian.PutUint32(stsdPayload[4:8], 1)
	stsdPayload = append(stsdPayload, stsdEntry...)
	samples := uint32(seconds * 30)
	sttsPayload := make([]byte, 16)
	binary.BigEndian.PutUint32(sttsPayload[4:8], 1)
	binary.BigEndian.PutUint32(sttsPayload[8:12], samples)
	binary.BigEndian.PutUint32(sttsPayload[12:16], 3000) // 30fps @90k
	var stbl bytes.Buffer
	stbl.Write(quoteMP4Box("stsd", stsdPayload))
	stbl.Write(quoteMP4Box("stts", sttsPayload))
	var minf bytes.Buffer
	minf.Write(quoteMP4Box("stbl", stbl.Bytes()))
	var mdia bytes.Buffer
	mdia.Write(quoteMP4Box("mdhd", mdhd))
	mdia.Write(quoteMP4Box("hdlr", hdlr))
	mdia.Write(quoteMP4Box("minf", minf.Bytes()))
	var trak bytes.Buffer
	trak.Write(quoteMP4Box("tkhd", tkhd))
	trak.Write(quoteMP4Box("mdia", mdia.Bytes()))
	var moov bytes.Buffer
	moov.Write(quoteMP4Box("mvhd", mvhd))
	moov.Write(quoteMP4Box("trak", trak.Bytes()))
	var file bytes.Buffer
	file.Write(quoteMP4Box("ftyp", []byte("isom\x00\x00\x02\x00isomiso2")))
	file.Write(quoteMP4Box("moov", moov.Bytes()))
	return file.Bytes()
}

func TestEstimateSpeechAndTokens(t *testing.T) {
	if got := estimateTextTokens("你好世界"); got != 4 {
		t.Fatalf("CJK tokens = %d, want 4", got)
	}
	if got := estimateTextTokens("hello world"); got != 3 { // 10 non-space chars / 4 → ceil 3
		t.Fatalf("latin tokens = %d, want 3", got)
	}
	if got := estimateSpeechSeconds("你好世界"); got != 1 {
		t.Fatalf("speech seconds = %v, want 1", got)
	}
	if got := estimateSpeechSeconds(strings.Repeat("你", 80)); got != 20 {
		t.Fatalf("speech seconds = %v, want 20", got)
	}
}

func installSeedAudioPack(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	if _, _, err := pricing.Install(home, []byte(seedAudioPricePack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
}

// genUSD is the default base-currency table (base USD, built-in 1 USD = 7.2 CNY).
func genUSD() pricing.Rates { return pricing.BuildRates("USD", nil) }

func TestComputeQuoteTextOnlyEstimated(t *testing.T) {
	installSeedAudioPack(t)
	adapter, err := LoadAdapter("volcengine-ark-audio", protocol.CapabilityAudio)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	req := Request{Capability: protocol.CapabilityAudio, ProviderID: "ark-main", Model: "doubao-seed-audio-1-5-261128", Prompt: "你好世界"}
	q := computeQuote(req, adapter, time.Now())
	if q == nil || q.Status != pricing.QuoteEstimated || q.Mode != "t2a" || q.Tier != 1 {
		t.Fatalf("quote = %+v", q)
	}
	// 4 个汉字 → 1.0 秒音频；1 元/分钟 → 1/60 元 → 16667 microcredits（向上取整）
	if q.Microcredits != 16667 {
		t.Fatalf("quote cost = %d (%s), want 16667", q.Microcredits, pricing.FormatYuan(q.Microcredits))
	}
	// 报价保留原生币种，并附带 USD 锚点与主币种折算：16667 / 7.2 ≈ 2315 microcredits
	if q.Currency != "CNY" || q.USDMicrocredits != 2315 || q.USDCost != "0.002315" ||
		q.BaseCurrency != "USD" || q.BaseMicrocredits != 2315 || q.BaseCost != "0.002315" {
		t.Fatalf("quote equivalents = %+v", q)
	}
	if len(q.Components) != 1 || q.Components[0].Basis != "estimated" || q.Components[0].Meter != "audio_out_seconds" {
		t.Fatalf("components = %+v", q.Components)
	}
	// --max-cost 以基准币种 USD 计：$0.003 通过，$0.002 拒绝。
	if err := checkBudget(q, 3000, "", genUSD()); err != nil {
		t.Fatalf("budget within limit: %v", err)
	}
	if err := checkBudget(q, 2000, "", genUSD()); err == nil {
		t.Fatal("budget over limit should be rejected")
	}
	if err := checkBudget(q, 2000, "", pricing.BuildRates("CNY", nil)); err == nil {
		t.Fatal("CNY base budget below the quote should be rejected")
	}
}

func TestComputeQuoteVideoRefEstimatedFromProbe(t *testing.T) {
	installSeedAudioPack(t)
	adapter, err := LoadAdapter("volcengine-ark-audio", protocol.CapabilityAudio)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	video := writeQuoteMP4Bytes(t, 5)
	req := Request{
		Capability: protocol.CapabilityAudio, ProviderID: "ark-main", Model: "doubao-seed-audio-1-5-261128",
		Prompt: "给视频配乐",
		Videos: []protocol.MediaReference{{Kind: "video", DataURL: encodeQuoteDataURL("video/mp4", video)}},
	}
	q := computeQuote(req, adapter, time.Now())
	if q == nil || q.Status != pricing.QuoteEstimated || q.Mode != "video_ref" {
		t.Fatalf("quote = %+v", q)
	}
	// 6 元/分钟 × 5 秒 = 0.5 元 = 500000 microcredits
	if q.Microcredits != 500000 || q.HighMicrocredits != 500000 {
		t.Fatalf("quote cost = %d..%d, want 500000", q.LowMicrocredits, q.HighMicrocredits)
	}
	// Input video duration only predicts output audio duration; it must not
	// produce an exact locked quote.
	if len(q.Components) != 1 || q.Components[0].Basis != "estimated" {
		t.Fatalf("components = %+v", q.Components)
	}
}

func TestInputDerivedUsageIncludesVideoInputImages(t *testing.T) {
	req := Request{
		Capability: protocol.CapabilityVideo,
		Images: []protocol.MediaReference{
			{URL: "https://cdn.example/1.png"},
			{URL: "https://cdn.example/2.png"},
			{URL: "https://cdn.example/3.png"},
		},
	}
	u := inputDerivedUsage(req)
	if u.InputImages != 3 {
		t.Fatalf("InputImages = %d, want 3", u.InputImages)
	}
}

func TestComputeQuoteSeparateFromWAV(t *testing.T) {
	installSeedAudioPack(t)
	adapter, err := LoadAdapter("volcengine-ark-audio-separate", protocol.CapabilityAudio)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	wav := writeQuoteWAVBytes(2)
	req := Request{
		Capability: protocol.CapabilityAudio, ProviderID: "ark-main", Model: "doubao-seed-audio-1-5-261128",
		Prompt: "分成两条人声",
		Audios: []protocol.MediaReference{{Kind: "audio", DataURL: encodeQuoteDataURL("audio/wav", wav)}},
	}
	q := computeQuote(req, adapter, time.Now())
	if q == nil || q.Mode != "separate" || q.Status != pricing.QuoteEstimated {
		t.Fatalf("quote = %+v", q)
	}
	// 中央估算 1 轨 × 2 秒 × 0.35 元/分钟 = 0.011666… 元 → 11667 microcredits
	if q.Microcredits != 11667 || q.LowMicrocredits != 11667 {
		t.Fatalf("central cost = %d (%s), want 11667", q.Microcredits, pricing.FormatYuan(q.Microcredits))
	}
	// 上界 6 轨 × 2 秒 = 0.07 元 → 70000 microcredits
	if q.HighMicrocredits != 70000 {
		t.Fatalf("high bound = %d, want 70000", q.HighMicrocredits)
	}
	// 闸门按上界比较（上限以基准币种 USD 计：上界 70000 CNY / 7.2 ≈ 9722 microcredits）
	if err := checkBudget(q, 5000, "", genUSD()); err == nil {
		t.Fatal("budget below the high bound should be rejected")
	}
	if err := checkBudget(q, 10000, "", genUSD()); err != nil {
		t.Fatalf("budget above the high bound: %v", err)
	}
}

func TestComputeQuoteTextMissingOutput(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	pack := `{"schemaVersion":1,"name":"llm","entries":{"ds/deepseek-chat":{"tiers":[{"inputPerMillion":1.0,"outputPerMillion":2.0}],"estimateTiers":[{"inputPerMillion":1.0,"outputPerMillion":2.0}]}}}`
	if _, _, err := pricing.Install(home, []byte(pack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("deepseek-chat", protocol.CapabilityText)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	req := Request{Capability: protocol.CapabilityText, ProviderID: "ds", Model: "deepseek-chat", Prompt: "hi"}

	// No max-token limit → output tokens cannot be predicted → partial quote.
	q := computeQuote(req, adapter, time.Now())
	if q == nil || q.Status != pricing.QuotePartial {
		t.Fatalf("quote = %+v", q)
	}
	if len(q.Missing) != 1 || q.Missing[0] != "outputPerMillion" {
		t.Fatalf("missing = %v", q.Missing)
	}
	if err := checkBudget(q, 1000000, "", genUSD()); err == nil {
		t.Fatal("partial quote should not pass --max-cost")
	}

	// With a max-token hint the quote is estimated but complete.
	req.Extra = map[string]any{"maxTokens": float64(1000)}
	q = computeQuote(req, adapter, time.Now())
	if q == nil || q.Status != pricing.QuoteEstimated {
		t.Fatalf("quote with maxTokens = %+v", q)
	}
	// 1 token × 1/M + 1000 tokens × 2/M = 0.002001 元 → 2001 microcredits
	if q.Microcredits != 2001 {
		t.Fatalf("cost = %d, want 2001", q.Microcredits)
	}
}

func TestCheckBudgetRejectsNilAndUnknown(t *testing.T) {
	rates := genUSD()
	if err := checkBudget(nil, 1000, "", rates); err == nil {
		t.Fatal("nil quote should be rejected")
	}
	if err := checkBudget(&pricing.QuoteResult{Status: pricing.QuoteUnknown}, 1000, "", rates); err == nil {
		t.Fatal("unknown quote should be rejected")
	}
	if err := checkBudget(&pricing.QuoteResult{Status: pricing.QuoteExact, Microcredits: 500}, 0, "", rates); err != nil {
		t.Fatalf("zero limit disables the gate: %v", err)
	}
	// A currency with no exchange rate fails closed instead of assuming parity.
	eur := &pricing.QuoteResult{Status: pricing.QuoteExact, Currency: "EUR", Microcredits: 100}
	if err := checkBudget(eur, 1_000_000, "", rates); err == nil || !strings.Contains(err.Error(), "no exchange rate") {
		t.Fatalf("missing rate error = %v", err)
	}
	if err := checkBudget(eur, 1_000_000, "CNY", rates); err == nil || !strings.Contains(err.Error(), "no exchange rate for EUR") {
		t.Fatalf("missing EUR rate for CNY limit = %v", err)
	}
	// An explicit --max-cost-currency converts the quote (through base) into it.
	quoteCNY := &pricing.QuoteResult{Status: pricing.QuoteExact, Currency: "CNY", Microcredits: 7_200_000}
	if err := checkBudget(quoteCNY, 1_000_000, "USD", rates); err != nil {
		t.Fatalf("CNY quote vs USD limit: %v", err)
	}
	if err := checkBudget(quoteCNY, 999_999, "USD", rates); err == nil {
		t.Fatal("USD limit below the CNY quote should be rejected")
	}
	if err := checkBudget(quoteCNY, 7_200_000, "CNY", rates); err != nil {
		t.Fatalf("CNY quote vs CNY limit: %v", err)
	}
	if err := checkBudget(quoteCNY, 7_199_999, "CNY", rates); err == nil {
		t.Fatal("CNY limit below the CNY quote should be rejected")
	}
	if err := checkBudget(quoteCNY, 1_000_000, "EUR", rates); err == nil || !strings.Contains(err.Error(), "no exchange rate for EUR") {
		t.Fatalf("missing target EUR rate = %v", err)
	}
	// User overrides change the conversion.
	q := &pricing.QuoteResult{Status: pricing.QuoteExact, Currency: "CNY", Microcredits: 70_000, HighMicrocredits: 70_000}
	// 70000 CNY / 7.0 = 10000 USD microcredits
	if err := checkBudget(q, 10_000, "", pricing.BuildRates("USD", map[string]float64{"CNY": 7.0})); err != nil {
		t.Fatalf("override rate budget: %v", err)
	}
	if err := checkBudget(q, 9_999, "", pricing.BuildRates("USD", map[string]float64{"CNY": 7.0})); err == nil {
		t.Fatal("override rate budget below the quote should be rejected")
	}
}
