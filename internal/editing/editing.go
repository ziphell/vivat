// Package editing implements vivat_editing: a bounded, tool-wrapped timeline
// editing workflow. One call runs an internal LLM loop over a fixed allowlist
// of in-process timeline tools (create/read/ops/apply/check/refs/at/grep),
// edits an existing timeline or creates a new timeline inside an existing
// project, applies edits atomically through timeline.ApplyWithOptions and
// verifies with timeline.CheckFile. There is no shell, no external memory and
// no session runtime; continuation uses the shared immutable llmthread store.
package editing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/timeline"
)

const (
	// DefaultMaxSteps is the default model-call budget for one editing call.
	DefaultMaxSteps = 8
	// MaxStepsCeiling is the hard ceiling for model-call steps.
	MaxStepsCeiling = 16
	// DefaultTimeout is the default per-call timeout bound.
	DefaultTimeout = 30 * time.Minute
	// EngineName is written into llmthread manifests for this workflow.
	EngineName = "vivat-editing"
	// ThreadPrefix is the handle prefix for editing threads.
	ThreadPrefix = "edt"

	maxStateChars       = 18000
	maxObservationChars = 12000
	maxTranscriptChars  = 24000
	maxDiffChars        = 4000
)

// Options configures one editing call.
type Options struct {
	Prompt   string
	Path     string   // existing timeline path/dir, project/timeline ref, unique timeline id/name, or project name
	Project  string   // existing project name/id; with Timeline (existing or new) or alone (model creates a new timeline)
	Timeline string   // timeline id/name inside Project; if absent in that project, a new timeline is created with this name
	Media    []string // media references (asset:<id> or local path) exposed to the loop as editing material
	Session  string   // existing editing session id to continue (appends to its session.jsonl), or empty for a new session
	Thread   string   // deprecated alias of Session

	// Width/Height/FPS are defaults used when this call creates a new timeline
	// (project + missing Timeline, or the timeline_create tool called with no args).
	Width  int
	Height int
	FPS    float64

	Provider string
	Model    string
	MaxSteps int
	Timeout  time.Duration
	Progress func(stage string)
}

type mediaInput struct {
	Ref       string         `json:"ref"`
	Path      string         `json:"path,omitempty"`
	MediaType string         `json:"mediaType,omitempty"`
	Mime      string         `json:"mime,omitempty"`
	Size      int64          `json:"size,omitempty"`
	Probe     map[string]any `json:"probe,omitempty"`
}

// Step records one internal loop step (tool call, final reply or invalid reply).
type Step struct {
	Index    int    `json:"index"`
	Kind     string `json:"kind"` // tool | final | invalid
	Tool     string `json:"tool,omitempty"`
	OK       bool   `json:"ok"`
	Summary  string `json:"summary,omitempty"`
	Error    string `json:"error,omitempty"`
	Revision int    `json:"revision,omitempty"`
}

// Result is the outcome of one editing call.
type Result struct {
	OK             bool                             `json:"ok"`
	Status         string                           `json:"status"` // succeeded | max_steps | check_failed | no_timeline
	Session        string                           `json:"session,omitempty"`
	Thread         string                           `json:"thread,omitempty"`
	ParentThread   string                           `json:"parentThread,omitempty"`
	Summary        string                           `json:"summary,omitempty"`
	Provider       string                           `json:"provider,omitempty"`
	Model          string                           `json:"model,omitempty"`
	Path           string                           `json:"path,omitempty"`
	Project        string                           `json:"project,omitempty"`
	Timeline       string                           `json:"timeline,omitempty"`
	TimelineID     string                           `json:"timelineId,omitempty"`
	Created        bool                             `json:"created,omitempty"`
	Revision       int                              `json:"revision"`
	Applied        int                              `json:"applied,omitempty"`
	Steps          []Step                           `json:"steps,omitempty"`
	Checks         *timeline.CheckReport            `json:"checks,omitempty"`
	TimelineChecks map[string]*timeline.CheckReport `json:"timelineChecks,omitempty"`
	Exports        []assets.Asset                   `json:"exports,omitempty"`
	Usage          []map[string]any                 `json:"usage,omitempty"`
	ModelCalls     int                              `json:"modelCalls,omitempty"`
	Error          string                           `json:"error,omitempty"`
}

type historyTurn struct {
	Question string
	Answer   string
}

type loopState struct {
	ctx              context.Context
	cfg              *config.Config
	target           string
	projectName      string
	projectRoot      string
	timelineName     string
	timelineID       string
	createOpts       project.CreateOptions
	media            []mediaInput
	created          bool
	provider         string
	model            string
	timeout          time.Duration
	progress         func(string)
	applied          int
	steps            []Step
	usage            []map[string]any
	exports          []assets.Asset
	calls            int
	checks           *timeline.CheckReport
	checksByTimeline map[string]*timeline.CheckReport
	dirty            map[string]bool
	lastApplyStep    int
	lastCheckStep    int
}

