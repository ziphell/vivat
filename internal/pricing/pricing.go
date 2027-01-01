// Package pricing implements vivat's local cost model: user-installable price
// packs ($VIVAT_HOME/prices/*.json), raw-usage normalization and per-job cost
// calculation. It is a local audit record — not an account ledger.
//
// A price pack is plain data keyed by "<provider>/<model>" (the provider is
// either the user's provider id, the protocol id, or just the model id, tried
// in that order). Each entry holds ordered tiers; the first matching tier
// prices the job:
//
//   - match.mode  — task mode resolved by the protocol manifest (e.g. Seed
//     Audio: t2a / ta2a / ti2a / video_ref); "*" matches any mode, omitted
//     matches any.
//   - when.inputTokens — input-token range (total input incl. cache hits) for
//     whole-request tier selection (e.g. Doubao/DeepSeek context-length tiers).
//   - when.time — wall-clock window (peak / off-peak pricing).
//
// A tier prices tokens (input, audio input, cache hits split by modality,
// cache writes, output; 元 per million tokens), a unit-priced meter
// (audio_out_seconds, audio_in_seconds, video_in_seconds, video_out_seconds,
// track_seconds, images, chars; per_minute / per_second / per_item), and/or a
// flat per-request amount. All components are additive.
package pricing

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
)

const (
	// SchemaVersion is the price pack schema version accepted by this build.
	SchemaVersion = 1
	// MicrocreditsPerYuan is the fixed conversion: 1 元 = 1,000,000 microcredits.
	MicrocreditsPerYuan = 1_000_000
	// DefaultTimeZone is the fallback wall-clock zone for when.time windows.
	DefaultTimeZone = "Asia/Shanghai"
)

// Task modes. Result.Status values.
const (
	StatusComputed = "computed"
	StatusPartial  = "partial"
	StatusUnpriced = "unpriced"
)

// Pack is one price pack file ($VIVAT_HOME/prices/<name>.json).
type Pack struct {
	SchemaVersion int              `json:"schemaVersion"`
	Name          string           `json:"name"`
	Description   string           `json:"description,omitempty"`
	Publisher     string           `json:"publisher,omitempty"`
	Source        string           `json:"source,omitempty"`
	UpdatedAt     string           `json:"updatedAt,omitempty"`
	Currency      string           `json:"currency,omitempty"`
	Entries       map[string]Entry `json:"entries"`
}

// Entry is the pricing for one "<provider>/<model>", "<protocol>/<model>" or
// "<model>" key. Tiers are tried in order; the first match wins.
type Entry struct {
	Tiers []Tier `json:"tiers"`
	// EstimateTiers is an optional separate formula set used only for pre-run
	// quotes/estimates; when present it replaces Tiers for Quote while job cost
	// still settles with Tiers against provider usage.
	EstimateTiers []Tier `json:"estimateTiers,omitempty"`
}

// ModeList accepts either a single string or an array of strings in JSON.
type ModeList []string

// UnmarshalJSON allows "mode": "t2a" as well as "mode": ["t2a", "ta2a"].
func (m *ModeList) UnmarshalJSON(data []byte) error {
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		*m = ModeList{one}
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return fmt.Errorf("mode must be a string or an array of strings")
	}
	*m = ModeList(list)
	return nil
}

// Match selects a tier by task mode.
type Match struct {
	Mode ModeList `json:"mode,omitempty"`
}

// When selects a tier by usage or wall-clock time.
type When struct {
	InputTokens *IntRange   `json:"inputTokens,omitempty"`
	Time        *TimeWindow `json:"time,omitempty"`
}

// IntRange is a token-count range. Bounds are optional; gt/lt are exclusive,
// gte/lte inclusive.
type IntRange struct {
	Gt  *int64 `json:"gt,omitempty"`
	Gte *int64 `json:"gte,omitempty"`
	Lt  *int64 `json:"lt,omitempty"`
	Lte *int64 `json:"lte,omitempty"`
}

// TimeWindow is a daily wall-clock window [Start, End). Start > End wraps past
// midnight. TZ accepts an IANA name, "UTC", "Local" or a fixed offset like
// "+08:00"; empty means Asia/Shanghai (+08:00).
type TimeWindow struct {
	Start string `json:"start"`
	End   string `json:"end"`
	TZ    string `json:"tz,omitempty"`
}

