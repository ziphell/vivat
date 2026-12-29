package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/vivat-ai/vivat/internal/agent"
	"github.com/vivat-ai/vivat/internal/agentspec"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/skill"
	"github.com/vivat-ai/vivat/internal/timefmt"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

// promptApprover asks the user to confirm paid/write tool calls. In
// non-interactive mode without --yes (denyAll) it always denies.
type promptApprover struct {
	reader  *bufio.Reader
	out     io.Writer
	auto    bool
	denyAll bool
}

func (p *promptApprover) Approve(_ context.Context, req agent.ApprovalRequest) bool {
	if p.auto {
		return true
	}
	if p.denyAll {
		fmt.Fprintf(p.out, "approval required for %s — stdin is not interactive; rerun with --yes to auto-approve\n", req.Tool)
		return false
	}
	kind := "write"
	if req.Kind == toolbox.KindSpend {
		kind = "spend"
	}
	fmt.Fprintf(p.out, "\napprove %s %s? [y/N/a=always] ", kind, req.Summary)
	line, err := p.reader.ReadString('\n')
	if err != nil && strings.TrimSpace(line) == "" {
		fmt.Fprintln(p.out)
		return false
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	case "a", "always":
		p.auto = true
		return true
	}
	return false
}

func stdinIsTTY() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func readLine(r *bufio.Reader) (string, bool) {
	line, err := r.ReadString('\n')
	line = strings.TrimRight(line, "\r\n")
	if err != nil && line == "" {
		return "", false
	}
	return line, true
}

func agentEmitter(e *env, asJSON, quiet bool) agent.Emitter {
	if asJSON {
		enc := json.NewEncoder(e.out)
		enc.SetEscapeHTML(false)
		return func(ev agent.Event) { _ = enc.Encode(ev) }
	}
	if quiet {
		return func(ev agent.Event) {
			if ev.Type == "error" {
				fmt.Fprintln(e.err, "error:", ev.Message)
			}
		}
	}
	return func(ev agent.Event) {
		switch ev.Type {
		case "tool_call":
			fmt.Fprintf(e.out, "→ %s %s\n", ev.Name, compactArgs(ev.Arguments))
		case "tool_result":
			status := "ok"
			if ev.IsError {
				status = "error"
			}
			fmt.Fprintf(e.out, "← %s %s %dms %s\n", ev.Name, status, ev.DurationMs, strings.ReplaceAll(truncateLine(ev.Content, 160), "\n", " "))
		case "error":
			fmt.Fprintln(e.out, "error:", ev.Message)
		case "retry":
			fmt.Fprintln(e.out, "!", ev.Message)
		case "compaction":
			fmt.Fprintln(e.out, "•", ev.Message)
		case "composition":
			fmt.Fprintln(e.out, "•", ev.Message)
		}
	}
}

func compactArgs(args map[string]any) string {
	if len(args) == 0 {
		return ""
	}
	data, err := json.Marshal(args)
	if err != nil {
		return ""
	}
	return truncateLine(string(data), 200)
}

