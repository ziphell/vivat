package onboard

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/pricing"
)

// VivatCatalog is the online model catalog returned by vivat-maas
// GET /api/catalog. Prices are in the catalog currency's micros (USD by default).
type VivatCatalog struct {
	Currency string
	Models   []VivatCatalogModel
}

type VivatCatalogModel struct {
	ID                       string                     `json:"id"`
	APIModelID               string                     `json:"apiModelId"`
	DisplayName              string                     `json:"displayName"`
	Capability               string                     `json:"capability"`
	SupportedProtocols       []string                   `json:"supportedProtocols"`
	PriceFixedMicros         int64                      `json:"priceFixedMicros"`
	PriceInPerMtokMicros     int64                      `json:"priceInPerMtokMicros"`
	PriceCachedPerMtokMicros int64                      `json:"priceCachedPerMtokMicros"`
	PriceOutPerMtokMicros    int64                      `json:"priceOutPerMtokMicros"`
	InputImagePriceMicros    int64                      `json:"inputImagePriceMicros"`
	FreeInputImages          int64                      `json:"freeInputImages"`
	Tiers                    []VivatCatalogTier         `json:"tiers"`
	EstimateTiers            []VivatCatalogEstimateTier `json:"estimateTiers"`
}

type VivatCatalogEstimateTier struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Selector        json.RawMessage `json:"selector"`
	Meter           string          `json:"meter"`
	Unit            string          `json:"unit"`
	UnitPriceMicros int64           `json:"unitPriceMicros"`
}

type VivatCatalogTier struct {
	ID                      string          `json:"id"`
	Name                    string          `json:"name"`
	Selector                json.RawMessage `json:"selector"`
	BillingUnit             string          `json:"billingUnit"`
	UnitPriceMicros         int64           `json:"unitPriceMicros"`
	InputPerMtokMicros      int64           `json:"inputPerMtokMicros"`
	CachedPerMtokMicros     int64           `json:"cachedPerMtokMicros"`
	OutputPerMtokMicros     int64           `json:"outputPerMtokMicros"`
	InputAudioPerMtokMicros int64           `json:"inputAudioPerMtokMicros"`
	CacheWritePerMtokMicros int64           `json:"cacheWritePerMtokMicros"`
	InputImagePriceMicros   int64           `json:"inputImagePriceMicros"`
	FreeInputImages         int64           `json:"freeInputImages"`
}

