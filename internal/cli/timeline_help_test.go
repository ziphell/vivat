package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestSubcommandHelpPrintsFlagsAndExitsZero(t *testing.T) {
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"timeline", "snapshot", "--help"}, []string{"-at", "-clip", "-max-edge", "-no-save"}},
		{[]string{"timeline", "export", "--help"}, []string{"-out", "-no-save", "-preset", "-from"}},
		{[]string{"timeline", "create", "--help"}, []string{"-project", "-name", "-width", "-height", "-fps"}},
		{[]string{"timeline", "storyboard", "--help"}, []string{"-at", "-offset", "-from", "-to", "-format", "-no-save"}},
		{[]string{"timeline", "check", "--help"}, []string{"-render", "-samples", "-every", "-at", "-from", "-to"}},
		{[]string{"motion", "list", "--help"}, []string{"-json"}},
		{[]string{"timeline", "help", "snapshot"}, []string{"-at", "-clip"}},
		{[]string{"timeline", "snapshot", "help"}, []string{"-at", "-clip"}},
		{[]string{"timeline", "state", "help"}, []string{"usage: vivat timeline state"}},
		{[]string{"timeline", "help", "state"}, []string{"usage: vivat timeline state"}},
	}
	for _, tc := range cases {
		var out, errb bytes.Buffer
		code := run(tc.args, &out, &errb)
		if code != ExitOK {
			t.Fatalf("%v: code=%d out=%q err=%q", tc.args, code, out.String(), errb.String())
		}
		text := out.String()
		if strings.Contains(text, "flag: help requested") || strings.Contains(errb.String(), "flag: help requested") {
			t.Fatalf("%v: raw flag help error leaked: out=%q err=%q", tc.args, text, errb.String())
		}
		for _, want := range tc.want {
			if !strings.Contains(text, want) {
				t.Fatalf("%v: help missing %q:\n%s", tc.args, want, text)
			}
		}
		if errb.Len() != 0 {
			t.Fatalf("%v: unexpected stderr %q", tc.args, errb.String())
		}
	}
}