func cmdAgent(e *env, args []string) int {
	opts, rest, perr := parseAgentArgs(args)
	if perr != nil {
		fmt.Fprintln(e.err, perr)
		printAgentUsage(e.err)
		return ExitUsage
	}
	if opts.help {
		printAgentUsage(e.out)
		return ExitOK
	}
	prompt := strings.TrimSpace(strings.Join(rest, " "))

	sessionFlag := &opts.session
	resume := &opts.resume
	newFlag := &opts.newSession
	provider := &opts.provider
	model := &opts.model
	timeout := &opts.timeout
	stepTimeout := &opts.stepTimeout
	yes := &opts.yes
	asJSON := &opts.asJSON
	quiet := &opts.quiet
	home := config.Home()
	tty := stdinIsTTY()
	if prompt == "" && !tty {
		if data, rerr := io.ReadAll(os.Stdin); rerr == nil {
			prompt = strings.TrimSpace(string(data))
		}
	}

	approvalOut := e.out
	if *asJSON {
		// Keep NDJSON on stdout clean: approval prompts go to stderr.
		approvalOut = e.err
	}
	approver := &promptApprover{reader: bufio.NewReader(os.Stdin), out: approvalOut}
	if *yes {
		approver.auto = true
	}
	if !tty && !*yes {
		approver.denyAll = true
	}

	var err error
	var session *agent.Session
	switch {
	case *sessionFlag != "":
		session, err = agent.LoadSession(home, *sessionFlag)
	case *resume && !*newFlag:
		latest := agent.LatestSession(home)
		if latest == "" {
			fmt.Fprintln(e.err, "no sessions to resume — run `vivat agent \"...\"` first")
			return ExitUsage
		}
		session, err = agent.LoadSession(home, latest)
	case *resume && *newFlag:
		session, err = agent.CreateSession(home)
	default:
		session, err = agent.CreateSession(home)
	}
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}

	emitter := agentEmitter(e, *asJSON, *quiet)
	// currentAgent is the explicit --agent / `/agent <id>` override. Empty
	// means: reuse the session's recorded composition (resume) or `default`.
	currentAgent := opts.agent
	runTurn := func(ctx context.Context, text string) (*agent.Result, error) {
		cfg, cerr := config.Load()
		if cerr != nil {
			return nil, cerr
		}
		resOpts := agentspec.ResolveOptions{Home: home, Surface: e.surface, Platform: "cli", Session: session}
		if *provider != "" {
			resOpts.Provider = *provider
		}
		if *model != "" {
			resOpts.Model = *model
		}
		if opts.maxStepsSet {
			resOpts.MaxSteps = opts.maxSteps
		}
		if opts.maxCostSet {
			v := opts.maxCost
			resOpts.MaxCost = &v
		}
		if opts.maxCostCurrency != "" {
			resOpts.MaxCostCurrency = opts.maxCostCurrency
		}
		if opts.stepTimeoutSet {
			resOpts.StepTimeout = *stepTimeout
		}
		if opts.toolTimeoutSet {
			resOpts.ToolTimeout = opts.toolTimeout
		}
		if opts.contextBudgetSet {
			resOpts.ContextBudgetTokens = opts.contextBudget
		}
		ref := strings.TrimSpace(currentAgent)
		if ref == "" {
			if comp, ok := session.LastComposition(); ok {
				ref = comp.Spec
				if resOpts.Surface == "" && comp.Surface != "" {
					resOpts.Surface = comp.Surface
				}
				if *provider == "" && *model == "" {
					resOpts.Provider = comp.Provider
					resOpts.Model = comp.Model
				}
			}
		}
		if ref == "" {
			ref = "default"
		}
		def, derr := agentspec.ResolveSpec(cfg, home, ref, resOpts)
		if derr != nil {
			return nil, derr
		}
		if _, added, rerr := session.RecordComposition(def.Summary, false); rerr != nil {
			return nil, rerr
		} else if added {
			emitter(agent.Event{Type: "composition", Message: fmt.Sprintf(
				"agent %s · %s/%s · %d tools · policy spend=%s write=%s · digest %s",
				def.SpecID, def.Provider, def.Model, len(def.Tools), def.Policy.Spend, def.Policy.Write, def.Summary.Digest)})
		}
		return agent.Run(ctx, agent.Options{Session: session, Definition: def, Approver: approver, Emit: emitter}, text)
	}

	// One-shot: prompt given on the command line (or piped on stdin).
	if prompt != "" {
		ctx := context.Background()
		if *timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, *timeout)
			defer cancel()
		}
		ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
		defer stop()
		res, rerr := runTurn(ctx, prompt)
		if rerr != nil {
			fmt.Fprintln(e.err, "error:", rerr)
			return ExitError
		}
		if !*asJSON {
			if strings.TrimSpace(res.Text) != "" {
				fmt.Fprintln(e.out, res.Text)
			}
			if !*quiet {
				fmt.Fprintf(e.out, "\nsession: %s · %d steps · %d tool calls · status %s%s%s\n",
					res.SessionID, res.Steps, res.ToolCalls, res.Status,
					usageFooter(res.Usage), reportFooter(res.ReportStatus))
			}
		}
		switch res.Status {
		case "timeout":
			return ExitTimeout
		case "interrupted":
			return ExitError
		}
		return ExitOK
	}

	if !tty {
		fmt.Fprintln(e.err, "usage: vivat agent \"<prompt>\" [flags]   (or run in a terminal for interactive mode)")
		return ExitUsage
	}

	// Interactive REPL.
	reader := bufio.NewReader(os.Stdin)
	approver.reader = reader
	fmt.Fprintf(e.out, "vivat agent · session %s · /help for commands, /quit to exit\n", session.ID)
	for {
		fmt.Fprint(e.out, "\nvivat> ")
		line, ok := readLine(reader)
		if !ok {
			fmt.Fprintln(e.out)
			break
		}
		// A trailing backslash continues the prompt on the next line.
		for strings.HasSuffix(line, "\\") {
			line = strings.TrimSuffix(line, "\\")
			fmt.Fprint(e.out, "..... ")
			next, nok := readLine(reader)
			if !nok {
				break
			}
			line = line + "\n" + next
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "/") {
			quit, handled := handleAgentSlash(line, &session, &provider, &model, &currentAgent, e, home, reader, approver, runTurn)
			if quit {
				break
			}
			if handled {
				continue
			}
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		if *timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, *timeout)
			defer cancel()
		}
		res, rerr := runTurn(ctx, line)
		stop()
		if rerr != nil {
			fmt.Fprintln(e.err, "error:", rerr)
			continue
		}
		if !*asJSON && strings.TrimSpace(res.Text) != "" {
			fmt.Fprintln(e.out, res.Text)
		}
		switch res.Status {
		case "interrupted":
			fmt.Fprintln(e.out, "(interrupted — session kept; continue with another message)")
		case "timeout":
			fmt.Fprintln(e.out, "(timed out — session kept; continue with another message)")
		}
	}
	return ExitOK
}