// FetchVivatCatalog requests the vivat-maas portal catalog. baseURL is the
// portal origin (e.g. https://vivat-ai.com), not the model API origin.
func FetchVivatCatalog(ctx context.Context, client *http.Client, baseURL string) (*VivatCatalog, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("缺少 vivat 门户地址")
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	endpoint := base + "/api/catalog"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent())
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法请求 vivat 在线目录 %s：%w", endpoint, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("获取 vivat 在线目录失败（HTTP %d）：%s", resp.StatusCode, apiErrorMessage(body, resp.Status))
	}
	var payload struct {
		Currency string              `json:"currency"`
		Models   []VivatCatalogModel `json:"models"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("解析 vivat 在线目录失败：%w", err)
	}
	currency := strings.ToUpper(strings.TrimSpace(payload.Currency))
	if currency == "" {
		currency = "USD"
	}
	if currency != "USD" && currency != "CNY" {
		return nil, fmt.Errorf("vivat 在线目录币种为 %s，仅支持 USD 或 CNY", currency)
	}
	if len(payload.Models) == 0 {
		return nil, fmt.Errorf("vivat 在线目录没有可用模型")
	}
	return &VivatCatalog{Currency: currency, Models: payload.Models}, nil
}

// Provider replaces the catalog provider's model list with the online catalog
// while keeping base URLs, key guide and provider metadata.
func (c *VivatCatalog) Provider(base Provider) Provider {
	infos := protocolInfos()
	out := base
	out.Models = make([]Model, 0, len(c.Models))
	for _, om := range c.Models {
		key := strings.TrimSpace(om.APIModelID)
		if key == "" {
			key = strings.TrimSpace(om.ID)
		}
		if key == "" {
			continue
		}
		capability := strings.ToLower(strings.TrimSpace(om.Capability))
		proto := vivatProtocolForModel(capability, om.SupportedProtocols, key)
		display := strings.TrimSpace(om.DisplayName)
		if display == "" {
			display = key
		}
		m := Model{Key: key, ProviderModelKey: key, DisplayName: display, Capability: capability, Protocol: proto}
		if proto == "" {
			m.Supported = false
			m.UnsupportedReason = "当前版本不支持该模型的协议（请升级 vivat CLI 或安装对应协议插件）"
		} else {
			m.Supported, m.UnsupportedReason = modelSupport(proto, capability, infos)
		}
		for _, cm := range vivatCompanionModels(capability, om.SupportedProtocols, key, display) {
			cm.Supported, cm.UnsupportedReason = modelSupport(cm.Protocol, cm.Capability, infos)
			if cm.Supported {
				m.Companions = append(m.Companions, cm)
			}
		}
		out.Models = append(out.Models, m)
	}
	return out
}

func hasProtocol(protocols []string, want string) bool {
	for _, p := range protocols {
		if strings.EqualFold(strings.TrimSpace(p), want) {
			return true
		}
	}
	return false
}

// vivatCompanionModels returns extra CLI provider protocols for the same
// gateway model (non-primary surfaces that share the model id and gateway key).
func vivatCompanionModels(capability string, protocols []string, modelKey, display string) []Model {
	companions := make([]Model, 0, 1)
	appendCompanion := func(proto, cap, label string) {
		companions = append(companions, Model{
			Key: modelKey, ProviderModelKey: modelKey, DisplayName: display + " " + label,
			Capability: cap, Protocol: proto,
		})
	}
	if capability == "audio" && strings.Contains(strings.ToLower(modelKey), "doubao-seed-audio-1-5") {
		appendCompanion("vivat-api-seed-audio-separate", "audio", "Separate")
	}
	return companions
}

func vivatProtocolForModel(capability string, protocols []string, modelKey string) string {
	has := func(want string) bool { return hasProtocol(protocols, want) }
	switch capability {
	case "text":
		if has("openai:chat-completions") || has("openai:responses") || has("anthropic:messages") || has("google:generate-content") {
			return "vivat-api-chat"
		}
		return ""
	case "image":
		if has("mediakit:image-enhance") {
			return "vivat-api-volcengine-mediakit-enhance-image"
		}
		if has("mediakit:image-remove-background") {
			return "vivat-api-volcengine-mediakit-remove-image-background"
		}
		if has("minimax:h3-image-v2") {
			return "vivat-api-minimax-image-v2"
		}
		if has("minimax:image-generations") || has("minimax:image-edits") {
			return "vivat-api-minimax-image"
		}
		if has("ark:image-generations") {
			return "vivat-api-ark-image"
		}
		if has("openai:image-generations") {
			return "vivat-api-image"
		}
		return ""
	case "video":
		if has("dashscope:video-synthesis") {
			if strings.Contains(strings.ToLower(modelKey), "happywan") {
				return "vivat-api-dashscope-happywan-video"
			}
			return "vivat-api-dashscope-wan3-video"
		}
		if has("minimax:video-generation") {
			return "vivat-api-minimax-video"
		}
		if has("seedance:generations") {
			return "vivat-api-seedance"
		}
		if has("kling:video-t2v") {
			return "vivat-api-kling-3-0-t2v"
		}
		if has("kling:video-i2v") {
			return "vivat-api-kling-3-0-i2v"
		}
		if has("kling:video-omni") {
			return "vivat-api-kling-3-0-omni"
		}
		return ""
	case "audio":
		if has("ark:tts-v3") {
			return "vivat-api-ark-tts-3-0"
		}
		if has("ark:audio-generations") {
			return "vivat-api-seed-audio-1-5"
		}
		return ""
	case "transcription":
		if has("volcengine:asr-tasks") || has("volcengine:asr-query") {
			return "vivat-api-volcengine-asr"
		}
		return ""
	default:
		return ""
	}
}

// InstallPricePack snapshots the online catalog prices into
// $VIVAT_HOME/prices/vivat-api.json. Later online price changes do not alter
// this snapshot until connect/refresh is run again.
func (c *VivatCatalog) InstallPricePack(home, sourceURL string, now time.Time) (string, error) {
	pack := c.pricePack(sourceURL, now)
	if len(pack.Entries) == 0 {
		return "", fmt.Errorf("vivat 在线目录没有可用价格")
	}
	if err := pricing.Validate(pack); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(pack, "", "  ")
	if err != nil {
		return "", err
	}
	_, path, err := pricing.Install(home, data)
	if err != nil {
		return "", err
	}
	return path, nil
}

func (c *VivatCatalog) pricePack(sourceURL string, now time.Time) *pricing.Pack {
	packCurrencyLabel := c.Currency
	if packCurrencyLabel == "" {
		packCurrencyLabel = "USD"
	}
	pack := &pricing.Pack{
		SchemaVersion: pricing.SchemaVersion,
		Name:          "vivat-api",
		Description:   fmt.Sprintf("vivat-api online catalog price snapshot (1 balance = 1 %s)", packCurrencyLabel),
		Publisher:     "vivat-maas",
		Source:        sourceURL,
		UpdatedAt:     now.UTC().Format(time.RFC3339),
		Currency:      c.Currency,
		Entries:       map[string]pricing.Entry{},
	}
	if pack.Currency == "" {
		pack.Currency = "USD"
	}
	for _, m := range c.Models {
		key := strings.TrimSpace(m.APIModelID)
		if key == "" {
			key = strings.TrimSpace(m.ID)
		}
		if key == "" {
			continue
		}
		capability := strings.ToLower(strings.TrimSpace(m.Capability))
		proto := vivatProtocolForModel(capability, m.SupportedProtocols, key)
		tiers := vivatModelTiers(capability, proto, m)
		if len(tiers) == 0 {
			continue
		}
		entry := pricing.Entry{Tiers: tiers, EstimateTiers: vivatModelEstimateTiers(capability, proto, m)}
		if proto != "" {
			k := proto + "/" + key
			if _, exists := pack.Entries[k]; !exists {
				pack.Entries[k] = entry
			}
		}
		if _, exists := pack.Entries[key]; !exists {
			pack.Entries[key] = entry
		}
	}
	return pack
}

func vivatModelTiers(capability, protocol string, m VivatCatalogModel) []pricing.Tier {
	var out []pricing.Tier
	for _, t := range m.Tiers {
		out = append(out, vivatTierToPricing(capability, protocol, t)...)
	}
	// vivat-maas falls back to the model base price when no tier matches.
	base := VivatCatalogTier{
		BillingUnit:           "request",
		UnitPriceMicros:       m.PriceFixedMicros,
		InputPerMtokMicros:    m.PriceInPerMtokMicros,
		CachedPerMtokMicros:   m.PriceCachedPerMtokMicros,
		OutputPerMtokMicros:   m.PriceOutPerMtokMicros,
		InputImagePriceMicros: m.InputImagePriceMicros,
		FreeInputImages:       m.FreeInputImages,
	}
	out = append(out, vivatTierToPricing(capability, protocol, base)...)
	return out
}

// vivatModelEstimateTiers builds a complete estimate formula set when the
// catalog carries explicit estimate tiers. Tiers without an explicit estimate
// formula fall back to their sale conversion so every selector stays covered.
func vivatModelEstimateTiers(capability, protocol string, m VivatCatalogModel) []pricing.Tier {
	if len(m.EstimateTiers) == 0 {
		return nil
	}
	byID := map[string]VivatCatalogEstimateTier{}
	for _, et := range m.EstimateTiers {
		if id := strings.TrimSpace(et.ID); id != "" {
			byID[id] = et
		}
	}
	var out []pricing.Tier
	used := map[string]bool{}
	for _, t := range m.Tiers {
		if et, ok := byID[strings.TrimSpace(t.ID)]; ok {
			if converted := vivatEstimateTierToPricing(et); len(converted) > 0 {
				out = append(out, converted...)
				used[et.ID] = true
				continue
			}
		}
		out = append(out, vivatTierToPricing(capability, protocol, t)...)
	}
	for _, et := range m.EstimateTiers {
		if used[et.ID] || et.ID == "" {
			continue
		}
		out = append(out, vivatEstimateTierToPricing(et)...)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func vivatEstimateTierToPricing(et VivatCatalogEstimateTier) []pricing.Tier {
	selectors, ok := expandVivatSelector(et.Selector)
	if !ok {
		return nil
	}
	meter := strings.TrimSpace(et.Meter)
	unit := strings.ToLower(strings.TrimSpace(et.Unit))
	if meter == "" || unit == "" || et.UnitPriceMicros <= 0 {
		return nil
	}
	amount := microsToUSD(et.UnitPriceMicros)
	base := pricing.Tier{Meter: meter, Unit: unit, UnitPrice: &amount}
	return withSelectors(base, selectors)
}

type vivatSelectorVariant struct {
	exact  map[string]string
	ranges map[string]pricing.IntRange
}

func withSelectors(base pricing.Tier, selectors []vivatSelectorVariant) []pricing.Tier {
	if len(selectors) == 0 {
		return []pricing.Tier{base}
	}
	out := make([]pricing.Tier, 0, len(selectors))
	for _, sel := range selectors {
		t := base
		t.Selector = sel.exact
		t.SelectorRange = sel.ranges
		out = append(out, t)
	}
	return out
}

func vivatTierToPricing(capability, protocol string, ot VivatCatalogTier) []pricing.Tier {
	selectors, ok := expandVivatSelector(ot.Selector)
	if !ok {
		return nil
	}
	unit := strings.ToLower(strings.TrimSpace(ot.BillingUnit))
	base := pricing.Tier{}
	hasPrice := false
	if ot.InputPerMtokMicros > 0 {
		v := microsToUSD(ot.InputPerMtokMicros)
		base.InputPerMillion = &v
		hasPrice = true
	}
	cachedMicros := ot.CachedPerMtokMicros
	if cachedMicros <= 0 && ot.InputPerMtokMicros > 0 {
		// vivat-maas bills cache hits at the input rate when no cached rate is set.
		cachedMicros = ot.InputPerMtokMicros
	}
	if cachedMicros > 0 {
		v := microsToUSD(cachedMicros)
		base.CachedPerMillion = &v
		hasPrice = true
	}
	if ot.OutputPerMtokMicros > 0 {
		v := microsToUSD(ot.OutputPerMtokMicros)
		base.OutputPerMillion = &v
		hasPrice = true
	}
	if ot.InputAudioPerMtokMicros > 0 {
		v := microsToUSD(ot.InputAudioPerMtokMicros)
		base.InputAudioPerMillion = &v
		hasPrice = true
	}
	if ot.CacheWritePerMtokMicros > 0 {
		v := microsToUSD(ot.CacheWritePerMtokMicros)
		base.CacheWritePerMillion = &v
		hasPrice = true
	}
	if ot.UnitPriceMicros > 0 {
		amount := microsToUSD(ot.UnitPriceMicros)
		switch unit {
		case "token":
			// token tiers only use token rates
		case "", "request":
			base.PerRequest = &amount
			hasPrice = true
		case "second":
			meter := "video_out_seconds"
			switch {
			case capability == "audio":
				meter = "audio_out_seconds"
			case capability == "transcription":
				// ASR tools (e.g. Volcengine ASR) bill input audio duration.
				meter = "audio_in_seconds"
			case capability == "video" && (protocol == "vivat-api-dashscope-wan3-video" || protocol == "vivat-api-dashscope-happywan-video"):
				// DashScope video (Wan / HappyWan) bills input reference video
				// seconds + output video seconds; maas uses usage.duration.
				meter = "video_total_seconds"
			}
			base.Meter = meter
			base.Unit = "per_second"
			base.UnitPrice = &amount
			hasPrice = true
		case "image":
			base.Meter = "images"
			base.Unit = "per_item"
			base.UnitPrice = &amount
			hasPrice = true
		case "char":
			base.Meter = "chars"
			base.Unit = "per_item"
			base.UnitPrice = &amount
			hasPrice = true
		case "ttschar":
			base.Meter = "tts_chars"
			base.Unit = "per_item"
			base.UnitPrice = &amount
			hasPrice = true
		case "kchar":
			perChar := amount / 1000
			base.Meter = "chars"
			base.Unit = "per_item"
			base.UnitPrice = &perChar
			hasPrice = true
		default:
			return nil
		}
	}
	if ot.InputImagePriceMicros > 0 {
		v := microsToUSD(ot.InputImagePriceMicros)
		base.InputImagePrice = &v
		hasPrice = true
	}
	if ot.FreeInputImages > 0 {
		base.FreeInputImages = ot.FreeInputImages
	}
	if !hasPrice {
		return nil
	}
	return withSelectors(base, selectors)
}

func microsToUSD(micros int64) float64 {
	return float64(micros) / 1_000_000
}

func expandVivatSelector(raw json.RawMessage) ([]vivatSelectorVariant, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, true
	}
	var obj map[string]any
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil {
		return nil, false
	}
	if len(obj) == 0 {
		return nil, true
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	variants := []vivatSelectorVariant{{}}
	for _, k := range keys {
		key := vivatSelectorKey(k)
		choices, ok := vivatSelectorChoices(key, obj[k])
		if !ok || len(choices) == 0 {
			return nil, false
		}
		next := make([]vivatSelectorVariant, 0, len(variants)*len(choices))
		for _, base := range variants {
			for _, choice := range choices {
				merged := vivatSelectorVariant{}
				if len(base.exact) > 0 || len(choice.exact) > 0 {
					merged.exact = make(map[string]string, len(base.exact)+len(choice.exact))
					for ek, ev := range base.exact {
						merged.exact[ek] = ev
					}
					for ek, ev := range choice.exact {
						merged.exact[ek] = ev
					}
				}
				if len(base.ranges) > 0 || len(choice.ranges) > 0 {
					merged.ranges = make(map[string]pricing.IntRange, len(base.ranges)+len(choice.ranges))
					for rk, rv := range base.ranges {
						merged.ranges[rk] = rv
					}
					for rk, rv := range choice.ranges {
						merged.ranges[rk] = rv
					}
				}
				next = append(next, merged)
			}
		}
		variants = next
	}
	return variants, true
}

func vivatSelectorKey(key string) string {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "duration", "seconds", "durationsec", "durationseconds", "videoseconds":
		return "videoSeconds"
	default:
		return key
	}
}

// vivatSelectorChoices converts one catalog selector condition into pricing
// variants. Exact values (string/number/bool/array/eq/in) become Selector
// entries; numeric gt/gte/lt/lte objects become SelectorRange entries.
func vivatSelectorChoices(key string, v any) ([]vivatSelectorVariant, bool) {
	if obj, ok := v.(map[string]any); ok {
		hasRange := false
		for op := range obj {
			switch strings.ToLower(strings.TrimSpace(op)) {
			case "gt", "gte", "lt", "lte":
				hasRange = true
			}
		}
		if hasRange {
			if len(obj) == 0 {
				return nil, false
			}
			var r pricing.IntRange
			for op, raw := range obj {
				n, ok := vivatSelectorInt64(raw)
				if !ok {
					return nil, false
				}
				v := n
				switch strings.ToLower(strings.TrimSpace(op)) {
				case "gt":
					r.Gt = &v
				case "gte":
					r.Gte = &v
				case "lt":
					r.Lt = &v
				case "lte":
					r.Lte = &v
				default:
					return nil, false
				}
			}
			return []vivatSelectorVariant{{ranges: map[string]pricing.IntRange{key: r}}}, true
		}
	}
	values, ok := vivatSelectorValues(v)
	if !ok || len(values) == 0 {
		return nil, false
	}
	out := make([]vivatSelectorVariant, 0, len(values))
	for _, val := range values {
		out = append(out, vivatSelectorVariant{exact: map[string]string{key: val}})
	}
	return out, true
}

func vivatSelectorInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i, true
		}
		if f, err := x.Float64(); err == nil {
			return int64(f), true
		}
	case float64:
		return int64(x), true
	case int64:
		return x, true
	case int:
		return int64(x), true
	case string:
		if i, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil {
			return i, true
		}
	}
	return 0, false
}

func vivatSelectorValues(v any) ([]string, bool) {
	switch x := v.(type) {
	case string:
		return []string{strings.ToLower(strings.TrimSpace(x))}, true
	case json.Number:
		return []string{x.String()}, true
	case float64:
		return []string{strconv.FormatFloat(x, 'f', -1, 64)}, true
	case bool:
		return []string{strconv.FormatBool(x)}, true
	case []any:
		seen := map[string]bool{}
		var out []string
		for _, item := range x {
			sub, ok := vivatSelectorValues(item)
			if !ok || len(sub) != 1 {
				return nil, false
			}
			if !seen[sub[0]] {
				seen[sub[0]] = true
				out = append(out, sub[0])
			}
		}
		return out, len(out) > 0
	case map[string]any:
		if eq, ok := x["eq"]; ok {
			sub, ok := vivatSelectorValues(eq)
			if !ok || len(sub) != 1 {
				return nil, false
			}
			return sub, true
		}
		if in, ok := x["in"]; ok {
			return vivatSelectorValues(in)
		}
		return nil, false
	default:
		return nil, false
	}
}
