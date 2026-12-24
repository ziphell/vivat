package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/pricing"
)

const priceUsage = "usage: vivat price list|show [<key>]|validate <file|dir>|add <file|dir>|remove <name>|dir|test <key> --usage <json|@file> [--mode <mode>] [--at <rfc3339>] [--json]"

func cmdPrice(e *env, args []string) int {
	if len(args) == 0 {
		return priceList(e, nil)
	}
	switch args[0] {
	case "list", "ls":
		return priceList(e, args[1:])
	case "show":
		return priceShow(e, args[1:])
	case "validate", "check", "lint":
		return priceValidateCmd(e, args[1:])
	case "add", "install", "import":
		return priceAdd(e, args[1:])
	case "remove", "rm", "uninstall":
		return priceRemove(e, args[1:])
	case "dir", "path":
		fmt.Fprintln(e.out, pricing.Dir(config.Home()))
		return ExitOK
	case "test", "eval":
		return priceTest(e, args[1:])
	default:
		fmt.Fprintln(e.err, priceUsage)
		return ExitUsage
	}
}

type pricePackView struct {
	File      string   `json:"file"`
	Path      string   `json:"path"`
	Name      string   `json:"name,omitempty"`
	Currency  string   `json:"currency,omitempty"`
	UpdatedAt string   `json:"updatedAt,omitempty"`
	Publisher string   `json:"publisher,omitempty"`
	Source    string   `json:"source,omitempty"`
	Entries   int      `json:"entries,omitempty"`
	Tiers     int      `json:"tiers,omitempty"`
	Keys      []string `json:"keys,omitempty"`
	Error     string   `json:"error,omitempty"`
}

func pricePackViews(home string) []pricePackView {
	list := pricing.List(home)
	out := make([]pricePackView, 0, len(list))
	for _, pf := range list {
		view := pricePackView{File: pf.File, Path: pf.Path, Entries: pf.Entries, Tiers: pf.Tiers, Error: pf.Error}
		if pf.Pack != nil {
			view.Name = pf.Pack.Name
			view.Currency = pf.Pack.Currency
			view.UpdatedAt = pf.Pack.UpdatedAt
			view.Publisher = pf.Pack.Publisher
			view.Source = pf.Pack.Source
			keys := make([]string, 0, len(pf.Pack.Entries))
			for key := range pf.Pack.Entries {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			view.Keys = keys
		}
		out = append(out, view)
	}
	return out
}

func priceList(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	home := config.Home()
	views := pricePackViews(home)
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-price-list@1", map[string]any{
			"dir": pricing.Dir(home), "count": len(views), "packs": views,
		})
		return ExitOK
	}
	if len(views) == 0 {
		fmt.Fprintf(e.out, "no price packs installed (%s is empty)\n", pricing.Dir(home))
		fmt.Fprintln(e.out, "install one: vivat price add <pack.json>   (example: docs/pricing-packs/volcengine-ark-seed-audio.json)")
		return ExitOK
	}
	for _, v := range views {
		if v.Error != "" {
			fmt.Fprintf(e.out, "%-28s ERROR  %s\n", v.File, v.Error)
			continue
		}
		fmt.Fprintf(e.out, "%-28s %-28s %d entries / %d tiers  %s  %s\n", v.File, v.Name, v.Entries, v.Tiers, v.Currency, v.UpdatedAt)
	}
	return ExitOK
}

func priceShow(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) > 1 {
		fmt.Fprintln(e.err, "usage: vivat price show [<provider>://<model>|<provider>/<model>] [--json]")
		return ExitUsage
	}
	query := ""
	if len(rest) == 1 {
		query = rest[0]
		if p, m, ok := gen.SplitModelScheme(query); ok {
			query = p + "/" + m
		}
	}
	ix := pricing.Load(config.Home())
	views := ix.FindEntries(query)
	if asJSON {
		entries := views
		if entries == nil {
			entries = []pricing.EntryView{}
		}
		_ = writeJSON(e.out, "vivat.cli-price-show@1", map[string]any{
			"query": query, "count": len(entries), "entries": entries, "errors": ix.Errors(),
		})
		return ExitOK
	}
	if len(views) == 0 {
		if query == "" {
			fmt.Fprintln(e.out, "no price entries installed")
		} else {
			fmt.Fprintf(e.out, "no price entry matches %q\n", query)
		}
		return ExitOK
	}
	for _, v := range views {
		data, err := json.MarshalIndent(v.Entry, "  ", "  ")
		if err != nil {
			continue
		}
		fmt.Fprintf(e.out, "%s  [%s]\n  %s\n", v.Key, v.Pack, string(data))
	}
	return ExitOK
}

// pricePackPaths resolves a file or directory argument into the *.json files
// to validate/install.
func pricePackPaths(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{path}, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		files = append(files, filepath.Join(path, entry.Name()))
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no *.json price packs in %s", path)
	}
	sort.Strings(files)
	return files, nil
}