// Run executes one editing call (fresh or session continuation).
func Run(ctx context.Context, cfg *config.Config, opts Options) (*Result, error) {
	if cfg == nil {
		cfg = &config.Config{}
	}
	progress := func(stage string) {
		if opts.Progress != nil {
			opts.Progress(stage)
		}
	}
	if strings.TrimSpace(opts.Prompt) == "" {
		return nil, fmt.Errorf("prompt is required")
	}
	if opts.MaxSteps <= 0 {
		opts.MaxSteps = DefaultMaxSteps
	}
	if opts.MaxSteps > MaxStepsCeiling {
		opts.MaxSteps = MaxStepsCeiling
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, opts.Timeout*time.Duration(opts.MaxSteps))
	defer cancel()

	sessionID := strings.TrimSpace(opts.Session)
	if sessionID == "" {
		sessionID = strings.TrimSpace(opts.Thread)
	}
	var sess *SessionData
	var tgt editTarget
	var media []mediaInput
	var history []historyTurn
	var sessionProvider, sessionModel string
	if sessionID != "" {
		sd, err := LoadSession(sessionID)
		if err != nil {
			return nil, err
		}
		if sd.Engine != "" && sd.Engine != EngineName {
			return nil, fmt.Errorf("session %q belongs to %s, not %s; start a new call without session", sessionID, sd.Engine, EngineName)
		}
		sess = sd
		tgt = editTarget{path: sd.Path, projectName: sd.Project, projectRoot: sd.ProjectRoot, timelineName: sd.Timeline, timelineID: sd.TimelineID}
		media = append(media, sd.Media...)
		sessionProvider, sessionModel = sd.Provider, sd.Model
		for _, t := range sd.Turns {
			if strings.TrimSpace(t.Prompt) != "" || strings.TrimSpace(t.Answer) != "" {
				history = append(history, historyTurn{Question: t.Prompt, Answer: t.Answer})
			}
		}
		if strings.TrimSpace(tgt.projectRoot) == "" && strings.TrimSpace(tgt.projectName) != "" {
			if p, perr := project.ResolveStoredProject(tgt.projectName); perr == nil {
				tgt.projectRoot, tgt.projectName = p.Root, p.Manifest.Name
			}
		}
		if strings.TrimSpace(tgt.projectRoot) == "" {
			return nil, fmt.Errorf("session %q has no owning project; editing sessions belong to a project", sessionID)
		}
		if p, perr := project.Load(tgt.projectRoot); perr == nil {
			activeOK := false
			if tgt.timelineID != "" {
				if _, terr := p.Timeline(tgt.timelineID); terr == nil {
					activeOK = true
				}
			}
			if !activeOK && strings.TrimSpace(tgt.path) != "" {
				if resolved, terr := project.ResolveTimelineByPath(tgt.path); terr == nil && samePath(resolved.Project.Root, tgt.projectRoot) {
					tgt = editTargetFromProjectTimeline(resolved)
					activeOK = true
				}
			}
			if !activeOK {
				if ref, terr := p.Timeline(p.DefaultTimelineID()); terr == nil {
					tgt = editTarget{path: absPath(ref.SourcePath), projectName: p.Manifest.Name, projectRoot: p.Root, timelineName: ref.Entry.Name, timelineID: ref.Entry.ID}
				}
			}
		}
		// Project is fixed for a session; an explicit project/path/timeline may
		// switch the active timeline inside the same project.
		hasTimelineArg := strings.TrimSpace(opts.Path) != "" || strings.TrimSpace(opts.Timeline) != ""
		if hasTimelineArg {
			t2, rerr := resolveInitialTarget(opts)
			if rerr != nil {
				return nil, rerr
			}
			if !samePath(t2.projectRoot, tgt.projectRoot) {
				return nil, fmt.Errorf("project is fixed for a session (%s) and cannot change mid-session; start a new call without session", tgt.projectRoot)
			}
			t2.created = t2.created || tgt.created
			tgt = t2
		} else if strings.TrimSpace(opts.Project) != "" {
			p2, perr := project.ResolveStoredProject(opts.Project)
			if perr != nil {
				return nil, perr
			}
			if !samePath(p2.Root, tgt.projectRoot) {
				return nil, fmt.Errorf("project is fixed for a session (%s) and cannot change mid-session; start a new call without session", tgt.projectRoot)
			}
		}
		if len(opts.Media) > 0 {
			incoming, merr := resolveMedia(opts.Media)
			if merr != nil {
				return nil, merr
			}
			media = mergeMedia(media, incoming)
		}
	} else {
		sessionID = newSessionID()
		var rerr error
		tgt, rerr = resolveInitialTarget(opts)
		if rerr != nil {
			return nil, rerr
		}
		incoming, merr := resolveMedia(opts.Media)
		if merr != nil {
			return nil, merr
		}
		media = incoming
	}

	providerFlag, modelFlag := strings.TrimSpace(opts.Provider), strings.TrimSpace(opts.Model)
	if providerFlag == "" && modelFlag == "" {
		providerFlag, modelFlag = sessionProvider, sessionModel
	}
	providerID, modelID, err := resolveTargetModel(cfg, providerFlag, modelFlag)
	if err != nil {
		return nil, err
	}
	if sessionProvider != "" && sessionModel != "" && (providerID != sessionProvider || modelID != sessionModel) {
		return nil, fmt.Errorf("model is fixed for a session (%s/%s) and cannot change mid-session; leave provider/model out on the follow-up, or start a new call without session", sessionProvider, sessionModel)
	}

	writer, werr := openSessionWriter(sessionID, tgt.projectRoot)
	if werr != nil {
		return nil, fmt.Errorf("open session: %w", werr)
	}
	defer writer.close()
	if sess == nil {
		if err := writer.append(SessionEvent{Type: "meta", Version: 1, ID: sessionID, Engine: EngineName, At: nowISO()}); err != nil {
			return nil, fmt.Errorf("write session: %w", err)
		}
	}

	res := &Result{
		Session: sessionID, Thread: sessionID,
		Provider: providerID, Model: modelID, Path: tgt.path,
		Project: tgt.projectName, Timeline: tgt.timelineName, TimelineID: tgt.timelineID, Created: tgt.created,
	}
	if tgt.path != "" {
		if rev, ok := fileRevision(tgt.path); ok {
			res.Revision = rev
		}
	}
	st := &loopState{
		ctx: runCtx, cfg: cfg, target: tgt.path, projectName: tgt.projectName, projectRoot: tgt.projectRoot,
		timelineName: tgt.timelineName, timelineID: tgt.timelineID,
		createOpts: project.CreateOptions{Width: opts.Width, Height: opts.Height, FPS: opts.FPS},
		media:      media, created: tgt.created,
		checksByTimeline: map[string]*timeline.CheckReport{}, dirty: map[string]bool{},
		provider: providerID, model: modelID,
		timeout: opts.Timeout, progress: progress,
		lastApplyStep: -1, lastCheckStep: -1,
	}
	turnID := newTurnID()
	if err := writer.append(SessionEvent{
		Type: "turn", TurnID: turnID, At: nowISO(), Role: "user", Content: opts.Prompt,
		Provider: providerID, Model: modelID, Project: st.projectName, ProjectRoot: st.projectRoot,
		Timeline: st.timelineName, TimelineID: st.timelineID, Path: st.target, Media: st.media,
	}); err != nil {
		return res, fmt.Errorf("write session: %w", err)
	}
	writeStep := func(stepRec Step, args map[string]any, result string) error {
		return writer.append(SessionEvent{
			Type: "step", TurnID: turnID, At: nowISO(), Index: stepRec.Index, Kind: stepRec.Kind, Tool: stepRec.Tool,
			OK: stepRec.OK, Summary: stepRec.Summary, Error: stepRec.Error, Revision: stepRec.Revision,
			Args: args, Result: result, Provider: providerID, Model: modelID,
			Project: st.projectName, ProjectRoot: st.projectRoot, Timeline: st.timelineName, TimelineID: st.timelineID, Path: st.target,
		})
	}
	writeAssistant := func(answerText string) error {
		return writer.append(SessionEvent{
			Type: "assistant", TurnID: turnID, At: nowISO(), Role: "assistant", Content: answerText,
			Status: res.Status, OK: res.OK, Error: res.Error, Provider: providerID, Model: modelID,
			Project: st.projectName, ProjectRoot: st.projectRoot, Timeline: st.timelineName, TimelineID: st.timelineID, Path: st.target,
			Revision: res.Revision, Created: st.created, Applied: st.applied, Media: st.media,
			Checks: res.Checks, TimelineChecks: res.TimelineChecks, Exports: st.exports, Usage: st.usage,
		})
	}

	// State goes into the initial user prompt so the model starts from the
	// current revision without spending a step.
	stateJSON := ""
	if tgt.path != "" {
		var serr error
		stateJSON, serr = stateJSONForPrompt(tgt.path)
		if serr != nil {
			return res, serr
		}
	}
	transcript := make([]string, 0, opts.MaxSteps)
	finished := false
	var finalSummary string

	for step := 1; step <= opts.MaxSteps; step++ {
		if err := runCtx.Err(); err != nil {
			res.Status, res.Error = "failed", err.Error()
			syncResult(res, st)
			_ = writeAssistant(err.Error())
			return res, err
		}
		progress(fmt.Sprintf("editing step %d/%d", step, opts.MaxSteps))
		instructions := buildSystemPrompt()
		timelinesJSON := timelineListJSON(st.projectRoot, st.timelineID)
		userPrompt := buildUserPrompt(history, opts.Prompt, st.projectName, st.target, st.media, timelinesJSON, stateJSON, transcript)
		vl, verr := gen.Run(runCtx, cfg, gen.Request{
			Capability:   protocol.CapabilityText,
			ProviderID:   providerID,
			Model:        modelID,
			Prompt:       userPrompt,
			Instructions: instructions,
			NoAssets:     true,
			Timeout:      opts.Timeout,
		})
		st.calls++
		if vl != nil {
			if len(vl.Usage) > 0 {
				st.usage = append(st.usage, vl.Usage)
			} else if vl.Job != nil && len(vl.Job.Usage) > 0 {
				st.usage = append(st.usage, vl.Job.Usage)
			}
		}
		if verr != nil {
			res.Status = "failed"
			res.Error = verr.Error()
			syncResult(res, st)
			_ = writeAssistant(verr.Error())
			return res, verr
		}
		text := ""
		if vl != nil {
			text = strings.TrimSpace(vl.Text)
		}
		reply, perr := parseModelReply(text)
		if perr != nil {
			stepRec := Step{Index: step, Kind: "invalid", OK: false, Error: perr.Error()}
			st.steps = append(st.steps, stepRec)
			if err := writeStep(stepRec, nil, ""); err != nil {
				return res, err
			}
			appendTranscript(&transcript, fmt.Sprintf("Step %d:\nAssistant response was not a valid JSON command: %s\nExpected exactly one JSON object: {\"tool\":\"<name>\",\"args\":{...}} or {\"final\":{\"summary\":\"...\"}}.", step, truncateOneLine(text, 400)))
			continue
		}
		if reply.Final != nil {
			finalSummary = strings.TrimSpace(reply.Final.Summary)
			if st.target == "" {
				if step < opts.MaxSteps {
					stepRec := Step{Index: step, Kind: "final", OK: false, Summary: finalSummary, Error: "no timeline exists yet"}
					st.steps = append(st.steps, stepRec)
					if err := writeStep(stepRec, nil, ""); err != nil {
						return res, err
					}
					appendTranscript(&transcript, fmt.Sprintf("Step %d:\nAssistant tried to finish, but no timeline exists yet in this project. Call timeline_create first to create a timeline, then edit it.", step))
					finalSummary = ""
					continue
				}
				stepRec := Step{Index: step, Kind: "final", OK: false, Summary: finalSummary, Error: "no timeline exists yet"}
				st.steps = append(st.steps, stepRec)
				if err := writeStep(stepRec, nil, ""); err != nil {
					return res, err
				}
				finished = true
				break
			}
			// Auto-verify every timeline edited in this session that was not checked
			// since its last apply/creation (a project session can touch multiple
			// timelines; validation must cover all of them, not only the active one).
			if len(st.dirty) > 0 {
				progress(fmt.Sprintf("checking %d timeline(s)", len(st.dirty)))
				st.lastCheckStep = step
				paths := make([]string, 0, len(st.dirty))
				for p := range st.dirty {
					paths = append(paths, p)
				}
				sort.Strings(paths)
				for _, p := range paths {
					rep := timeline.CheckFile(p)
					st.checksByTimeline[p] = rep
					st.checks = rep
					delete(st.dirty, p)
				}
			}
			// Any edited timeline whose last check is failing blocks finishing;
			// feed all failing timelines back for a bounded repair attempt.
			failed := map[string]any{}
			for p, rep := range st.checksByTimeline {
				if rep == nil || rep.OK {
					continue
				}
				name := timelineNameForPath(st.projectRoot, p)
				if name == "" {
					name = filepath.Base(filepath.Dir(p))
				}
				failed[name] = rep
			}
			if len(failed) > 0 && step < opts.MaxSteps {
				stepRec := Step{Index: step, Kind: "final", OK: false, Summary: finalSummary, Error: "timeline check reported errors"}
				st.steps = append(st.steps, stepRec)
				if err := writeStep(stepRec, nil, mustJSON(failed)); err != nil {
					return res, err
				}
				appendTranscript(&transcript, fmt.Sprintf("Step %d:\nAssistant tried to finish, but timeline check reported errors on timeline(s):\n%s\nFix the errors with the edit tools or revise the timelines before finishing.", step, mustJSON(failed)))
				finalSummary = ""
				continue
			}
			stepRec := Step{Index: step, Kind: "final", OK: true, Summary: finalSummary}
			st.steps = append(st.steps, stepRec)
			if err := writeStep(stepRec, nil, ""); err != nil {
				return res, err
			}
			finished = true
			break
		}
		tool := strings.TrimSpace(reply.Tool)
		if tool == "" {
			stepRec := Step{Index: step, Kind: "invalid", OK: false, Error: "response has neither tool nor final"}
			st.steps = append(st.steps, stepRec)
			if err := writeStep(stepRec, nil, ""); err != nil {
				return res, err
			}
			appendTranscript(&transcript, fmt.Sprintf("Step %d:\nAssistant response is missing \"tool\" or \"final\".", step))
			continue
		}
		argsPreview, _ := json.Marshal(reply.Args)
		prevTarget := st.target
		progress(fmt.Sprintf("editing step %d/%d: %s", step, opts.MaxSteps, tool))
		outcome, terr := st.execTool(tool, reply.Args)
		stepRec := Step{Index: step, Kind: "tool", Tool: tool, OK: outcome.ok}
		if outcome.ok {
			stepRec.Summary = outcome.summary
			stepRec.Revision = outcome.revision
			if st.target != prevTarget && st.target != "" {
				stateJSON, _ = stateJSONForPrompt(st.target)
				if rev, ok := fileRevision(st.target); ok {
					res.Revision = rev
				}
			} else if outcome.revision > 0 {
				res.Revision = outcome.revision
			}
			if outcome.applied > 0 {
				st.applied += outcome.applied
				st.lastApplyStep = step
				if outcome.timelinePath != "" {
					st.dirty[outcome.timelinePath] = true
				}
				stateJSON, _ = stateJSONForPrompt(st.target)
				if rev, ok := fileRevision(st.target); ok {
					res.Revision = rev
				}
			}
			if outcome.createdTimeline && outcome.timelinePath != "" {
				st.dirty[outcome.timelinePath] = true
			}
			if len(outcome.exportAssets) > 0 {
				st.exports = append(st.exports, outcome.exportAssets...)
			}
			if outcome.check != nil && outcome.timelinePath != "" {
				st.checksByTimeline[outcome.timelinePath] = outcome.check
				delete(st.dirty, outcome.timelinePath)
				st.checks = outcome.check
				st.lastCheckStep = step
			}
		} else {
			stepRec.Error = outcome.errText()
		}
		st.steps = append(st.steps, stepRec)
		resultText := outcome.observation()
		if terr != nil {
			resultText = mustJSON(map[string]any{"ok": false, "error": terr.Error()})
		}
		if err := writeStep(stepRec, reply.Args, resultText); err != nil {
			return res, err
		}
		entry := fmt.Sprintf("Step %d:\nAssistant: %s\nTool %s result: %s", step, truncateText(string(argsPreview), 3000), tool, resultText)
		appendTranscript(&transcript, entry)
	}

	syncResult(res, st)
	res.Summary = finalSummary
	if finished && st.target == "" {
		res.OK = false
		res.Status = "no_timeline"
		if res.Error == "" {
			res.Error = "no timeline was created; call again with project and prompt to create one"
		}
	} else if finished && len(st.dirty) == 0 && allChecksOK(st.checksByTimeline) {
		res.OK = true
		res.Status = "succeeded"
	} else if finished {
		res.OK = false
		res.Status = "check_failed"
		if res.Error == "" {
			res.Error = "timeline check reported errors after editing"
		}
	} else {
		res.OK = false
		res.Status = "max_steps"
		if res.Error == "" {
			res.Error = fmt.Sprintf("stopped after %d steps without a final answer", opts.MaxSteps)
		}
	}
	answer := finalSummary
	if !finished {
		answer = fmt.Sprintf("Status: %s. %s", res.Status, res.Error)
	} else if !res.OK && st.checks != nil {
		answer = fmt.Sprintf("%s\nTimeline check reported errors.", finalSummary)
	} else if !res.OK && strings.TrimSpace(answer) == "" {
		answer = res.Error
	}
	if err := writeAssistant(answer); err != nil {
		return res, err
	}
	return res, nil
}

