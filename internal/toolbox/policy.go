package toolbox

import "strings"

// Kind classifies what a tool (or one action of it) does, which drives
// approvals, the read-only verifier subset and any spend accounting.
type Kind string

const (
	// KindRead is read-only: no local state change and no paid upstream call.
	KindRead Kind = "read"
	// KindLocal writes local artifacts (assets, frames, image transforms)
	// without a paid upstream model call.
	KindLocal Kind = "local"
	// KindWrite mutates user state: timeline source, config, task runs.
	KindWrite Kind = "write"
	// KindSpend calls a paid model / generation upstream.
	KindSpend Kind = "spend"
)

// Policy is one tool's runtime classification. Kind is the default; per-action
// entries in ActionKinds override it (e.g. vivat_asset action=add is local
// while list/show are read).
type Policy struct {
	Kind        Kind            `json:"kind"`
	ActionKinds map[string]Kind `json:"actionKinds,omitempty"`
}

// ForAction resolves the kind for one tool call (empty action = default).
func (p Policy) ForAction(action string) Kind {
	a := strings.ToLower(strings.TrimSpace(action))
	if k, ok := p.ActionKinds[a]; ok {
		return k
	}
	return p.Kind
}

// ReadOnly reports whether the action only reads (safe for a read-only verifier
// tool table).
func (p Policy) ReadOnly(action string) bool { return p.ForAction(action) == KindRead }

// Spends reports whether the action calls a paid upstream.
func (p Policy) Spends(action string) bool { return p.ForAction(action) == KindSpend }

// ApprovalRequired reports whether the action needs user confirmation unless
// auto-approved (--yes): paid calls and writes always do.
func (p Policy) ApprovalRequired(action string) bool {
	k := p.ForAction(action)
	return k == KindSpend || k == KindWrite
}

var toolPolicies = map[string]Policy{
	"vivat_generate":   {Kind: KindSpend},
	"vivat_understand": {Kind: KindSpend},
	"vivat_ask":        {Kind: KindSpend},
	"vivat_editing":    {Kind: KindSpend},
	"vivat_doctor":     {Kind: KindRead},
	"vivat_models": {
		Kind:        KindRead,
		ActionKinds: map[string]Kind{"install": KindWrite, "remove": KindWrite},
	},
	"vivat_voices": {Kind: KindRead},
	"vivat_recording": {
		Kind:        KindLocal,
		ActionKinds: map[string]Kind{"probe": KindRead, "beats": KindRead, "loudness": KindRead},
	},
	"vivat_image": {
		Kind:        KindLocal,
		ActionKinds: map[string]Kind{"info": KindRead, "inspect": KindRead},
	},
	"vivat_video": {
		Kind:        KindLocal,
		ActionKinds: map[string]Kind{"probe": KindRead, "info": KindRead},
	},
	"vivat_ocr": {Kind: KindLocal},
	"vivat_asset": {
		Kind:        KindRead,
		ActionKinds: map[string]Kind{"add": KindLocal, "url": KindLocal, "index": KindLocal, "delete": KindWrite, "rm": KindWrite, "remove": KindWrite},
	},
	"vivat_task": {
		Kind:        KindRead,
		ActionKinds: map[string]Kind{"add": KindLocal, "cancel": KindWrite, "resume": KindWrite},
	},
	"vivat_config": {
		Kind:        KindRead,
		ActionKinds: map[string]Kind{"provider_add": KindWrite, "provider_remove": KindWrite},
	},
	"vivat_project": {
		Kind: KindRead,
		ActionKinds: map[string]Kind{
			"create":             KindWrite,
			"project_rename":     KindWrite,
			"rename_project":     KindWrite,
			"timeline_create":    KindWrite,
			"timeline_duplicate": KindWrite,
			"timeline_rename":    KindWrite,
			"timeline_remove":    KindWrite,
			"timeline_move":      KindWrite,
			"export":             KindWrite,
		},
	},
	"vivat_story": {
		Kind: KindWrite,
		ActionKinds: map[string]Kind{
			"show":         KindRead,
			"check":        KindRead,
			"pov":          KindRead,
			"devices":      KindRead,
			"device":       KindRead,
			"kernel_show":  KindRead,
			"kernel_check": KindRead,
		},
	},
	"vivat_timeline": {
		Kind: KindRead,
		ActionKinds: map[string]Kind{
			"apply":         KindWrite,
			"snapshot":      KindWrite,
			"storyboard":    KindWrite,
			"export":        KindWrite,
			"bake":          KindWrite,
			"srt_import":    KindWrite,
			"srt_add":       KindWrite,
			"jianying":      KindWrite,
			"jianying_otio": KindWrite,
			"jianying-otio": KindWrite,
		},
	},
}

func staticPolicyOf(name string) (Policy, bool) {
	p, ok := toolPolicies[strings.TrimSpace(name)]
	return p, ok
}

// PolicyOf returns the classification for a catalog tool, including
// declarative plugin-contributed tools (their declared policy kind, which can
// never be laxer than the base tool's).
func PolicyOf(name string) (Policy, bool) {
	name = strings.TrimSpace(name)
	if p, ok := toolPolicies[name]; ok {
		return p, true
	}
	if pt, ok := PluginToolByName(name); ok {
		return Policy{Kind: pt.Policy}, true
	}
	return Policy{}, false
}
