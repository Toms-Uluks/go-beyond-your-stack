// Package profile holds a developer's skill profile: what they know, how well,
// what they are aiming for and how far along their learning path they are.
package profile

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

// Level bounds for a skill: 1 = heard of it / tried it, 5 = could teach it.
const (
	MinLevel = 1
	MaxLevel = 5
)

// DefaultMinutesPerDay is the daily study budget: the 20 minutes before standup.
const DefaultMinutesPerDay = 20

// LevelLabel names a level for display.
func LevelLabel(level int) string {
	switch level {
	case 1:
		return "beginner"
	case 2:
		return "basic"
	case 3:
		return "working"
	case 4:
		return "strong"
	case 5:
		return "expert"
	default:
		return "unknown"
	}
}

// SkillEntry is one skill the developer has.
type SkillEntry struct {
	SkillID skillgraph.ID `json:"skill_id"`
	Level   int           `json:"level"`
	Years   float64       `json:"years"`
}

// GoalKind says what sort of goal the developer has.
type GoalKind string

// Goal kinds from the challenge brief.
const (
	GoalRole    GoalKind = "role"
	GoalProject GoalKind = "project"
	GoalStack   GoalKind = "stack"
)

// Valid reports whether k is a known goal kind.
func (k GoalKind) Valid() bool {
	return k == GoalRole || k == GoalProject || k == GoalStack
}

// Goal is what the developer wants to reach. Targets are the skills the goal
// needs, resolved from the text when the goal is set.
type Goal struct {
	Kind    GoalKind        `json:"kind"`
	Text    string          `json:"text"`
	Targets []skillgraph.ID `json:"targets"`
	// Source says how the targets were found: a catalog role, the LLM or rules.
	Source string `json:"source,omitempty"`
}

// Progress records which path steps are done. Steps are keyed by their stable
// ID, so progress survives the path being rebuilt.
type Progress struct {
	Done       map[string]time.Time `json:"done"`
	StartedOn  time.Time            `json:"started_on"`
	LastActive time.Time            `json:"last_active"`
}