func usageFooter(usage map[string]any) string {
	if len(usage) == 0 {
		return ""
	}
	in, _ := usage["inputTokens"].(int64)
	out, _ := usage["outputTokens"].(int64)
	est, _ := usage["estimated"].(bool)
	suffix := ""
	if est {
		suffix = " (estimated)"
	}
	return fmt.Sprintf(" · tokens %d in / %d out%s", in, out, suffix)
}

func reportFooter(status string) string {
	if status == "" || status == "ok" {
		return ""
	}
	return " · report: " + status
}

type agentTurnFunc func(ctx context.Context, text string) (*agent.Result, error)

// handleAgentSlash runs one REPL slash command. It returns quit=true to leave
// the REPL and handled=false when the line is not a known command.
func handleAgentSlash(
	line string,
	session **agent.Session,
	provider, model **string,
	currentAgent *string,
	e *env,
	home string,
	reader *bufio.Reader,
	approver *promptApprover,
	runTurn agentTurnFunc,
) (quit bool, handled bool) {
	fields := strings.Fields(line)
	cmd := fields[0]
	arg := strings.TrimSpace(strings.TrimPrefix(line, cmd))

	switch {
	case cmd == "/quit" || cmd == "/exit":
		return true, true
	case cmd == "/help":
		fmt.Fprint(e.out, `/help              show this help
/quit              exit
\\ (line end)       continue on the next line (multi-line prompt)
/new               start a new session
/resume [id]       resume a session (lists sessions without an id)
/session           show current session info
/tree              show the active conversation path
/fork [entryId]    create a new session from the active path up to entryId
/clone             duplicate the active path into a new session
/agent [id]        show the current agent composition or switch agent definition for the next prompt
/model [p/m]       show or switch the text model for this REPL
/skills            list the skill catalog
/skill:<name>      load a skill and send its instructions as the prompt
/memory            show MEMORY.md and USER.md
/reload            (memory and skills are re-read at each new prompt)
`)
		return false, true
	case cmd == "/new":
		s, err := agent.CreateSession(home)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return false, true
		}
		*session = s
		*currentAgent = ""
		fmt.Fprintf(e.out, "new session %s\n", s.ID)
		return false, true
	case cmd == "/resume":
		if arg == "" {
			list, err := agent.ListSessions(home)
			if err != nil {
				fmt.Fprintln(e.err, err)
				return false, true
			}
			for _, s := range list {
				fmt.Fprintf(e.out, "%s  %s  %s\n", s.ID, timefmt.Short(s.UpdatedAt), s.Title)
			}
			fmt.Fprintln(e.out, "use /resume <id>")
			return false, true
		}
		s, err := agent.LoadSession(home, arg)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return false, true
		}
		*session = s
		*currentAgent = ""
		fmt.Fprintf(e.out, "resumed session %s (%d entries)\n", s.ID, len(s.Entries))
		return false, true
	case cmd == "/session":
		fmt.Fprintf(e.out, "session %s · %d entries · %s\n", (*session).ID, len((*session).Entries), (*session).Path)
		if **provider != "" || **model != "" {
			fmt.Fprintf(e.out, "model override: %s/%s\n", **provider, **model)
		} else {
			fmt.Fprintln(e.out, "model: config default (models.defaults.text)")
		}
		return false, true
	case cmd == "/tree":
		for _, en := range (*session).ActivePath() {
			fmt.Fprintln(e.out, formatEntryLine(en))
		}
		return false, true
	case cmd == "/fork":
		forked, err := agent.ForkSession(home, (*session).ID, arg)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return false, true
		}
		*session = forked
		*currentAgent = ""
		fmt.Fprintf(e.out, "forked into %s (%d entries)\n", forked.ID, len(forked.Entries))
		return false, true
	case cmd == "/clone":
		cloned, err := agent.CloneSession(home, (*session).ID)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return false, true
		}
		*session = cloned
		*currentAgent = ""
		fmt.Fprintf(e.out, "cloned into %s (%d entries)\n", cloned.ID, len(cloned.Entries))
		return false, true
	case cmd == "/agent":
		if arg == "" {
			if comp, ok := (*session).LastComposition(); ok {
				fmt.Fprintf(e.out, "agent %s · %s/%s · %d tools · surface %s · policy spend=%s write=%s · digest %s\n",
					comp.Spec, comp.Provider, comp.Model, len(comp.Tools), comp.Surface, comp.Policy.Spend, comp.Policy.Write, comp.Digest)
			} else if *currentAgent != "" {
				fmt.Fprintf(e.out, "agent override: %s\n", *currentAgent)
			} else {
				fmt.Fprintln(e.out, "agent: default (resolved per prompt; /agent <id> switches, see `vivat agents ls`)")
			}
			return false, true
		}
		if _, _, _, _, lerr := agentspec.LoadMerged(home, arg); lerr != nil {
			fmt.Fprintln(e.err, lerr)
			return false, true
		}
		*currentAgent = arg
		fmt.Fprintf(e.out, "agent for this REPL: %s (takes effect on the next prompt)\n", arg)
		return false, true
	case cmd == "/model":
		if arg == "" {
			fmt.Fprintf(e.out, "model override: %s/%s (empty = config default)\n", **provider, **model)
			return false, true
		}
		if pf, mf, ok := strings.Cut(arg, "/"); ok {
			**provider = pf
			**model = mf
		} else {
			**provider = ""
			**model = arg
		}
		fmt.Fprintf(e.out, "model for this REPL: %s/%s\n", **provider, **model)
		return false, true
	case cmd == "/skills":
		for _, s := range skill.List(home) {
			fmt.Fprintf(e.out, "%-22s %-8s %s\n", s.Name, s.Source, s.Description)
		}
		return false, true
	case strings.HasPrefix(cmd, "/skill:"):
		name := strings.TrimPrefix(cmd, "/skill:")
		sk, err := skill.Load(home, name)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return false, true
		}
		prompt := "Follow the skill '" + sk.Name + "' for this task:\n\n" + sk.Body
		if arg != "" {
			prompt += "\n\nTask: " + arg
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		res, rerr := runTurn(ctx, prompt)
		stop()
		if rerr != nil {
			fmt.Fprintln(e.err, "error:", rerr)
			return false, true
		}
		if strings.TrimSpace(res.Text) != "" {
			fmt.Fprintln(e.out, res.Text)
		}
		return false, true
	case cmd == "/memory":
		memory, user := agent.ReadMemory(home)
		fmt.Fprintf(e.out, "MEMORY.md (%d/%d chars)\n%s\nUSER.md (%d/%d chars)\n%s\n",
			len([]rune(strings.TrimSpace(memory))), agent.MaxMemoryRunes, memory,
			len([]rune(strings.TrimSpace(user))), agent.MaxUserRunes, user)
		return false, true
	case cmd == "/reload":
		fmt.Fprintln(e.out, "memory and skills are re-read at the start of every new prompt — nothing cached to reload")
		return false, true
	case cmd == "/compact":
		fmt.Fprintln(e.out, "/compact is not available yet (context compaction lands in a later release)")
		return false, true
	}
	_ = reader
	_ = approver
	return false, false
}