type priceValidateResult struct {
	File    string `json:"file"`
	Name    string `json:"name,omitempty"`
	Entries int    `json:"entries,omitempty"`
	Tiers   int    `json:"tiers,omitempty"`
	Error   string `json:"error,omitempty"`
}

func validatePricePath(path string) ([]priceValidateResult, error) {
	files, err := pricePackPaths(path)
	if err != nil {
		return nil, err
	}
	out := make([]priceValidateResult, 0, len(files))
	for _, file := range files {
		res := priceValidateResult{File: file}
		data, rerr := os.ReadFile(file)
		if rerr != nil {
			res.Error = rerr.Error()
			out = append(out, res)
			continue
		}
		pack, perr := pricing.ParseAndValidate(data)
		if perr != nil {
			res.Error = perr.Error()
			out = append(out, res)
			continue
		}
		res.Name = pack.Name
		res.Entries = len(pack.Entries)
		for _, entry := range pack.Entries {
			res.Tiers += len(entry.Tiers)
		}
		out = append(out, res)
	}
	return out, nil
}

func priceValidateCmd(e *env, args []string) int {
	fs := newFlagSet("price validate")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat price validate <file|dir> [--json]")
		return ExitUsage
	}
	results, err := validatePricePath(rest[0])
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-price-validate@1", map[string]any{"ok": false, "path": rest[0], "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	ok := true
	for _, res := range results {
		if res.Error != "" {
			ok = false
		}
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-price-validate@1", map[string]any{
			"ok": ok, "path": rest[0], "packs": results,
		})
		if !ok {
			return ExitError
		}
		return ExitOK
	}
	code := ExitOK
	for _, res := range results {
		if res.Error != "" {
			fmt.Fprintf(e.err, "%s: %v\n", res.File, res.Error)
			code = ExitError
			continue
		}
		fmt.Fprintf(e.out, "%s: ok — %q, %d entries, %d tiers\n", res.File, res.Name, res.Entries, res.Tiers)
	}
	return code
}

func priceAdd(e *env, args []string) int {
	fs := newFlagSet("price add")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat price add <file.json|dir> [--json]")
		return ExitUsage
	}
	home := config.Home()
	files, err := pricePackPaths(rest[0])
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-price-add@1", map[string]any{"ok": false, "path": rest[0], "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	type installed struct {
		File    string `json:"file"`
		Name    string `json:"name"`
		Path    string `json:"path"`
		Entries int    `json:"entries"`
	}
	var added []installed
	var failures []string
	for _, file := range files {
		data, rerr := os.ReadFile(file)
		if rerr != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", file, rerr))
			continue
		}
		pack, path, ierr := pricing.Install(home, data)
		if ierr != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", file, ierr))
			continue
		}
		added = append(added, installed{File: file, Name: pack.Name, Path: path, Entries: len(pack.Entries)})
	}
	ok := len(failures) == 0
	if *asJSON {
		payload := map[string]any{"ok": ok, "installed": added, "failures": failures, "dir": pricing.Dir(home)}
		_ = writeJSON(e.out, "vivat.cli-price-add@1", payload)
		if !ok {
			return ExitError
		}
		return ExitOK
	}
	for _, a := range added {
		fmt.Fprintf(e.out, "installed price pack %q (%d entries) -> %s\n", a.Name, a.Entries, a.Path)
	}
	for _, f := range failures {
		fmt.Fprintln(e.err, f)
	}
	if !ok {
		return ExitError
	}
	return ExitOK
}

func priceRemove(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat price remove <pack name> [--json]")
		return ExitUsage
	}
	path, err := pricing.Remove(config.Home(), rest[0])
	if err != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-price-remove@1", map[string]any{"ok": false, "name": rest[0], "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-price-remove@1", map[string]any{"ok": true, "name": rest[0], "removed": path})
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed %s\n", path)
	return ExitOK
}

