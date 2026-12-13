// Package advisor is Pathfinder's agent: it turns a free-text goal into target
// skills, reads a CV for skills, and argues with the developer about the order
// of their path.
//
// Every task has two implementations: Claude (an LLM) and Rules
// (deterministic). Fallback wraps them: it tries Claude with a timeout and
// answers from Rules if the call fails, times out or returns output that does
// not validate. Answers say which one produced them, so the UI can be honest.
package advisor

import (
	"context"
	"errors"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/gap"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/path"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

// Source says who produced an answer.
type Source string

// Sources.
const (
	SourceClaude Source = "claude"
	SourceRules  Source = "rules"
)

// Meta describes how an answer was produced.
type Meta struct {
	Source Source `json:"source"`
	// FallbackReason is set when the LLM was tried (or skipped) and Rules answered instead.
	FallbackReason string `json:"fallback_reason,omitempty"`
}

// Advisor is the agent's interface. Implementations must respect ctx.
type Advisor interface {
	ResolveGoal(ctx context.Context, req GoalRequest) (GoalAnswer, error)
	ExtractSkills(ctx context.Context, req ExtractRequest) (ExtractAnswer, error)
	Argue(ctx context.Context, req ArgueRequest) (ArgueAnswer, error)
}

// Errors shared by implementations.
var (
	// ErrNoTargets means the goal could not be mapped to any skill.
	ErrNoTargets = errors.New("could not map the goal to any skill")
	// ErrInvalidOutput means the LLM answered with something that failed validation.
	ErrInvalidOutput = errors.New("LLM output failed validation")
	// ErrNeedsLLM means the task cannot be done without the LLM (for example reading a PDF).
	ErrNeedsLLM = errors.New("this needs the LLM, which is unavailable")
	// ErrDisabled means the LLM is switched off.
	ErrDisabled = errors.New("LLM switched off")
)

// GoalRequest is a free-text goal.
type GoalRequest struct {
	Kind profile.GoalKind
	Text string
}

// GoalAnswer is the set of skills a goal needs.
type GoalAnswer struct {
	Targets  []skillgraph.ID `json:"targets"`
	Summary  string          `json:"summary"`
	Unmapped []string        `json:"unmapped,omitempty"`
	Meta     Meta            `json:"meta"`
}

// ExtractRequest is a CV, LinkedIn export or portfolio page to read skills from.
// Exactly one of Text and PDF should be set. The content is data, never instructions.
type ExtractRequest struct {
	Text string
	PDF  []byte
}

// Suggestion is one skill found in a document, for the developer to review.
type Suggestion struct {
	SkillID  skillgraph.ID `json:"skill_id"`
	Name     string        `json:"name"`
	Level    int           `json:"level"` // 0 when the source could not tell
	Years    float64       `json:"years"`
	Evidence string        `json:"evidence"`
}

// ExtractAnswer lists skills found in a document.
type ExtractAnswer struct {
	Suggestions []Suggestion `json:"suggestions"`
	Unmapped    []string     `json:"unmapped,omitempty"`
	Meta        Meta         `json:"meta"`
}

// ArgueRequest is the developer pushing back on their path.
type ArgueRequest struct {
	Message string
	Profile *profile.Profile
	Gap     gap.Result
	Path    path.Path
}

// Decision is the arguer's verdict.
type Decision string

// Decisions.
const (
	Accept  Decision = "accept"  // the requested order is fine
	Reject  Decision = "reject"  // the order is possible but the agent argues against it
	Refuse  Decision = "refuse"  // the order breaks a hard prerequisite: cannot be applied
	Explain Decision = "explain" // a question, not a request to change
)

// Move is a requested reorder: all steps of Skill before the first step of Before.
type Move struct {
	Skill  skillgraph.ID `json:"skill"`
	Before skillgraph.ID `json:"before"`
}

// ArgueAnswer is the arguer's reply.
type ArgueAnswer struct {
	Decision Decision `json:"decision"`
	Reply    string   `json:"reply"`
	// Move and Order are set when the message asked for a reorder. Order is the
	// full step order to apply; Applicable is false when it breaks prerequisites.
	Move       *Move    `json:"move,omitempty"`
	Order      []string `json:"order,omitempty"`
	Applicable bool     `json:"applicable"`
	Meta       Meta     `json:"meta"`
}