func allChecksOK(checks map[string]*timeline.CheckReport) bool {
	for _, rep := range checks {
		if rep != nil && !rep.OK {
			return false
		}
	}
	return true
}

func timelineNameForPath(projectRoot, path string) string {
	if projectRoot == "" || path == "" {
		return ""
	}
	p, err := project.Load(projectRoot)
	if err != nil {
		return ""
	}
	for _, e := range p.Manifest.Timelines {
		src, serr := p.Timeline(e.ID)
		if serr == nil && samePath(src.SourcePath, path) {
			return e.Name
		}
	}
	return ""
}

func syncResult(res *Result, st *loopState) {
	res.Steps = append([]Step{}, st.steps...)
	res.Usage = append([]map[string]any{}, st.usage...)
	res.ModelCalls = st.calls
	if len(st.exports) > 0 {
		res.Exports = append([]assets.Asset{}, st.exports...)
	}
	res.Applied = st.applied
	res.Path = st.target
	res.Project = st.projectName
	res.Timeline = st.timelineName
	res.TimelineID = st.timelineID
	res.Created = st.created
	if st.checks != nil {
		cp := *st.checks
		if len(cp.Issues) > 50 {
			cp.Issues = cp.Issues[:50]
		}
		res.Checks = &cp
	}
	if len(st.checksByTimeline) > 0 {
		res.TimelineChecks = map[string]*timeline.CheckReport{}
		for path, rep := range st.checksByTimeline {
			if rep == nil {
				continue
			}
			name := timelineNameForPath(st.projectRoot, path)
			if name == "" {
				name = path
			}
			cp := *rep
			if len(cp.Issues) > 50 {
				cp.Issues = cp.Issues[:50]
			}
			res.TimelineChecks[name] = &cp
		}
	}
	if st.target != "" {
		if rev, ok := fileRevision(st.target); ok {
			res.Revision = rev
		}
	}
}