// priceTest normalizes a raw usage object and prints the computed cost for a
// provider/model key — lets price-pack authors check a tier without running a
// real generation.
func priceTest(e *env, args []string) int {
	fs := newFlagSet("price test")
	usageArg := fs.String("usage", "", "raw usage JSON (or @file)")
	mode := fs.String("mode", "", "task mode for tier match")
	at := fs.String("at", "", "RFC3339 time for when.time tiers (default now)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 || strings.TrimSpace(*usageArg) == "" {
		fmt.Fprintln(e.err, priceUsage)
		return ExitUsage
	}
	key := rest[0]
	rawUsage := strings.TrimSpace(*usageArg)
	if strings.HasPrefix(rawUsage, "@") {
		data, rerr := os.ReadFile(rawUsage[1:])
		if rerr != nil {
			fmt.Fprintln(e.err, rerr)
			return ExitError
		}
		rawUsage = string(data)
	}
	var usage map[string]any
	if err := json.Unmarshal([]byte(rawUsage), &usage); err != nil {
		fmt.Fprintf(e.err, "invalid --usage JSON: %v\n", err)
		return ExitUsage
	}
	when := time.Now()
	if strings.TrimSpace(*at) != "" {
		parsed, perr := time.Parse(time.RFC3339, strings.TrimSpace(*at))
		if perr != nil {
			fmt.Fprintf(e.err, "invalid --at (want RFC3339): %v\n", perr)
			return ExitUsage
		}
		when = parsed
	}
	vector := pricing.NormalizeUsage(usage)
	vector.Derive(vector.Tracks)
	ix := pricing.Load(config.Home())
	res := ix.Evaluate([]string{key}, *mode, when, vector)
	if res == nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-price-test@1", map[string]any{"ok": false, "key": key, "error": "no installed price entry matches", "usage": vector})
		} else {
			fmt.Fprintf(e.err, "no installed price entry matches %q\n", key)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-price-test@1", map[string]any{
			"ok": res.Status != pricing.StatusUnpriced, "key": key, "result": res, "usage": vector,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "%s  status=%s  cost=%s %s  tier=%d  pack=%s%s\n", key, res.Status, pricing.FormatYuan(res.Microcredits), res.Currency, res.Tier, res.Pack, priceModeSuffix(res.Mode))
	if len(res.Missing) > 0 {
		fmt.Fprintf(e.out, "missing rates: %s\n", strings.Join(res.Missing, ", "))
	}
	return ExitOK
}

func priceModeSuffix(mode string) string {
	if mode == "" {
		return ""
	}
	return "  mode=" + mode
}

// formatJobBilling renders a job's billing record for `vivat task show`.
func formatJobBilling(b *jobs.Billing) string {
	if b == nil {
		return ""
	}
	var parts []string
	switch b.Status {
	case pricing.StatusComputed:
		parts = append(parts, fmt.Sprintf("%s %s", b.Cost, b.Currency))
	case pricing.StatusPartial:
		parts = append(parts, fmt.Sprintf("%s %s (partial; missing %s)", b.Cost, b.Currency, strings.Join(b.Missing, ", ")))
	case pricing.StatusUnpriced:
		parts = append(parts, "unpriced (no tier matched)")
	default:
		parts = append(parts, b.Status)
	}
	if b.Mode != "" {
		parts = append(parts, "mode "+b.Mode)
	}
	if b.PriceKey != "" {
		parts = append(parts, "price "+b.PriceKey)
	}
	if b.Pack != "" {
		parts = append(parts, "pack "+b.Pack)
	}
	return strings.Join(parts, " · ")
}

// formatQuote renders a pre-execution cost quote for text output.
func formatQuote(q *pricing.QuoteResult) string {
	if q == nil {
		return ""
	}
	var parts []string
	switch q.Status {
	case pricing.QuoteExact:
		parts = append(parts, fmt.Sprintf("%s %s (exact)", pricing.FormatYuan(q.Microcredits), q.Currency))
	case pricing.QuoteEstimated:
		if q.HighMicrocredits > q.Microcredits {
			parts = append(parts, fmt.Sprintf("~%s %s (estimated; up to %s %s)", pricing.FormatYuan(q.Microcredits), q.Currency, pricing.FormatYuan(q.HighMicrocredits), q.Currency))
		} else {
			parts = append(parts, fmt.Sprintf("~%s %s (estimated; billed from usage)", pricing.FormatYuan(q.Microcredits), q.Currency))
		}
	case pricing.QuotePartial:
		parts = append(parts, fmt.Sprintf("~%s %s (partial; missing %s)", pricing.FormatYuan(q.Microcredits), q.Currency, strings.Join(q.Missing, ", ")))
	default:
		parts = append(parts, "unknown (no matching tier)")
	}
	if q.Mode != "" {
		parts = append(parts, "mode "+q.Mode)
	}
	if q.Tier > 0 {
		parts = append(parts, fmt.Sprintf("tier %d", q.Tier))
	}
	if q.Pack != "" {
		parts = append(parts, "pack "+q.Pack)
	}
	return strings.Join(parts, " · ")
}

// quoteVariance renders the billed-vs-quoted difference (as a percentage of
// the quote), or "" when either side is missing.
func quoteVariance(b *jobs.Billing, q *pricing.QuoteResult) string {
	if b == nil || q == nil || q.Microcredits <= 0 {
		return ""
	}
	diff := b.CostMicros - q.Microcredits
	pct := float64(diff) / float64(q.Microcredits) * 100
	return fmt.Sprintf("%+.1f%% vs quote (%s → %s %s)", pct, pricing.FormatYuan(q.Microcredits), pricing.FormatYuan(b.CostMicros), b.Currency)
}