// Tier is one price tier. All monetary values are in the effective currency:
// the tier's own Currency when set, otherwise the pack currency.
type Tier struct {
	// Currency optionally overrides the pack currency for this tier, so
	// estimateTiers and tiers (cost/settlement) can use different currencies.
	Currency string `json:"currency,omitempty"`
	Match    *Match `json:"match,omitempty"`
	When     *When  `json:"when,omitempty"`
	// Selector matches request-derived facts (vquality, videoSeconds, mode, …)
	// by exact (case-insensitive) value; "*" matches any value.
	Selector map[string]string `json:"selector,omitempty"`
	// SelectorRange matches numeric request-derived facts (image_pixels, …)
	// against gt/gte/lt/lte bounds.
	SelectorRange map[string]IntRange `json:"selectorRange,omitempty"`

	// Token rates, 元 per million tokens. nil = not declared for this tier.
	InputPerMillion       *float64 `json:"inputPerMillion,omitempty"`
	InputAudioPerMillion  *float64 `json:"inputAudioPerMillion,omitempty"`
	CachedPerMillion      *float64 `json:"cachedPerMillion,omitempty"`
	CachedAudioPerMillion *float64 `json:"cachedAudioPerMillion,omitempty"`
	CacheWritePerMillion  *float64 `json:"cacheWritePerMillion,omitempty"`
	OutputPerMillion      *float64 `json:"outputPerMillion,omitempty"`

	// Unit-priced meter (audio seconds, track seconds, images, chars).
	Meter     string   `json:"meter,omitempty"`
	Unit      string   `json:"unit,omitempty"` // per_minute | per_second | per_item
	UnitPrice *float64 `json:"unitPrice,omitempty"`

	// InputImagePrice is 元 per billable input reference image (e.g. Seedream
	// 5.5 input images). FreeInputImages exempts the first N input images.
	InputImagePrice *float64 `json:"inputImagePrice,omitempty"`
	FreeInputImages int64    `json:"freeInputImages,omitempty"`

	// PerRequest is a flat 元 per request (e.g. per-image flat pricing).
	PerRequest *float64 `json:"perRequest,omitempty"`
}

// Result is the outcome of pricing one job against the installed packs.
type Result struct {
	Status         string   `json:"status"`
	Currency       string   `json:"currency,omitempty"`
	Microcredits   int64    `json:"microcredits,omitempty"`
	Mode           string   `json:"mode,omitempty"`
	Tier           int      `json:"tier,omitempty"` // 1-based matched tier; 0 = none
	Key            string   `json:"key,omitempty"`
	Pack           string   `json:"pack,omitempty"`
	PriceUpdatedAt string   `json:"priceUpdatedAt,omitempty"`
	Missing        []string `json:"missing,omitempty"`
}

// Component is one priced line of a tier breakdown (quote output).
// Qty is in the meter's own units: tokens for per_million lines, seconds for
// per_minute / per_second lines, item count for per_item, 1 for per_request.
type Component struct {
	Meter string  `json:"meter"`
	Qty   float64 `json:"qty"`
	Unit  string  `json:"unit"` // per_million | per_minute | per_second | per_item | per_request
	Rate  float64 `json:"rate,omitempty"`
	Cost  int64   `json:"costMicrocredits,omitempty"`
	Basis string  `json:"basis,omitempty"` // input | estimated (quotes only)
}

// ParseAndValidate decodes a price pack with unknown fields rejected and
// validates it.
func ParseAndValidate(data []byte) (*Pack, error) {
	var pack Pack
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&pack); err != nil {
		return nil, fmt.Errorf("parse price pack: %w", err)
	}
	if err := Validate(&pack); err != nil {
		return nil, err
	}
	return &pack, nil
}

