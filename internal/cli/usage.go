package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/timefmt"
	"github.com/vivat-ai/vivat/internal/usage"
)

// cmdUsage sums the local cost-audit records (job.billing) over the jobs under
// $VIVAT_HOME/jobs. It is a local report over the price-pack cost audit — not
// an account statement.
func cmdUsage(e *env, args []string) int {
	fs := newFlagSet("usage")
	month := fs.String("month", "", "calendar month YYYY-MM in the display time zone (local by default; --utc/--timezone change it), e.g. 2026-12")
	since := fs.String("since", "", "include jobs created on/after YYYY-MM-DD (display time zone; --utc for a UTC day)")
	until := fs.String("until", "", "include jobs created before YYYY-MM-DD (display time zone; --utc for a UTC day)")
	providerFilter := fs.String("provider", "", "only this provider id")
	modelFilter := fs.String("model", "", "only this model id")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) > 0 {
		fmt.Fprintln(e.err, "usage: vivat usage [--month YYYY-MM | --since YYYY-MM-DD] [--until YYYY-MM-DD] [--provider <id>] [--model <id>] [--json]")
		return ExitUsage
	}

	var from, to time.Time
	label := "all time"
	if strings.TrimSpace(*month) != "" {
		if strings.TrimSpace(*since) != "" || strings.TrimSpace(*until) != "" {
			fmt.Fprintln(e.err, "--month cannot be combined with --since/--until")
			return ExitUsage
		}
		start, perr := time.ParseInLocation("2006-01", strings.TrimSpace(*month), timefmt.Location())
		if perr != nil {
			fmt.Fprintf(e.err, "invalid --month %q (want YYYY-MM)\n", *month)
			return ExitUsage
		}
		from = start
		to = start.AddDate(0, 1, 0)
		label = strings.TrimSpace(*month)
	}
	if strings.TrimSpace(*since) != "" {
		start, perr := time.ParseInLocation("2006-01-02", strings.TrimSpace(*since), timefmt.Location())
		if perr != nil {
			fmt.Fprintf(e.err, "invalid --since %q (want YYYY-MM-DD)\n", *since)
			return ExitUsage
		}
		from = start
		if label == "all time" {
			label = "since " + strings.TrimSpace(*since)
		}
	}
	if strings.TrimSpace(*until) != "" {
		end, perr := time.ParseInLocation("2006-01-02", strings.TrimSpace(*until), timefmt.Location())
		if perr != nil {
			fmt.Fprintf(e.err, "invalid --until %q (want YYYY-MM-DD)\n", *until)
			return ExitUsage
		}
		to = end
		if label == "all time" {
			label = "before " + strings.TrimSpace(*until)
		}
	}

	report, err := usage.Build(config.Home(), usage.Options{
		Window:   label,
		From:     from,
		To:       to,
		Provider: strings.TrimSpace(*providerFilter),
		Model:    strings.TrimSpace(*modelFilter),
	})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}

	if *asJSON {
		items := make([]any, 0, len(report.Items))
		for _, item := range report.Items {
			entry := map[string]any{
				"key": item.Key, "provider": item.Provider, "model": item.Model,
				"currency": item.Currency,
				"jobs":     item.Jobs, "partial": item.Partial,
				"costMicrocredits": item.CostMicrocredits, "cost": item.Cost,
				"usdMicrocredits":  item.USDMicrocredits,
				"baseMicrocredits": item.BaseMicrocredits,
			}
			if item.USDCost != "" {
				entry["usdCost"] = item.USDCost
			}
			if item.BaseCost != "" {
				entry["baseCost"] = item.BaseCost
			}
			items = append(items, entry)
		}
		payload := map[string]any{
			"window":            report.Window,
			"currency":          report.Currency,
			"baseCurrency":      report.Currency,
			"totalMicrocredits": report.TotalMicrocredits,
			"totalCost":         report.TotalCost,
			"totals":            report.Totals,
			"jobs":              report.Jobs,
			"succeeded":         report.Succeeded,
			"priced":            report.Priced,
			"partial":           report.Partial,
			"unpriced":          report.Unpriced,
			"unbilled":          report.Unbilled,
			"items":             items,
		}
		if !from.IsZero() {
			payload["from"] = timefmt.RFC3339(from)
		}
		if !to.IsZero() {
			payload["to"] = timefmt.RFC3339(to)
		}
		if len(report.Unconverted) > 0 {
			payload["unconverted"] = report.Unconverted
		}
		if report.Unpriced > 0 || report.Unbilled > 0 {
			payload["hint"] = "some succeeded jobs have no price entry; vivat-api models use the price snapshot from vivat connect (useful refresh: vivat price refresh vivat-api), for other providers add a price pack: vivat price add <pack.json>"
		}
		_ = writeJSON(e.out, "vivat.cli-usage@1", payload)
		return ExitOK
	}

	fmt.Fprintf(e.out, "usage %s · %d jobs (%d succeeded) · %s %s\n", report.Window, report.Jobs, report.Succeeded, report.TotalCost, report.Currency)
	if len(report.Items) == 0 {
		fmt.Fprintln(e.out, "  no priced jobs")
	}
	for _, item := range report.Items {
		suffix := ""
		if item.Partial > 0 {
			suffix = fmt.Sprintf("  (%d partial)", item.Partial)
		}
		costText := fmt.Sprintf("%s %s", item.Cost, item.Currency)
		if item.Currency != report.Currency {
			if item.BaseCost != "" {
				costText += fmt.Sprintf(" (≈ %s %s)", item.BaseCost, report.Currency)
			} else {
				costText += fmt.Sprintf(" (no rate to %s)", report.Currency)
			}
		}
		fmt.Fprintf(e.out, "  %-44s %4d jobs  %10s%s\n", item.Key, item.Jobs, costText, suffix)
	}
	if len(report.Unconverted) > 0 {
		fmt.Fprintf(e.out, "unconverted: %s (no exchange rate to %s; set it with `vivat price rate <CODE> <units per %s>`)\n", strings.Join(report.Unconverted, ", "), report.Currency, report.Currency)
	}
	if report.Unpriced > 0 || report.Partial > 0 || report.Unbilled > 0 {
		fmt.Fprintf(e.out, "unpriced: %d · partial: %d · no billing record: %d\n", report.Unpriced, report.Partial, report.Unbilled)
	}
	if report.Unbilled > 0 {
		fmt.Fprintln(e.out, "hint: succeeded jobs without billing have no matching price entry (vivat-api models use the price snapshot from vivat connect; run vivat price refresh vivat-api; for other providers add a price pack: vivat price add <pack.json>)")
	}
	return ExitOK
}
