package story

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

// Shot requirement derivation.
//
// The requirement of a shot is everything a generation should honor, merged
// from three layers (later wins):
//  1. the script: shot block text / intent / framing / movement / durationSec
//     and its scene context (intExt, location, timeOfDay, pov, present cast);
//  2. the ledger header: stylePrompt, styleRefs, provider, model;
//  3. the entry overrides: prompt, refs, durationSec, provider, model.
//
// Its canonical JSON hashed is the requirement fingerprint: any edit that
// changes what should be shot changes the fingerprint; unrelated edits do not.

const shotsRequirementTemplate = "shot-requirement@1"

// ShotRequirement is the derived requirement of one shot block.
type ShotRequirement struct {
	Template    string   `json:"template"`
	Block       string   `json:"block"`
	Text        string   `json:"text,omitempty"`
	Intent      string   `json:"intent,omitempty"`
	Framing     string   `json:"framing,omitempty"`
	Movement    string   `json:"movement,omitempty"`
	DurationSec float64  `json:"durationSec,omitempty"`
	IntExt      string   `json:"intExt,omitempty"`
	Location    string   `json:"location,omitempty"`
	TimeOfDay   string   `json:"timeOfDay,omitempty"`
	POV         string   `json:"pov,omitempty"`
	Cast        []string `json:"cast,omitempty"`
	StylePrompt string   `json:"stylePrompt,omitempty"`
	StyleRefs   []string `json:"styleRefs,omitempty"`
	Prompt      string   `json:"prompt,omitempty"`
	Refs        []string `json:"refs,omitempty"`
	Provider    string   `json:"provider,omitempty"`
	Model       string   `json:"model,omitempty"`
}

// Fingerprint is the short (16 hex) content hash of the requirement.
func (r ShotRequirement) Fingerprint() string {
	raw, _ := json.Marshal(r)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:16]
}

// shotBlockRef locates one shot block inside the script.
type shotBlockRef struct {
	Block string
	Scene int
	Beat  int
	Def   *Block
}

// collectShotBlocks returns every shot block of the script in document order.
func collectShotBlocks(doc *Document) []shotBlockRef {
	var out []shotBlockRef
	if doc == nil {
		return out
	}
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			for ki := range doc.Scenes[si].Beats[bi].Blocks {
				blk := &doc.Scenes[si].Beats[bi].Blocks[ki]
				if blk.Kind == KindShot {
					out = append(out, shotBlockRef{Block: blk.ID, Scene: si, Beat: bi, Def: blk})
				}
			}
		}
	}
	return out
}

func findShotBlock(doc *Document, block string) (shotBlockRef, bool) {
	block = strings.TrimSpace(block)
	for si := range doc.Scenes {
		for bi := range doc.Scenes[si].Beats {
			for ki := range doc.Scenes[si].Beats[bi].Blocks {
				blk := &doc.Scenes[si].Beats[bi].Blocks[ki]
				if blk.ID == block && blk.Kind == KindShot {
					return shotBlockRef{Block: blk.ID, Scene: si, Beat: bi, Def: blk}, true
				}
			}
		}
	}
	return shotBlockRef{}, false
}

func sortedUniqueStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return out
}