// Validate checks a pack and fills defaults (currency).
func Validate(pack *Pack) error {
	if pack == nil {
		return fmt.Errorf("empty price pack")
	}
	if pack.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported schemaVersion %d (want %d)", pack.SchemaVersion, SchemaVersion)
	}
	pack.Name = strings.TrimSpace(pack.Name)
	if pack.Name == "" {
		return fmt.Errorf("pack requires a name")
	}
	pack.Currency = strings.ToUpper(strings.TrimSpace(pack.Currency))
	if pack.Currency == "" {
		pack.Currency = "CNY"
	}
	if len(pack.Entries) == 0 {
		return fmt.Errorf("pack %q has no entries", pack.Name)
	}
	for key, entry := range pack.Entries {
		if strings.TrimSpace(key) == "" || strings.TrimSpace(key) != key {
			return fmt.Errorf("entry key %q is invalid", key)
		}
		if len(entry.Tiers) == 0 && len(entry.EstimateTiers) == 0 {
			return fmt.Errorf("entry %q has no tiers", key)
		}
		for i := range entry.Tiers {
			if err := validateTier(&entry.Tiers[i]); err != nil {
				return fmt.Errorf("entry %q tier %d: %w", key, i+1, err)
			}
		}
		for i := range entry.EstimateTiers {
			if err := validateTier(&entry.EstimateTiers[i]); err != nil {
				return fmt.Errorf("entry %q estimateTier %d: %w", key, i+1, err)
			}
		}
	}
	return nil
}

var meterUnits = map[string][]string{
	"audio_out_seconds":   {"per_minute", "per_second"},
	"audio_in_seconds":    {"per_minute", "per_second"},
	"video_in_seconds":    {"per_minute", "per_second"},
	"video_out_seconds":   {"per_minute", "per_second"},
	"video_total_seconds": {"per_minute", "per_second"},
	"track_seconds":       {"per_minute", "per_second"},
	"images":              {"per_item"},
	"chars":               {"per_item"},
	"tts_chars":           {"per_item"},
}

func validateTier(t *Tier) error {
	if t.Currency != "" {
		c := strings.ToUpper(strings.TrimSpace(t.Currency))
		if !ValidCurrencyCode(c) {
			return fmt.Errorf("currency %q is invalid", t.Currency)
		}
		t.Currency = c
	}
	rates := []struct {
		name  string
		value *float64
	}{
		{"inputPerMillion", t.InputPerMillion},
		{"inputAudioPerMillion", t.InputAudioPerMillion},
		{"cachedPerMillion", t.CachedPerMillion},
		{"cachedAudioPerMillion", t.CachedAudioPerMillion},
		{"cacheWritePerMillion", t.CacheWritePerMillion},
		{"outputPerMillion", t.OutputPerMillion},
		{"unitPrice", t.UnitPrice},
		{"inputImagePrice", t.InputImagePrice},
		{"perRequest", t.PerRequest},
	}
	if t.FreeInputImages < 0 {
		return fmt.Errorf("freeInputImages must be >= 0")
	}
	hasPrice := false
	for _, r := range rates {
		if r.value == nil {
			continue
		}
		hasPrice = true
		if math.IsNaN(*r.value) || math.IsInf(*r.value, 0) || *r.value < 0 {
			return fmt.Errorf("%s must be a non-negative number", r.name)
		}
	}
	if !hasPrice {
		return fmt.Errorf("tier has no price fields")
	}
	if t.UnitPrice != nil {
		units, ok := meterUnits[t.Meter]
		if !ok {
			return fmt.Errorf("unitPrice requires meter (one of audio_out_seconds, audio_in_seconds, video_in_seconds, video_out_seconds, track_seconds, images, chars, tts_chars)")
		}
		validUnit := false
		for _, u := range units {
			if t.Unit == u {
				validUnit = true
				break
			}
		}
		if !validUnit {
			return fmt.Errorf("meter %q requires unit %s", t.Meter, strings.Join(units, " or "))
		}
	} else if t.Meter != "" || t.Unit != "" {
		return fmt.Errorf("meter/unit require unitPrice")
	}
	if t.Match != nil {
		for _, m := range t.Match.Mode {
			if strings.TrimSpace(m) == "" {
				return fmt.Errorf("match.mode contains an empty mode")
			}
		}
	}
	if t.When != nil {
		if t.When.InputTokens != nil {
			if err := t.When.InputTokens.validate(); err != nil {
				return err
			}
		}
		if t.When.Time != nil {
			if err := t.When.Time.validate(); err != nil {
				return err
			}
		}
	}
	for k, v := range t.Selector {
		if strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
			return fmt.Errorf("selector contains an empty key or value")
		}
	}
	for k, r := range t.SelectorRange {
		if strings.TrimSpace(k) == "" {
			return fmt.Errorf("selectorRange contains an empty key")
		}
		if r.Gt == nil && r.Gte == nil && r.Lt == nil && r.Lte == nil {
			return fmt.Errorf("selectorRange.%s has no bounds", k)
		}
		if err := r.validate(); err != nil {
			return fmt.Errorf("selectorRange.%s: %w", k, err)
		}
	}
	return nil
}

