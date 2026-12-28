package agent

import (
	"context"

	"github.com/vivat-ai/vivat/internal/toolbox"
)

// Event is one observable step of an agent run (CLI trace, --json NDJSON, and
// later the WebUI event stream all share this shape).
type Event struct {
	Type       string         `json:"type"` // step_start | assistant | tool_call | tool_result | approval_request | final | error
	Step       int            `json:"step,omitempty"`
	Text       string         `json:"text,omitempty"`
	Reasoning  string         `json:"reasoning,omitempty"`
	ToolCalls  []EventCall    `json:"toolCalls,omitempty"`
	CallID     string         `json:"callId,omitempty"`
	Name       string         `json:"name,omitempty"`
	Arguments  map[string]any `json:"arguments,omitempty"`
	IsError    bool           `json:"isError,omitempty"`
	Content    string         `json:"content,omitempty"`
	DurationMs int64          `json:"durationMs,omitempty"`
	Message    string         `json:"message,omitempty"`
	// final fields
	Format     string `json:"format,omitempty"`
	Session    string `json:"session,omitempty"`
	Status     string `json:"status,omitempty"`
	Steps      int    `json:"steps,omitempty"`
	ToolCallsN int    `json:"toolCallsCount,omitempty"`
	Model      string `json:"model,omitempty"`
	Provider   string `json:"provider,omitempty"`
	// usage event / final totals
	Usage        map[string]any `json:"usage,omitempty"`
	UsageSource  string         `json:"usageSource,omitempty"`
	Totals       map[string]any `json:"totals,omitempty"`
	ReportStatus string         `json:"reportStatus,omitempty"`
	// Money context of the run (final event): the primary currency that tool
	// costs were accounted in, and the run's max cost with its currency (empty
	// MaxCostCurrency means the primary currency).
	BaseCurrency    string  `json:"baseCurrency,omitempty"`
	MaxCost         float64 `json:"maxCost,omitempty"`
	MaxCostCurrency string  `json:"maxCostCurrency,omitempty"`
}

// EventCall is one tool call inside an assistant event.
type EventCall struct {
	ID        string         `json:"id,omitempty"`
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

// Emitter receives run events; nil means discard.
type Emitter func(Event)

func (e Emitter) emit(ev Event) {
	if e != nil {
		e(ev)
	}
}

// Approver decides whether a tool call that needs confirmation may run.
type Approver interface {
	Approve(ctx context.Context, req ApprovalRequest) bool
}

// ApprovalRequest describes one confirmation prompt.
type ApprovalRequest struct {
	Tool    string
	CallID  string
	Action  string
	Kind    toolbox.Kind
	Args    map[string]any
	Summary string
}

// AutoApprover approves (Allow=true) or denies (Allow=false) everything.
type AutoApprover struct{ Allow bool }

// Approve implements Approver.
func (a AutoApprover) Approve(context.Context, ApprovalRequest) bool { return a.Allow }