type modelReply struct {
	Tool  string         `json:"tool"`
	Args  map[string]any `json:"args"`
	Final *finalReply    `json:"final"`
}

type finalReply struct {
	Summary string `json:"summary"`
}

func parseModelReply(text string) (*modelReply, error) {
	raw, err := extractJSONObject(text)
	if err != nil {
		return nil, err
	}
	var probe struct {
		Tool  string          `json:"tool"`
		Args  map[string]any  `json:"args"`
		Final json.RawMessage `json:"final"`
	}
	if err := json.Unmarshal([]byte(raw), &probe); err != nil {
		return nil, fmt.Errorf("invalid JSON command: %w", err)
	}
	if len(probe.Final) > 0 && string(probe.Final) != "null" {
		var fr finalReply
		if err := json.Unmarshal(probe.Final, &fr); err != nil {
			// Allow "final": "summary text" as a tolerant fallback.
			var s string
			if jerr := json.Unmarshal(probe.Final, &s); jerr == nil {
				fr.Summary = s
			} else {
				return nil, fmt.Errorf("invalid final object: %w", err)
			}
		}
		return &modelReply{Final: &fr}, nil
	}
	if strings.TrimSpace(probe.Tool) == "" {
		return nil, fmt.Errorf("JSON command has neither tool nor final")
	}
	args := probe.Args
	if args == nil {
		args = map[string]any{}
	}
	return &modelReply{Tool: probe.Tool, Args: args}, nil
}