func (r *IntRange) validate() error {
	for _, bound := range []struct {
		name  string
		value *int64
	}{{"gt", r.Gt}, {"gte", r.Gte}, {"lt", r.Lt}, {"lte", r.Lte}} {
		if bound.value != nil && *bound.value < 0 {
			return fmt.Errorf("when.inputTokens.%s must be >= 0", bound.name)
		}
	}
	lower, lowerInclusive := r.lower()
	upper, upperInclusive := r.upper()
	if lower != nil && upper != nil {
		if *lower > *upper || (*lower == *upper && !(lowerInclusive && upperInclusive)) {
			return fmt.Errorf("when.inputTokens range is empty")
		}
	}
	return nil
}

func (r *IntRange) lower() (*int64, bool) {
	if r.Gt != nil {
		return r.Gt, false
	}
	if r.Gte != nil {
		return r.Gte, true
	}
	return nil, false
}

func (r *IntRange) upper() (*int64, bool) {
	if r.Lt != nil {
		return r.Lt, false
	}
	if r.Lte != nil {
		return r.Lte, true
	}
	return nil, false
}

func (r *IntRange) matches(value int64) bool {
	if lo, inclusive := r.lower(); lo != nil {
		if inclusive && value < *lo {
			return false
		}
		if !inclusive && value <= *lo {
			return false
		}
	}
	if hi, inclusive := r.upper(); hi != nil {
		if inclusive && value > *hi {
			return false
		}
		if !inclusive && value >= *hi {
			return false
		}
	}
	return true
}

func (w *TimeWindow) validate() error {
	if _, err := parseClock(w.Start); err != nil {
		return fmt.Errorf("when.time.start: %w", err)
	}
	if _, err := parseClock(w.End); err != nil {
		return fmt.Errorf("when.time.end: %w", err)
	}
	start, _ := parseClock(w.Start)
	end, _ := parseClock(w.End)
	if start == end {
		return fmt.Errorf("when.time start and end must differ")
	}
	if _, err := w.location(); err != nil {
		return fmt.Errorf("when.time.tz: %w", err)
	}
	return nil
}

func parseClock(value string) (int, error) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) != 2 {
		return 0, fmt.Errorf("clock time %q must be HH:MM", value)
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, fmt.Errorf("clock time %q has an invalid hour", value)
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, fmt.Errorf("clock time %q has an invalid minute", value)
	}
	return hour*60 + minute, nil
}

func (w *TimeWindow) location() (*time.Location, error) {
	tz := strings.TrimSpace(w.TZ)
	switch tz {
	case "", DefaultTimeZone:
		return time.FixedZone("CST", 8*3600), nil
	case "UTC", "Z":
		return time.UTC, nil
	case "Local", "local":
		return time.Local, nil
	}
	if offset, ok := parseOffset(tz); ok {
		return time.FixedZone(tz, offset), nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("unknown timezone %q", w.TZ)
	}
	return loc, nil
}

func parseOffset(tz string) (int, bool) {
	if len(tz) != 6 && len(tz) != 5 {
		return 0, false
	}
	if tz[0] != '+' && tz[0] != '-' {
		return 0, false
	}
	rest := tz[1:]
	var hh, mm string
	if len(rest) == 5 && rest[2] == ':' {
		hh, mm = rest[:2], rest[3:]
	} else if len(rest) == 4 {
		hh, mm = rest[:2], rest[2:]
	} else {
		return 0, false
	}
	h, eh := strconv.Atoi(hh)
	m, em := strconv.Atoi(mm)
	if eh != nil || em != nil || h > 14 || m > 59 {
		return 0, false
	}
	offset := h*3600 + m*60
	if tz[0] == '-' {
		offset = -offset
	}
	return offset, true
}

func (w *TimeWindow) matches(at time.Time) bool {
	loc, err := w.location()
	if err != nil {
		return false
	}
	start, err1 := parseClock(w.Start)
	end, err2 := parseClock(w.End)
	if err1 != nil || err2 != nil {
		return false
	}
	local := at.In(loc)
	minutes := local.Hour()*60 + local.Minute()
	if start < end {
		return minutes >= start && minutes < end
	}
	return minutes >= start || minutes < end
}