// deriveShotRequirement merges script, header and entry into one requirement.
func deriveShotRequirement(doc *Document, ref shotBlockRef, header *Shots, entry *ShotEntry) ShotRequirement {
	sc := &doc.Scenes[ref.Scene]
	blk := ref.Def
	req := ShotRequirement{
		Template:  shotsRequirementTemplate,
		Block:     blk.ID,
		Text:      strings.TrimSpace(blk.Text),
		Intent:    strings.TrimSpace(blk.Intent),
		IntExt:    strings.TrimSpace(sc.IntExt),
		Location:  strings.TrimSpace(sc.Location),
		TimeOfDay: strings.TrimSpace(sc.TimeOfDay),
		POV:       strings.TrimSpace(sc.POV),
		Cast:      sortedUniqueStrings(sc.Characters),
	}
	if blk.Shot != nil {
		req.Framing = strings.TrimSpace(blk.Shot.Framing)
		req.Movement = strings.TrimSpace(blk.Shot.Movement)
		req.DurationSec = blk.Shot.Duration
	}
	if header != nil {
		req.StylePrompt = strings.TrimSpace(header.StylePrompt)
		req.StyleRefs = sortedUniqueStrings(header.StyleRefs)
		req.Provider = strings.TrimSpace(header.Provider)
		req.Model = strings.TrimSpace(header.Model)
	}
	if entry != nil {
		if p := strings.TrimSpace(entry.Prompt); p != "" {
			req.Prompt = p
		}
		if len(entry.Refs) > 0 {
			req.Refs = sortedUniqueStrings(entry.Refs)
		}
		if entry.DurationSec > 0 {
			req.DurationSec = entry.DurationSec
		}
		if p := strings.TrimSpace(entry.Provider); p != "" {
			req.Provider = p
		}
		if m := strings.TrimSpace(entry.Model); m != "" {
			req.Model = m
		}
	}
	return req
}

// ---------------------------------------------------------------------------
// Derived board

// ShotsBoardOptions supplies the derived inputs of the board.
type ShotsBoardOptions struct {
	// ScriptFile is the path of the sibling script.xml; jobs are matched by
	// their meta script + shot keys.
	ScriptFile string
	// Jobs is the job list to derive take candidates from (jobs with
	// Meta["shot"] == block id and Meta["script"] == ScriptFile).
	Jobs []jobs.Job
	// AssetExists reports whether a selected / take / ref resolves (asset in
	// the store or a file on disk). nil skips existence checks.
	AssetExists func(ref string) bool
}

// ShotTake is one candidate take of a shot: a succeeded generation job whose
// metadata tagged it for this shot, or an explicit take recorded in the ledger
// (uploaded / stock footage without a job).
type ShotTake struct {
	Job         string   `json:"job,omitempty"`
	Assets      []string `json:"assets,omitempty"`
	Asset       string   `json:"asset,omitempty"` // explicit take: the asset ref
	Note        string   `json:"note,omitempty"`
	Provider    string   `json:"provider,omitempty"`
	Model       string   `json:"model,omitempty"`
	Prompt      string   `json:"prompt,omitempty"`
	Requirement string   `json:"requirement,omitempty"` // fingerprint at generation time
	CreatedAt   string   `json:"createdAt,omitempty"`
	Stale       bool     `json:"stale,omitempty"`
	Explicit    bool     `json:"explicit,omitempty"`
	Linked      bool     `json:"linked,omitempty"`  // job attached to the ledger after the fact
	Missing     bool     `json:"missing,omitempty"` // attached take whose asset/job is missing
}

// ShotState is the derived state of one shot block.
type ShotState struct {
	Block           string     `json:"block"`
	Scene           string     `json:"scene,omitempty"`
	Status          string     `json:"status"` // unproduced | available | selected | approved
	Fingerprint     string     `json:"fingerprint"`
	Selected        string     `json:"selected,omitempty"`
	SelectedMissing bool       `json:"selectedMissing,omitempty"`
	Approved        bool       `json:"approved,omitempty"`
	Stale           bool       `json:"stale,omitempty"`
	Takes           []ShotTake `json:"takes,omitempty"`
	Inflight        int        `json:"inflight,omitempty"`
	Failed          int        `json:"failed,omitempty"`
	Note            string     `json:"note,omitempty"`
}

// ShotDangling is a ledger entry whose block is missing from the script or is
// not a shot block.
type ShotDangling struct {
	Block    string `json:"block"`
	Reason   string `json:"reason"` // block_missing | not_shot_block
	Selected string `json:"selected,omitempty"`
	Approved bool   `json:"approved,omitempty"`
	Note     string `json:"note,omitempty"`
}

// ShotsCounts is the coverage summary of a ledger + script.
type ShotsCounts struct {
	Total      int `json:"total"`
	Produced   int `json:"produced"`
	Selected   int `json:"selected"`
	Approved   int `json:"approved"`
	Stale      int `json:"stale"`
	Unproduced int `json:"unproduced"`
	Dangling   int `json:"dangling"`
}