// Profile is everything Pathfinder stores about one developer.
type Profile struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Skills []SkillEntry `json:"skills"`
	Goal   Goal         `json:"goal"`

	// Added and Removed are manual edits to the gap: skills the developer wants
	// to learn on top of the goal, and goal skills they want to leave out.
	Added   []skillgraph.ID `json:"added,omitempty"`
	Removed []skillgraph.ID `json:"removed,omitempty"`

	// CustomOrder is a step order the developer argued for and the arguer accepted.
	CustomOrder []string `json:"custom_order,omitempty"`

	MinutesPerDay int      `json:"minutes_per_day"`
	Progress      Progress `json:"progress"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Validation errors.
var (
	ErrNoName         = errors.New("name is required")
	ErrBadLevel       = fmt.Errorf("level must be between %d and %d", MinLevel, MaxLevel)
	ErrBadYears       = errors.New("years must be between 0 and 60")
	ErrUnknownSkill   = errors.New("unknown skill")
	ErrDuplicateSkill = errors.New("skill listed twice")
	ErrBadGoalKind    = errors.New("goal kind must be role, project or stack")
	ErrBadMinutes     = errors.New("minutes per day must be between 5 and 240")
)

// Validate checks the profile against the skill graph.
func (p *Profile) Validate(g *skillgraph.Graph) error {
	var errs []error
	if strings.TrimSpace(p.Name) == "" {
		errs = append(errs, ErrNoName)
	}
	seen := make(map[skillgraph.ID]bool, len(p.Skills))
	for _, s := range p.Skills {
		if err := ValidateEntry(g, s); err != nil {
			errs = append(errs, err)
		}
		if seen[s.SkillID] {
			errs = append(errs, fmt.Errorf("skill %d: %w", s.SkillID, ErrDuplicateSkill))
		}
		seen[s.SkillID] = true
	}
	if p.Goal.Kind != "" && !p.Goal.Kind.Valid() {
		errs = append(errs, ErrBadGoalKind)
	}
	for _, list := range [][]skillgraph.ID{p.Goal.Targets, p.Added, p.Removed} {
		for _, id := range list {
			if _, ok := g.Skill(id); !ok {
				errs = append(errs, fmt.Errorf("skill %d: %w", id, ErrUnknownSkill))
			}
		}
	}
	if p.MinutesPerDay < 5 || p.MinutesPerDay > 240 {
		errs = append(errs, ErrBadMinutes)
	}
	return errors.Join(errs...)
}

// ValidateEntry checks one skill entry.
func ValidateEntry(g *skillgraph.Graph, s SkillEntry) error {
	if _, ok := g.Skill(s.SkillID); !ok {
		return fmt.Errorf("skill %d: %w", s.SkillID, ErrUnknownSkill)
	}
	if s.Level < MinLevel || s.Level > MaxLevel {
		return fmt.Errorf("skill %d: %w", s.SkillID, ErrBadLevel)
	}
	if s.Years < 0 || s.Years > 60 {
		return fmt.Errorf("skill %d: %w", s.SkillID, ErrBadYears)
	}
	return nil
}

// LevelOf returns the developer's level in a skill, if they have it.
func (p *Profile) LevelOf(id skillgraph.ID) (SkillEntry, bool) {
	i := slices.IndexFunc(p.Skills, func(s SkillEntry) bool { return s.SkillID == id })
	if i < 0 {
		return SkillEntry{}, false
	}
	return p.Skills[i], true
}

// SetSkill adds a skill or replaces the existing entry for it.
func (p *Profile) SetSkill(e SkillEntry) {
	if i := slices.IndexFunc(p.Skills, func(s SkillEntry) bool { return s.SkillID == e.SkillID }); i >= 0 {
		p.Skills[i] = e
		return
	}
	p.Skills = append(p.Skills, e)
}

// RemoveSkill deletes a skill from the profile. It reports whether it was there.
func (p *Profile) RemoveSkill(id skillgraph.ID) bool {
	before := len(p.Skills)
	p.Skills = slices.DeleteFunc(p.Skills, func(s SkillEntry) bool { return s.SkillID == id })
	return len(p.Skills) != before
}

// AddToGap asks for a skill to be learned even if the goal does not need it.
func (p *Profile) AddToGap(id skillgraph.ID) {
	p.Removed = slices.DeleteFunc(p.Removed, func(x skillgraph.ID) bool { return x == id })
	if !slices.Contains(p.Added, id) {
		p.Added = append(p.Added, id)
	}
}

// RemoveFromGap leaves a skill out of the gap even if the goal needs it.
func (p *Profile) RemoveFromGap(id skillgraph.ID) {
	p.Added = slices.DeleteFunc(p.Added, func(x skillgraph.ID) bool { return x == id })
	if !slices.Contains(p.Removed, id) {
		p.Removed = append(p.Removed, id)
	}
}

// ResetGapEdits clears manual additions and removals.
func (p *Profile) ResetGapEdits() {
	p.Added, p.Removed = nil, nil
}

// MarkDone records a finished step.
func (p *Profile) MarkDone(stepID string, at time.Time) {
	if p.Progress.Done == nil {
		p.Progress.Done = make(map[string]time.Time)
	}
	if p.Progress.StartedOn.IsZero() {
		p.Progress.StartedOn = at
	}
	p.Progress.Done[stepID] = at
	p.Progress.LastActive = at
}

// Undo removes a step from the done list.
func (p *Profile) Undo(stepID string) {
	delete(p.Progress.Done, stepID)
}

// IsDone reports whether a step is finished.
func (p *Profile) IsDone(stepID string) bool {
	_, ok := p.Progress.Done[stepID]
	return ok
}
