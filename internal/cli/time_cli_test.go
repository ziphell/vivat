package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func runTimedCli(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestTimeCommandReportsNowAndDisplayZone(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_TZ", "Asia/Shanghai")
	code, out, errOut := runTimedCli("time", "--json")
	if code != ExitOK {
		t.Fatalf("time --json exit %d: %s", code, errOut)
	}
	var got struct {
		Format  string `json:"format"`
		Now     string `json:"now"`
		Zone    string `json:"zone"`
		Offset  string `json:"offset"`
		Display string `json:"display"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("time --json payload: %v (%s)", err, out)
	}
	if got.Format != "vivat.cli-time@1" {
		t.Fatalf("format = %q", got.Format)
	}
	if !strings.HasSuffix(got.Now, "Z") {
		t.Fatalf("now must be UTC with Z: %q", got.Now)
	}
	if _, err := time.Parse(time.RFC3339, got.Now); err != nil {
		t.Fatalf("now not RFC3339: %v", err)
	}
	if got.Zone != "Asia/Shanghai" || got.Offset != "+08:00" || !strings.HasSuffix(got.Display, " +08:00") {
		t.Fatalf("display zone = %+v", got)
	}

	code, out, _ = runTimedCli("--utc", "time", "--json")
	if code != ExitOK {
		t.Fatalf("--utc time --json exit %d", code)
	}
	got = struct {
		Format  string `json:"format"`
		Now     string `json:"now"`
		Zone    string `json:"zone"`
		Offset  string `json:"offset"`
		Display string `json:"display"`
	}{}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Zone != "UTC" || got.Offset != "+00:00" || !strings.HasSuffix(got.Now, "Z") {
		t.Fatalf("--utc time payload = %+v", got)
	}

	code, out, _ = runTimedCli("time")
	if code != ExitOK || !strings.Contains(out, "(UTC ") || !strings.Contains(out, "Asia/Shanghai") {
		t.Fatalf("time text = %q (exit %d)", out, code)
	}
}

func TestTimeDisplayZonePrecedence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	t.Setenv("VIVAT_TZ", "America/New_York")
	zoneOf := func(args ...string) (string, int, string) {
		code, out, errOut := runTimedCli(append([]string{"time", "--json"}, args...)...)
		if code != ExitOK {
			return "", code, errOut
		}
		var got struct {
			Zone string `json:"zone"`
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("payload: %v (%s)", err, out)
		}
		return got.Zone, code, ""
	}
	// flag beats env
	if z, code, e := zoneOf("--timezone", "Asia/Shanghai"); code != ExitOK || z != "Asia/Shanghai" {
		t.Fatalf("--timezone: zone=%q exit=%d err=%s", z, code, e)
	}
	if z, code, e := zoneOf("--tz=Europe/Paris"); code != ExitOK || z != "Europe/Paris" {
		t.Fatalf("--tz=: zone=%q exit=%d err=%s", z, code, e)
	}
	if z, code, e := zoneOf("--utc"); code != ExitOK || z != "UTC" {
		t.Fatalf("--utc: zone=%q exit=%d err=%s", z, code, e)
	}
	// env applies when no flag
	if z, code, e := zoneOf(); code != ExitOK || z != "America/New_York" {
		t.Fatalf("env: zone=%q exit=%d err=%s", z, code, e)
	}
	// config applies when neither flag nor env
	t.Setenv("VIVAT_TZ", "")
	if err := config.Save(&config.Config{Time: config.TimeConfig{Timezone: "Europe/London"}}); err != nil {
		t.Fatal(err)
	}
	if z, code, e := zoneOf(); code != ExitOK || z != "Europe/London" {
		t.Fatalf("config: zone=%q exit=%d err=%s", z, code, e)
	}
	// conflict and bad zones are usage errors
	if code, _, errOut := runTimedCli("time", "--utc", "--timezone", "UTC"); code != ExitUsage || !strings.Contains(errOut, "cannot be combined") {
		t.Fatalf("conflict: exit=%d err=%s", code, errOut)
	}
	t.Setenv("VIVAT_TZ", "Mars/Olympus")
	if code, _, errOut := runTimedCli("time"); code != ExitUsage || !strings.Contains(errOut, "VIVAT_TZ") {
		t.Fatalf("bad env zone: exit=%d err=%s", code, errOut)
	}
	if code, _, errOut := runTimedCli("time", "--timezone", "Mars/Olympus"); code != ExitUsage || !strings.Contains(errOut, "--timezone") {
		t.Fatalf("bad flag zone: exit=%d err=%s", code, errOut)
	}
}

func TestTaskListRendersDisplayZoneWhileJSONStaysUTC(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_TZ", "Asia/Shanghai")
	store := jobs.NewStore(config.Home())
	created := time.Date(2026, 12, 29, 7, 4, 5, 0, time.UTC)
	if err := store.Save(jobs.Job{ID: "job_tz", Kind: "generate", Capability: "image", Status: jobs.StatusSucceeded, Provider: "p", Model: "m", CreatedAt: created}); err != nil {
		t.Fatal(err)
	}
	// Human text: display zone.
	if code, out, errOut := runTimedCli("task", "list"); code != ExitOK || !strings.Contains(out, "2026-12-29 15:04") {
		t.Fatalf("task list local: exit %d out=%s err=%s", code, out, errOut)
	}
	// --utc flips only the text rendering.
	if code, out, _ := runTimedCli("--utc", "task", "list"); code != ExitOK || !strings.Contains(out, "2026-12-29 07:04") {
		t.Fatalf("task list --utc: exit %d out=%s", code, out)
	}
	// Machine output is UTC with Z regardless of the display zone.
	code, out, _ := runTimedCli("task", "list", "--json")
	if code != ExitOK || !strings.Contains(out, `"createdAt": "2026-12-29T07:04:05Z"`) || strings.Contains(out, "+08:00") {
		t.Fatalf("task list --json = %s", out)
	}
	// Detail view spells out created/updated with an explicit offset.
	code, out, _ = runTimedCli("task", "show", "job_tz")
	if code != ExitOK || !strings.Contains(out, "created:    2026-12-29 15:04:05 +08:00") {
		t.Fatalf("task show = %s", out)
	}
}

func TestStoredJobBytesStayUTC(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Skipf("Asia/Shanghai unavailable: %v", err)
	}
	store := jobs.NewStore(config.Home())
	if err := store.Save(jobs.Job{ID: "job_norm", Kind: "generate", Capability: "image", Status: jobs.StatusSucceeded, Provider: "p", Model: "m", CreatedAt: time.Date(2026, 12, 29, 15, 4, 5, 0, shanghai)}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(config.Home() + "/jobs/job_norm.json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "+08:00") || !strings.Contains(string(raw), `"createdAt": "2026-12-29T07:04:05Z"`) {
		t.Fatalf("job record not normalized to UTC:\n%s", raw)
	}
}

func TestUsageDayBoundsFollowDisplayZone(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_TZ", "Asia/Shanghai")
	code, out, errOut := runTimedCli("usage", "--month", "2026-12", "--json")
	if code != ExitOK {
		t.Fatalf("usage exit %d: %s", code, errOut)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["from"] != "2026-11-30T16:00:00Z" || payload["to"] != "2026-12-31T16:00:00Z" {
		t.Fatalf("Asia/Shanghai month bounds = %v .. %v", payload["from"], payload["to"])
	}
	code, out, _ = runTimedCli("usage", "--month", "2026-12", "--utc", "--json")
	if code != ExitOK {
		t.Fatalf("usage --utc exit %d", code)
	}
	payload = map[string]any{}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["from"] != "2026-12-01T00:00:00Z" || payload["to"] != "2027-01-01T00:00:00Z" {
		t.Fatalf("UTC month bounds = %v .. %v", payload["from"], payload["to"])
	}
}

func TestPriceTestAtRequiresOffsetAndEchoesUTC(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	code, _, errOut := runTimedCli("price", "test", "p/m", "--usage", `{"duration_ms":1000}`, "--at", "2026-12-29 15:00")
	if code != ExitUsage || !strings.Contains(errOut, "UTC offset") {
		t.Fatalf("bare --at: exit %d err=%s", code, errOut)
	}
	// An explicit offset is accepted and normalized back to UTC in the payload.
	code, out, _ := runTimedCli("price", "test", "p/m", "--usage", `{"duration_ms":1000}`, "--at", "2026-12-29T15:00:00+08:00", "--json")
	if !strings.Contains(out, `"at": "2026-12-29T07:00:00Z"`) {
		t.Fatalf("price test --at echo = %s (exit %d)", out, code)
	}
}