// ShotsBoard is the derived production board: one state per script shot block
// (in document order), dangling entries, and the coverage counts.
type ShotsBoard struct {
	Name       string         `json:"name,omitempty"`
	Revision   int            `json:"revision"`
	ScriptFile string         `json:"scriptFile,omitempty"`
	Counts     ShotsCounts    `json:"counts"`
	Shots      []ShotState    `json:"shots"`
	Dangling   []ShotDangling `json:"dangling,omitempty"`
}

// ShotDetail is one shot's full derived view: the state, the derived
// requirement (fields + fingerprint) and the ledger entry.
type ShotDetail struct {
	State       ShotState       `json:"state"`
	Requirement ShotRequirement `json:"requirement"`
	// GenPrompt is Requirement.GenPrompt(): the deterministic generation prompt
	// an agent can pass to vivat gen / vivat_generate (with Meta from
	// BuildShotGenerationSpec).
	GenPrompt string `json:"genPrompt,omitempty"`
	// Meta is the job metadata that tags a generation as a take of this shot
	// ({shot, script, requirement}); filled when the script file is known.
	Meta  map[string]string `json:"meta,omitempty"`
	Entry *ShotEntry        `json:"entry,omitempty"`
}

const (
	ShotStatusUnproduced = "unproduced"
	ShotStatusAvailable  = "available"
	ShotStatusSelected   = "selected"
	ShotStatusApproved   = "approved"
)

