package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/agent"
)

// agentCLIOptions holds the parsed `vivat agent` flags.
type agentCLIOptions struct {
	agent           string
	session         string
	provider        string
	model           string
	resume          bool
	newSession      bool
	yes             bool
	asJSON          bool
	quiet           bool
	help            bool
	maxSteps        int
	maxCost         float64
	maxCostCurrency string
	timeout         time.Duration
	stepTimeout     time.Duration
	toolTimeout     time.Duration
	contextBudget   int

	// Explicitly-set flags (defaults here never override a spec's limits).
	maxStepsSet      bool
	maxCostSet       bool
	stepTimeoutSet   bool
	toolTimeoutSet   bool
	contextBudgetSet bool
}

func printAgentUsage(w io.Writer) {
	fmt.Fprint(w, `usage: vivat agent [prompt...] [flags]

Run the built-in media agent. The prompt may be several words (quote it or use --);
without a prompt in a terminal, an interactive REPL starts.

Flags (may appear anywhere; --flag value or --flag=value; use -- to end flags):
  --agent <id|file.json>  agent definition to run (default: default; built-in default, editor, analyst or $VIVAT_HOME/agents/<id>.json)
  --session <id>          resume this session id (defaults to the session's recorded agent/surface/model)
  --resume                resume the most recent session
  --new                   start a new session
  --provider <id>         text provider (default: models.defaults.text)
  --model <id>            text model id, <provider>://<model>
  --max-steps <n>         hard cap on model steps per prompt (default 30)
  --max-cost <amount>     run budget (0 = no cap; generation needs a matching price pack)
  --max-cost-currency <CODE>  currency of --max-cost (e.g. USD or CNY; default: the primary currency)
  --timeout <dur>         overall timeout for the whole invocation, e.g. 10m
  --step-timeout <dur>    timeout for one model call (default 5m)
  --tool-timeout <dur>    timeout for one tool execution (default 30m)
  --context-budget <tok>  compact the conversation when the next request estimate exceeds this (default 60000)
  --yes, -y               auto-approve paid/write tool calls (needed for non-interactive runs)
  --json                  emit NDJSON events and a final vivat.cli-agent@1 envelope
  --quiet, -q             suppress the tool trace lines
  --help, -h              show this help

A multi-line prompt can be piped on stdin or written in a quoted argument.
In the REPL, end a line with a backslash to continue on the next line.
`)
	fmt.Fprintf(w, "\ncurrent --max-cost currency: %s (primary currency; change: vivat price currency <CODE>; table: vivat price rates --json)\n", currentCurrency())
}

// parseAgentArgs parses flags anywhere in the argument list (Go's flag package
// stops at the first positional argument, which broke multi-word prompts
// followed by flags). Flags take --name value or --name=value; "--" ends flag
// parsing; everything else is prompt text (joined with spaces; newlines inside
// a quoted argument are preserved).
func parseAgentArgs(args []string) (agentCLIOptions, []string, error) {
	opts := agentCLIOptions{
		maxSteps:      agent.DefaultMaxSteps,
		stepTimeout:   5 * time.Minute,
		toolTimeout:   agent.DefaultToolTimeout,
		contextBudget: agent.DefaultContextBudgetTokens,
	}
	positional := make([]string, 0, len(args))
	takeValue := func(name, inline string, i *int) (string, error) {
		if inline != "" {
			return inline, nil
		}
		if *i+1 >= len(args) {
			return "", fmt.Errorf("flag %s needs a value", name)
		}
		*i++
		return args[*i], nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			positional = append(positional, a)
			continue
		}
		name := a
		inline := ""
		if k, v, ok := strings.Cut(a, "="); ok {
			name, inline = k, v
		}
		boolValue := func(dst *bool) error {
			if inline == "" {
				*dst = true
				return nil
			}
			switch strings.ToLower(inline) {
			case "1", "true", "yes", "on":
				*dst = true
			case "0", "false", "no", "off":
				*dst = false
			default:
				return fmt.Errorf("flag %s: invalid boolean %q", name, inline)
			}
			return nil
		}
		parseDurationFlag := func(name, inline string, i *int, dst *time.Duration) error {
			v, err := takeValue(name, inline, i)
			if err != nil {
				return err
			}
			d, perr := time.ParseDuration(v)
			if perr != nil || d < 0 {
				return fmt.Errorf("flag %s: invalid duration %q", name, v)
			}
			*dst = d
			return nil
		}
		var err error
		switch name {
		case "--resume":
			err = boolValue(&opts.resume)
		case "--new":
			err = boolValue(&opts.newSession)
		case "--yes", "-y":
			err = boolValue(&opts.yes)
		case "--json":
			err = boolValue(&opts.asJSON)
		case "--quiet", "-q":
			err = boolValue(&opts.quiet)
		case "--help", "-h":
			opts.help = true
		case "--agent":
			opts.agent, err = takeValue(name, inline, &i)
		case "--session":
			opts.session, err = takeValue(name, inline, &i)
		case "--provider":
			opts.provider, err = takeValue(name, inline, &i)
		case "--model":
			opts.model, err = takeValue(name, inline, &i)
		case "--max-steps":
			var v string
			if v, err = takeValue(name, inline, &i); err == nil {
				n, perr := strconv.Atoi(v)
				if perr != nil || n <= 0 {
					err = fmt.Errorf("flag --max-steps: invalid number %q", v)
				} else {
					opts.maxSteps = n
					opts.maxStepsSet = true
				}
			}
		case "--max-cost":
			var v string
			if v, err = takeValue(name, inline, &i); err == nil {
				f, perr := strconv.ParseFloat(v, 64)
				if perr != nil || f < 0 {
					err = fmt.Errorf("flag --max-cost: invalid amount %q", v)
				} else {
					opts.maxCost = f
					opts.maxCostSet = true
				}
			}
		case "--max-cost-currency":
			var v string
			if v, err = takeValue(name, inline, &i); err == nil {
				code := strings.ToUpper(strings.TrimSpace(v))
				if !validCurrencyCode(code) {
					err = fmt.Errorf("flag --max-cost-currency: invalid currency code %q (want e.g. USD or CNY)", v)
				} else {
					opts.maxCostCurrency = code
				}
			}
		case "--timeout":
			err = parseDurationFlag(name, inline, &i, &opts.timeout)
		case "--step-timeout":
			if err = parseDurationFlag(name, inline, &i, &opts.stepTimeout); err == nil {
				opts.stepTimeoutSet = true
			}
		case "--tool-timeout":
			if err = parseDurationFlag(name, inline, &i, &opts.toolTimeout); err == nil {
				opts.toolTimeoutSet = true
			}
		case "--context-budget":
			var v string
			if v, err = takeValue(name, inline, &i); err == nil {
				n, perr := strconv.Atoi(v)
				if perr != nil || n < 0 {
					err = fmt.Errorf("flag --context-budget: invalid number %q", v)
				} else {
					opts.contextBudget = n
					opts.contextBudgetSet = true
				}
			}
		default:
			err = fmt.Errorf("unknown flag %s (see vivat agent --help; use -- before a prompt that starts with -)", name)
		}
		if err != nil {
			return opts, nil, err
		}
	}
	return opts, positional, nil
}