func extractJSONObject(text string) (string, error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return "", fmt.Errorf("empty model response")
	}
	if strings.HasPrefix(s, "```") {
		if i := strings.Index(s, "\n"); i >= 0 {
			s = s[i+1:]
		}
		if j := strings.LastIndex(s, "```"); j >= 0 {
			s = s[:j]
		}
		s = strings.TrimSpace(s)
	}
	start := strings.IndexByte(s, '{')
	if start < 0 {
		return "", fmt.Errorf("model response does not contain a JSON object")
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1], nil
			}
		}
	}
	return "", fmt.Errorf("model response contains an incomplete JSON object")
}

func buildUserPrompt(history []historyTurn, task, projectName, target string, media []mediaInput, timelinesJSON, stateJSON string, transcript []string) string {
	var b strings.Builder
	if len(history) > 0 {
		b.WriteString("Earlier in this thread:\n")
		for _, turn := range history {
			fmt.Fprintf(&b, "Q: %s\nA: %s\n\n", strings.TrimSpace(turn.Question), strings.TrimSpace(turn.Answer))
		}
	}
	fmt.Fprintf(&b, "Task:\n%s\n\n", strings.TrimSpace(task))
	if projectName != "" {
		fmt.Fprintf(&b, "Project: %s\n\n", projectName)
	}
	if timelinesJSON != "" {
		b.WriteString("Timelines in this project (JSON; \"active\" marks the current active timeline; pass \"timeline\":\"<id|name>\" to a timeline tool to switch):\n")
		b.WriteString(timelinesJSON)
		b.WriteString("\n\n")
	}
	if len(media) > 0 {
		b.WriteString("Provided media (use ref as clip src in timeline_apply; metadata from local probe; stills need an explicit for duration):\n")
		b.WriteString(truncateText(mustJSON(media), 8000))
		b.WriteString("\n\n")
	}
	if target != "" {
		fmt.Fprintf(&b, "Timeline target: %s\n\n", target)
		b.WriteString("Current timeline state (JSON):\n")
		if len(stateJSON) > maxStateChars {
			b.WriteString(truncateText(stateJSON, maxStateChars))
			b.WriteString("\n(state was truncated for length; call timeline_state with track/kind/from/to/limit to inspect the rest — revision is near the start of the JSON above)")
		} else {
			b.WriteString(stateJSON)
		}
		b.WriteString("\n")
	} else {
		b.WriteString("No timeline exists yet in this project. Call timeline_create first to create a new timeline (you choose its name and optional width/height/fps), then edit it.\n")
	}
	if len(transcript) > 0 {
		b.WriteString("\nSteps so far:\n")
		b.WriteString(truncateHeadJoin(transcript, maxTranscriptChars))
		b.WriteString("\n")
	}
	b.WriteString("\nRespond with exactly one JSON object: {\"tool\":\"<name>\",\"args\":{...}} or {\"final\":{\"summary\":\"...\"}}.")
	return b.String()
}