// canonicalPathKey normalizes a script path for job meta matching (absolute,
// cleaned, slash-separated, lower-case on Windows).
func canonicalPathKey(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	p = filepath.ToSlash(filepath.Clean(p))
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

// assetIDOf strips the asset: prefix from an asset reference (returns the bare
// asset id; other refs come back unchanged).
func assetIDOf(ref string) string {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(ref, "asset:") {
		return strings.TrimPrefix(ref, "asset:")
	}
	return ref
}

func takeHasAsset(t ShotTake, ref string) bool {
	want := assetIDOf(ref)
	if t.Asset != "" {
		return assetIDOf(t.Asset) == want
	}
	for _, a := range t.Assets {
		if assetIDOf(a) == want {
			return true
		}
	}
	return false
}

// BuildShotsBoard derives the production board from the script, the ledger and
// the job list.
func BuildShotsBoard(doc *Document, shots *Shots, opts ShotsBoardOptions) *ShotsBoard {
	board := &ShotsBoard{
		Revision:   shots.Revision,
		Name:       shots.Name,
		ScriptFile: opts.ScriptFile,
		Shots:      []ShotState{},
	}
	if board.Name == "" && doc != nil {
		board.Name = doc.Name
	}
	// Index jobs by shot block (only jobs tagged for this script) and by id
	// (for jobs linked explicitly in the ledger).
	scriptKey := canonicalPathKey(opts.ScriptFile)
	takeJobs := map[string][]jobs.Job{}
	jobsByID := map[string]jobs.Job{}
	for _, j := range opts.Jobs {
		if j.ID != "" {
			jobsByID[j.ID] = j
		}
		if len(j.Meta) == 0 {
			continue
		}
		shot := strings.TrimSpace(j.Meta["shot"])
		if shot == "" {
			continue
		}
		if scriptKey != "" {
			js := canonicalPathKey(j.Meta["script"])
			if js == "" || js != scriptKey {
				continue
			}
		}
		takeJobs[shot] = append(takeJobs[shot], j)
	}

	blocks := collectShotBlocks(doc)
	shotsSeen := map[string]bool{}
	for _, ref := range blocks {
		shotsSeen[ref.Block] = true
		entry := shots.entry(ref.Block)
		req := deriveShotRequirement(doc, ref, shots, entry)
		fp := req.Fingerprint()
		st := ShotState{
			Block:       ref.Block,
			Scene:       doc.Scenes[ref.Scene].ID,
			Fingerprint: fp,
		}
		if entry != nil {
			st.Selected = strings.TrimSpace(entry.Selected)
			st.Approved = entry.Approved
			st.Note = entry.Note
		}
		// Takes from jobs (newest last for stable reading order).
		jobList := takeJobs[ref.Block]
		sort.SliceStable(jobList, func(i, j int) bool { return jobList[i].CreatedAt.Before(jobList[j].CreatedAt) })
		for _, j := range jobList {
			switch j.Status {
			case jobs.StatusSucceeded:
				if len(j.Assets) == 0 {
					continue
				}
				recFP := strings.TrimSpace(j.Meta["requirement"])
				st.Takes = append(st.Takes, ShotTake{
					Job: j.ID, Assets: append([]string(nil), j.Assets...),
					Provider: j.Provider, Model: j.Model, Prompt: j.Prompt,
					Requirement: recFP, CreatedAt: j.CreatedAt.UTC().Format(time.RFC3339),
					Stale: recFP != "" && recFP != fp,
				})
			case jobs.StatusRunning, "":
				st.Inflight++
			default:
				st.Failed++
			}
		}
		// Ledger-attached takes: an asset without a job, or a job linked after
		// the fact (an ordinary generation). Meta-tagged jobs already derived
		// above are not duplicated.
		if entry != nil {
			for _, t := range entry.Takes {
				if t.Job != "" {
					if j, ok := jobsByID[t.Job]; ok {
						dup := false
						for _, prev := range st.Takes {
							if prev.Job == j.ID {
								dup = true
								break
							}
						}
						if dup {
							continue
						}
						switch j.Status {
						case jobs.StatusSucceeded:
							if len(j.Assets) > 0 {
								recFP := strings.TrimSpace(t.Requirement)
								if recFP == "" {
									recFP = strings.TrimSpace(j.Meta["requirement"])
								}
								st.Takes = append(st.Takes, ShotTake{
									Job: j.ID, Assets: append([]string(nil), j.Assets...),
									Provider: j.Provider, Model: j.Model, Prompt: j.Prompt,
									Requirement: recFP, CreatedAt: j.CreatedAt.UTC().Format(time.RFC3339),
									Stale: recFP != "" && recFP != fp, Linked: true, Note: t.Note,
								})
							}
						case jobs.StatusRunning, "":
							st.Inflight++
						default:
							st.Failed++
						}
					} else {
						// Linked job missing from the store: keep it visible.
						st.Takes = append(st.Takes, ShotTake{
							Job: t.Job, Note: t.Note, Linked: true, Missing: true,
							Requirement: strings.TrimSpace(t.Requirement),
						})
					}
					continue
				}
				tk := ShotTake{Asset: t.Asset, Note: t.Note, Explicit: true}
				if opts.AssetExists != nil && !opts.AssetExists(t.Asset) {
					tk.Missing = true
				}
				st.Takes = append(st.Takes, tk)
			}
		}
		// Existence + staleness of the selection.
		if st.Selected != "" {
			if opts.AssetExists != nil && !opts.AssetExists(st.Selected) {
				st.SelectedMissing = true
			}
			for _, t := range st.Takes {
				if takeHasAsset(t, st.Selected) {
					st.Stale = t.Stale
					break
				}
			}
		} else if len(st.Takes) > 0 {
			allStale := true
			for _, t := range st.Takes {
				if !t.Stale {
					allStale = false
					break
				}
			}
			st.Stale = allStale
		}
		switch {
		case st.Approved:
			st.Status = ShotStatusApproved
		case st.Selected != "":
			st.Status = ShotStatusSelected
		case len(st.Takes) > 0:
			st.Status = ShotStatusAvailable
		default:
			st.Status = ShotStatusUnproduced
		}
		board.Shots = append(board.Shots, st)
		board.Counts.Total++
		if len(st.Takes) > 0 || st.Selected != "" {
			board.Counts.Produced++
		} else {
			board.Counts.Unproduced++
		}
		if st.Selected != "" {
			board.Counts.Selected++
		}
		if st.Approved {
			board.Counts.Approved++
		}
		if st.Stale {
			board.Counts.Stale++
		}
	}
	// Dangling entries: ledger entries whose block is gone or not a shot block.
	for i := range shots.Entries {
		e := &shots.Entries[i]
		if shotsSeen[e.Block] {
			continue
		}
		reason := "block_missing"
		if doc != nil {
			if kind, exists := shotBlockKind(doc, e.Block); exists {
				reason = "not_shot_block"
				_ = kind
			}
		}
		board.Dangling = append(board.Dangling, ShotDangling{
			Block: e.Block, Reason: reason, Selected: e.Selected, Approved: e.Approved, Note: e.Note,
		})
		board.Counts.Dangling++
	}
	return board
}

// ShotsWindow describes a paged window of a board's shot list.
type ShotsWindow struct {
	From      int  `json:"from"`
	Limit     int  `json:"limit,omitempty"`
	Returned  int  `json:"returned"`
	Total     int  `json:"total"`
	Truncated bool `json:"truncated,omitempty"`
	NextFrom  int  `json:"nextFrom,omitempty"`
}

// WindowShotsBoard returns a shallow copy of the board whose Shots list is the
// 1-based [from, from+limit) window (limit <= 0 returns every shot from there).
// Counts and Dangling stay complete; the window describes the slice.
func WindowShotsBoard(board *ShotsBoard, from, limit int) (*ShotsBoard, ShotsWindow) {
	if board == nil {
		return nil, ShotsWindow{}
	}
	if from < 1 {
		from = 1
	}
	total := len(board.Shots)
	win := ShotsWindow{From: from, Limit: limit, Total: total}
	if from > total {
		from = total + 1
	}
	win.From = from
	end := total
	if limit > 0 && from-1+limit < end {
		end = from - 1 + limit
	}
	if from-1 <= total {
		win.Returned = end - (from - 1)
		if win.Returned < 0 {
			win.Returned = 0
		}
	}
	win.Truncated = end < total
	if win.Truncated {
		win.NextFrom = end + 1
	}
	out := *board
	if from-1 >= total {
		out.Shots = []ShotState{}
	} else {
		out.Shots = append([]ShotState(nil), board.Shots[from-1:end]...)
	}
	return &out, win
}

// BuildShotDetail derives the full requirement view of one shot block.
func BuildShotDetail(doc *Document, shots *Shots, board *ShotsBoard, block string) (*ShotDetail, error) {
	block = strings.TrimSpace(block)
	if doc == nil || shots == nil {
		return nil, fmt.Errorf("nil document or shots ledger")
	}
	if board == nil {
		board = BuildShotsBoard(doc, shots, ShotsBoardOptions{})
	}
	ref, ok := findShotBlock(doc, block)
	if !ok {
		return nil, fmt.Errorf("shot block %q not found in the script", block)
	}
	entry := shots.entry(block)
	req := deriveShotRequirement(doc, ref, shots, entry)
	detail := &ShotDetail{
		Requirement: req,
		GenPrompt:   req.GenPrompt(),
		Entry:       entry,
	}
	for i := range board.Shots {
		if board.Shots[i].Block == block {
			detail.State = board.Shots[i]
			break
		}
	}
	return detail, nil
}

// ShotsBoardForScript loads the sibling shots.xml of a script (when present)
// and builds its derived board from the local job and asset stores. ok is
// false when there is no ledger; err reports an unreadable/invalid ledger.
func ShotsBoardForScript(doc *Document, scriptFile string) (shots *Shots, board *ShotsBoard, ok bool, err error) {
	path, exists := ShotsForScript(scriptFile)
	if !exists {
		return nil, nil, false, nil
	}
	shots, err = LoadShotsFile(path)
	if err != nil {
		return nil, nil, true, err
	}
	board = BuildShotsBoardForScript(doc, scriptFile, shots)
	return shots, board, true, nil
}

// BuildShotsBoardForScript builds the board using the configured job store and
// the asset/file existence check.
func BuildShotsBoardForScript(doc *Document, scriptFile string, shots *Shots) *ShotsBoard {
	var jobList []jobs.Job
	if all, jerr := jobs.NewStore(config.Home()).List(); jerr == nil {
		jobList = all
	}
	baseDir := filepath.Dir(scriptFile)
	return BuildShotsBoard(doc, shots, ShotsBoardOptions{
		ScriptFile: scriptFile,
		Jobs:       jobList,
		AssetExists: func(ref string) bool {
			_, _, ok := resolveShotRef(ref, baseDir)
			return ok
		},
	})
}

// ShotsIssues derives the production check issues of a board. All of them are
// warnings: the ledger is advisory for the writer's check.
func ShotsIssues(board *ShotsBoard) []CheckIssue {
	if board == nil {
		return nil
	}
	var out []CheckIssue
	for _, d := range board.Dangling {
		code := "shot_block_missing"
		msg := fmt.Sprintf("shots.xml entry %s: block no longer exists in the script", d.Block)
		if d.Reason == "not_shot_block" {
			code = "shot_not_shot_block"
			msg = fmt.Sprintf("shots.xml entry %s: block exists but is not a shot block", d.Block)
		}
		out = append(out, CheckIssue{Severity: "warning", Code: code, Message: msg, Block: d.Block})
	}
	for _, st := range board.Shots {
		if st.SelectedMissing {
			out = append(out, CheckIssue{
				Severity: "warning", Code: "shot_asset_missing",
				Message: fmt.Sprintf("shot %s: selected take %q is missing (asset not in the store / file not on disk)", st.Block, st.Selected),
				Scene:   st.Scene, Block: st.Block,
			})
		}
		for _, t := range st.Takes {
			if t.Missing && (t.Asset == "" || assetIDOf(t.Asset) != assetIDOf(st.Selected)) {
				what := t.Asset
				kind := "asset not in the store / file not on disk"
				if t.Job != "" {
					what = t.Job
					kind = "job record not found"
				}
				out = append(out, CheckIssue{
					Severity: "warning", Code: "shot_asset_missing",
					Message: fmt.Sprintf("shot %s: take %q is missing (%s)", st.Block, what, kind),
					Scene:   st.Scene, Block: st.Block,
				})
			}
		}
		if st.Status == ShotStatusUnproduced {
			out = append(out, CheckIssue{
				Severity: "warning", Code: "shot_unproduced",
				Message: fmt.Sprintf("shot %s: no take generated or selected yet", st.Block),
				Scene:   st.Scene, Block: st.Block,
			})
		}
		if st.Stale {
			msg := fmt.Sprintf("shot %s: selected take was generated against an older requirement (fingerprint %s)", st.Block, st.Fingerprint)
			if st.Selected == "" {
				msg = fmt.Sprintf("shot %s: every take is stale against the current requirement (fingerprint %s)", st.Block, st.Fingerprint)
			}
			out = append(out, CheckIssue{Severity: "warning", Code: "shot_stale", Message: msg, Scene: st.Scene, Block: st.Block})
		}
	}
	return out
}

// attachShots folds the sibling shots.xml (when present) into a story check
// report: the coverage counts and the production warning issues. An invalid
// ledger is an error issue (shots_invalid).
func attachShots(report *CheckReport, doc *Document, scriptFile string) {
	if report == nil || doc == nil || strings.TrimSpace(scriptFile) == "" {
		return
	}
	_, board, ok, err := ShotsBoardForScript(doc, scriptFile)
	if !ok && err == nil {
		return
	}
	if err != nil {
		report.Issues = append(report.Issues, CheckIssue{
			Severity: "error", Code: "shots_invalid",
			Message: fmt.Sprintf("shots.xml: %v", err),
		})
		report.OK = false
		return
	}
	counts := board.Counts
	report.ShotsCoverage = &counts
	for _, is := range ShotsIssues(board) {
		report.Issues = append(report.Issues, is)
		if is.Severity == "error" {
			report.OK = false
		}
	}
}