// Evaluate prices a job against the installed packs. keys are tried in order
// (callers pass "<provider>/<model>", "<protocol>/<model>", "<model>"). It
// returns nil when no installed entry matches any key.
func (ix *Index) Evaluate(keys []string, mode string, at time.Time, u Usage) *Result {
	return ix.EvaluateWithContext(keys, mode, at, u, nil)
}

// EvaluateWithContext is Evaluate with request-derived selector facts (vquality,
// videoSeconds, mode, …) used to match selector-based catalog tiers.
func (ix *Index) EvaluateWithContext(keys []string, mode string, at time.Time, u Usage, selector map[string]string) *Result {
	if ix == nil {
		return nil
	}
	mode = strings.TrimSpace(mode)
	pack, entry, key := ix.findEntry(keys)
	if pack == nil || entry == nil {
		return nil
	}
	res := &Result{
		Status:         StatusUnpriced,
		Currency:       pack.Currency,
		Mode:           mode,
		Key:            key,
		Pack:           pack.Name,
		PriceUpdatedAt: pack.UpdatedAt,
	}
	for i := range entry.Tiers {
		tier := &entry.Tiers[i]
		if !tierMatches(tier, mode, at, u, selector) {
			continue
		}
		micro, missing := tierCost(tier, u)
		res.Tier = i + 1
		res.Currency = effectiveTierCurrency(pack.Currency, tier.Currency)
		res.Microcredits = micro
		res.Missing = missing
		res.Status = StatusComputed
		if len(missing) > 0 {
			res.Status = StatusPartial
		}
		return res
	}
	return res
}

func effectiveTierCurrency(packCurrency, tierCurrency string) string {
	if c := strings.ToUpper(strings.TrimSpace(tierCurrency)); c != "" {
		return c
	}
	return packCurrency
}