func appendTranscript(transcript *[]string, entry string) {
	*transcript = append(*transcript, entry)
	// Keep the tail of the transcript if it grows past the budget.
	total := 0
	for _, e := range *transcript {
		total += len(e)
	}
	for total > maxTranscriptChars && len(*transcript) > 1 {
		total -= len((*transcript)[0])
		*transcript = (*transcript)[1:]
	}
}

func truncateHeadJoin(parts []string, max int) string {
	if len(parts) == 0 {
		return ""
	}
	var b strings.Builder
	for i, p := range parts {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(p)
	}
	s := b.String()
	if len(s) <= max {
		return s
	}
	// Keep the most recent steps (tail).
	return "…(earlier steps omitted)…\n" + s[len(s)-max:]
}

func truncateText(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

func truncateOneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	rs := []rune(s)
	if max > 0 && len(rs) > max {
		return string(rs[:max]) + "…"
	}
	return s
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"ok":false,"error":"json marshal failed"}`
	}
	return string(b)
}

func stateJSONForPrompt(target string) (string, error) {
	doc, warnings, err := timeline.Load(target)
	if err != nil {
		return "", err
	}
	sum, serr := doc.SummaryWithOptions(timeline.SummaryOptions{})
	if serr != nil {
		return "", serr
	}
	fields := map[string]any{}
	raw, _ := json.Marshal(sum)
	_ = json.Unmarshal(raw, &fields)
	if len(warnings) > 0 {
		fields["warnings"] = warnings
	}
	b, _ := json.Marshal(fields)
	return string(b), nil
}

func fileRevision(target string) (int, bool) {
	doc, _, err := timeline.Load(target)
	if err != nil {
		return 0, false
	}
	return doc.Revision, true
}

func samePath(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb))
}

type editTarget struct {
	path         string
	projectName  string
	projectRoot  string
	timelineName string
	timelineID   string
	created      bool
}

func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

func editTargetFromProjectTimeline(target *project.TimelineTarget) editTarget {
	if target == nil || target.Project == nil || target.Ref == nil {
		return editTarget{}
	}
	return editTarget{
		path: absPath(target.Ref.SourcePath), projectName: target.Project.Manifest.Name, projectRoot: target.Project.Root,
		timelineName: target.Ref.Entry.Name, timelineID: target.Ref.Entry.ID,
	}
}

// resolveInitialTarget resolves the owning project and initial active timeline
// for a fresh editing call. The session is project-scoped; timeline is only
// the initially active timeline (existing, or created when missing).
func resolveInitialTarget(opts Options) (editTarget, error) {
	path := strings.TrimSpace(opts.Path)
	pRef := strings.TrimSpace(opts.Project)
	tRef := strings.TrimSpace(opts.Timeline)
	if path != "" && (pRef != "" || tRef != "") {
		return editTarget{}, fmt.Errorf("give either path, or project + timeline (not both)")
	}
	if path != "" {
		return resolveExistingTarget(path)
	}
	if pRef != "" {
		p, perr := project.ResolveStoredProject(pRef)
		if perr != nil {
			return editTarget{}, fmt.Errorf("project %q: %w (create a project first with `vivat project create <name>`)", pRef, perr)
		}
		if tRef == "" {
			id := p.DefaultTimelineID()
			ref, rerr := p.Timeline(id)
			if rerr != nil {
				return editTarget{}, rerr
			}
			return editTarget{path: absPath(ref.SourcePath), projectName: p.Manifest.Name, projectRoot: p.Root, timelineName: ref.Entry.Name, timelineID: ref.Entry.ID}, nil
		}
		ref, rerr := p.TimelineByName(tRef)
		if rerr == nil {
			return editTarget{path: absPath(ref.SourcePath), projectName: p.Manifest.Name, projectRoot: p.Root, timelineName: ref.Entry.Name, timelineID: ref.Entry.ID}, nil
		}
		if !errors.Is(rerr, project.ErrNotFound) {
			return editTarget{}, rerr
		}
		info, cerr := project.CreateTimeline(p.Root, tRef, project.CreateOptions{Width: opts.Width, Height: opts.Height, FPS: opts.FPS})
		if cerr != nil {
			return editTarget{}, cerr
		}
		if _, werr := timeline.WriteRuntimeFile(info.Dir); werr != nil {
			_, _ = project.RemoveTimeline(p.Root, info.ID)
			return editTarget{}, werr
		}
		return editTarget{path: absPath(info.Path), projectName: p.Manifest.Name, projectRoot: p.Root, timelineName: info.Name, timelineID: info.ID, created: true}, nil
	}
	if tRef != "" {
		return resolveExistingTarget(tRef)
	}
	return editTarget{}, fmt.Errorf("a project is required: pass project (+ optional timeline; missing timeline is created), or a project-owned timeline path")
}

func resolveExistingTarget(spec string) (editTarget, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return editTarget{}, fmt.Errorf("timeline target is required")
	}
	if f, _, serr := timeline.ResolveSource(spec); serr == nil {
		target, perr := project.ResolveTimelineByPath(absPath(f))
		if perr != nil {
			return editTarget{}, fmt.Errorf("timeline must belong to a vivat project (use project + timeline or a project timeline path): %w", perr)
		}
		return editTargetFromProjectTimeline(target), nil
	}
	if looksLikeTimelinePath(spec) {
		return editTarget{}, fmt.Errorf("timeline source not found: %s", spec)
	}
	target, terr := project.ResolveTimelineSpec(spec)
	if terr != nil {
		return editTarget{}, terr
	}
	return editTargetFromProjectTimeline(target), nil
}

func timelineListJSON(projectRoot, activeID string) string {
	if strings.TrimSpace(projectRoot) == "" {
		return ""
	}
	p, err := project.Load(projectRoot)
	if err != nil {
		return ""
	}
	out := make([]map[string]any, 0, len(p.Manifest.Timelines))
	for _, e := range p.Manifest.Timelines {
		out = append(out, map[string]any{
			"id": e.ID, "name": e.Name, "path": e.Path, "order": e.Order, "active": e.ID == activeID,
		})
	}
	return mustJSON(out)
}

func resolveMedia(refs []string) ([]mediaInput, error) {
	out := make([]mediaInput, 0, len(refs))
	seen := map[string]bool{}
	for _, raw := range refs {
		ref := strings.TrimSpace(raw)
		if ref == "" || seen[ref] {
			continue
		}
		seen[ref] = true
		local, err := mediaref.Resolve(ref)
		if err != nil {
			return nil, fmt.Errorf("media %q: %w", ref, err)
		}
		src := local.Path
		if local.AssetID != "" {
			src = "asset:" + local.AssetID
		}
		probe := timeline.ProbeFile(local.Path)
		out = append(out, mediaInput{
			Ref: src, Path: local.Path, MediaType: local.MediaType, Mime: local.Mime, Size: local.Size, Probe: toMap(probe),
		})
	}
	return out, nil
}

func mergeMedia(existing, incoming []mediaInput) []mediaInput {
	seen := map[string]bool{}
	out := make([]mediaInput, 0, len(existing)+len(incoming))
	for _, m := range existing {
		if m.Ref != "" && !seen[m.Ref] {
			seen[m.Ref] = true
			out = append(out, m)
		}
	}
	for _, m := range incoming {
		if m.Ref != "" && !seen[m.Ref] {
			seen[m.Ref] = true
			out = append(out, m)
		}
	}
	return out
}

func looksLikeTimelinePath(arg string) bool {
	return strings.HasPrefix(arg, ".") || strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, `\`) ||
		(len(arg) >= 2 && arg[1] == ':') || strings.Contains(arg, `\`)
}

func resolveTargetModel(cfg *config.Config, providerFlag, modelFlag string) (string, string, error) {
	providerFlag, modelFlag = strings.TrimSpace(providerFlag), strings.TrimSpace(modelFlag)
	if providerFlag != "" || modelFlag != "" {
		return surface.ResolveTarget(cfg, protocol.CapabilityText, providerFlag, modelFlag)
	}
	if def := strings.TrimSpace(cfg.Models.Defaults[string(protocol.CapabilityText)]); def != "" {
		return surface.ResolveTarget(cfg, protocol.CapabilityText, "", def)
	}
	ids := make([]string, 0, len(cfg.Providers))
	for id := range cfg.Providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := cfg.Providers[id]
		if p.Disabled {
			continue
		}
		if def := strings.TrimSpace(p.Defaults[string(protocol.CapabilityText)]); def != "" && !p.ModelDisabled(def) {
			return surface.ResolveTarget(cfg, protocol.CapabilityText, id, def)
		}
	}
	return gen.ResolveTarget(cfg, protocol.CapabilityText, "", "")
}
