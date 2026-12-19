package cli

import (
	"fmt"

	"github.com/vivat-ai/vivat/internal/doctor"
)

// doctorCheck is kept as an alias so tests and other cli files can keep using it.
type doctorCheck = doctor.Check

func cmdDoctor(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	checks := doctor.RunChecks()
	ok := true
	for _, c := range checks {
		if c.Status == "fail" {
			ok = false
			break
		}
	}
	if asJSON {
		if err := writeJSON(e.out, "vivat.cli-doctor@1", map[string]any{
			"ok":     ok,
			"checks": checks,
		}); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
	} else {
		for _, c := range checks {
			fmt.Fprintf(e.out, "[%s] %s: %s\n", c.Status, c.Name, c.Detail)
		}
	}
	if !ok {
		return ExitError
	}
	return ExitOK
}

func runDoctorChecks() []doctorCheck { return doctor.RunChecks() }