func tierMatches(t *Tier, mode string, at time.Time, u Usage, selector map[string]string) bool {
	if t.Match != nil && len(t.Match.Mode) > 0 {
		matched := false
		for _, m := range t.Match.Mode {
			m = strings.TrimSpace(m)
			if m == "*" || strings.EqualFold(m, mode) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if t.Selector != nil {
		for k, want := range t.Selector {
			want = strings.ToLower(strings.TrimSpace(want))
			if want == "*" {
				continue
			}
			got := strings.ToLower(strings.TrimSpace(selector[k]))
			if got != want {
				return false
			}
		}
	}
	if t.SelectorRange != nil {
		for k, r := range t.SelectorRange {
			raw := strings.TrimSpace(selector[k])
			if raw == "" {
				return false
			}
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				f, ferr := strconv.ParseFloat(raw, 64)
				if ferr != nil {
					return false
				}
				n = int64(math.Round(f))
			}
			if !r.matches(n) {
				return false
			}
		}
	}
	if t.When != nil {
		if t.When.InputTokens != nil && !t.When.InputTokens.matches(u.TotalInputTokens()) {
			return false
		}
		if t.When.Time != nil && !t.When.Time.matches(at) {
			return false
		}
	}
	return true
}

func tierCost(t *Tier, u Usage) (int64, []string) {
	_, total, missing := tierBreakdown(t, u)
	return ceilMicrocredits(total), missing
}

// tierBreakdown prices the usage against one tier and returns the component
// lines (for quotes), the exact 元 total and any missing rates.
func tierBreakdown(t *Tier, u Usage) ([]Component, *big.Rat, []string) {
	total := new(big.Rat)
	var components []Component
	missing := []string{}

	addRate := func(meter string, qty *big.Rat, qtyFloat float64, unit string, rate *float64, divisor int64) {
		if qty.Sign() <= 0 {
			return
		}
		if rate == nil {
			missing = append(missing, meter)
			return
		}
		r, ok := floatRat(*rate)
		if !ok || r.Sign() < 0 {
			missing = append(missing, meter)
			return
		}
		term := new(big.Rat).Mul(r, qty)
		if divisor > 1 {
			term.Quo(term, new(big.Rat).SetInt64(divisor))
		}
		components = append(components, Component{
			Meter: meter,
			Qty:   qtyFloat,
			Unit:  unit,
			Rate:  *rate,
			Cost:  ceilMicrocredits(term),
		})
		total.Add(total, term)
	}
	addToken := func(meter string, tokens int64, rate *float64) {
		if tokens <= 0 {
			return
		}
		addRate(meter, new(big.Rat).SetInt64(tokens), float64(tokens), "per_million", rate, 1_000_000)
	}

	addToken("inputPerMillion", u.InputTextTokens, t.InputPerMillion)
	addToken("inputAudioPerMillion", u.InputAudioTokens, t.InputAudioPerMillion)
	addToken("cachedPerMillion", u.CachedTextTokens, t.CachedPerMillion)
	addToken("cachedAudioPerMillion", u.CachedAudioTokens, t.CachedAudioPerMillion)
	// Cache writes fall back to the input rate when no separate rate is given.
	writeRate := t.CacheWritePerMillion
	if writeRate == nil {
		writeRate = t.InputPerMillion
	}
	addToken("cacheWritePerMillion", u.CacheWriteTokens, writeRate)
	addToken("outputPerMillion", u.OutputTokens, t.OutputPerMillion)

	unitPriced := t.UnitPrice != nil && t.Meter != ""
	if unitPriced {
		if qty, ok := u.MeterValue(t.Meter); ok && qty > 0 {
			divisor := int64(1)
			switch t.Unit {
			case "per_minute":
				divisor = 60
			case "per_second", "per_item":
			}
			addRate(t.Meter, floatRatValue(qty), qty, t.Unit, t.UnitPrice, divisor)
		}
	} else if !hasTokenRates(t) && t.PerRequest == nil && hasUnitUsage(u) {
		// The usage carries durations/counts but the tier has no unit price.
		missing = append(missing, "unitPrice")
	}
	if t.PerRequest != nil {
		addRate("perRequest", big.NewRat(1, 1), 1, "per_request", t.PerRequest, 1)
	}
	if u.InputImages > 0 && t.InputImagePrice != nil {
		billable := u.InputImages - t.FreeInputImages
		if billable < 0 {
			billable = 0
		}
		if billable > 0 {
			addRate("inputImages", new(big.Rat).SetInt64(billable), float64(billable), "per_item", t.InputImagePrice, 1)
		}
	}

	return components, total, missing
}

func hasTokenRates(t *Tier) bool {
	return t.InputPerMillion != nil || t.InputAudioPerMillion != nil ||
		t.CachedPerMillion != nil || t.CachedAudioPerMillion != nil ||
		t.CacheWritePerMillion != nil || t.OutputPerMillion != nil
}

func hasUnitUsage(u Usage) bool {
	return u.AudioOutSeconds > 0 || u.AudioInSeconds > 0 || u.VideoInSeconds > 0 ||
		u.VideoOutSeconds > 0 || u.TrackSeconds > 0 || u.Images > 0 || u.Chars > 0 || u.TTSChars > 0
}

func floatRat(value float64) (*big.Rat, bool) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(value, 'f', -1, 64))
	if !ok {
		return nil, false
	}
	return r, true
}

func floatRatValue(value float64) *big.Rat {
	if value <= 0 {
		return new(big.Rat)
	}
	if r := new(big.Rat).SetFloat64(value); r != nil {
		return r
	}
	return new(big.Rat)
}

// ceilMicrocredits converts a 元 amount to microcredits, rounding up (never
// down) so a non-zero charge is never recorded as free.
func ceilMicrocredits(yuan *big.Rat) int64 {
	scaled := new(big.Rat).Mul(yuan, new(big.Rat).SetInt64(MicrocreditsPerYuan))
	quotient, remainder := new(big.Int).QuoRem(scaled.Num(), scaled.Denom(), new(big.Int))
	if remainder.Sign() > 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	if !quotient.IsInt64() {
		return math.MaxInt64
	}
	return quotient.Int64()
}

// FormatYuan renders microcredits as a human-readable amount (e.g. "0.0123").
func FormatYuan(microcredits int64) string {
	negative := microcredits < 0
	if negative {
		microcredits = -microcredits
	}
	whole := microcredits / MicrocreditsPerYuan
	frac := microcredits % MicrocreditsPerYuan
	text := strconv.FormatInt(whole, 10)
	if frac > 0 {
		f := strings.TrimRight(fmt.Sprintf("%06d", frac), "0")
		text += "." + f
	}
	if negative {
		text = "-" + text
	}
	return text
}
