// Package path turns a gap analysis into an ordered list of ≤20-minute steps,
// tracks progress through it and explains what changes when it is rebuilt.
//
// Steps have stable IDs ("golang/errors") made from the skill and the step's
// template key, so progress survives rebuilding the path after the goal, the
// skills or the order change.
package path

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/catalog"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/gap"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

// Step is one ≤20-minute unit of learning.
type Step struct {
	ID        string           `json:"id"`
	SkillID   skillgraph.ID    `json:"skill_id"`
	SkillName string           `json:"skill"`
	Title     string           `json:"title"`
	Minutes   int              `json:"minutes"`
	Kind      string           `json:"kind"`
	Mode      catalog.StepMode `json:"mode"`
	Resource  string           `json:"resource,omitempty"`
	DependsOn []string         `json:"depends_on,omitempty"`
	// Why is the gap reason for the skill, shown next to the step.
	Why string `json:"why"`
}

// Path is an ordered list of steps. The order always respects DependsOn.
type Path struct {
	Steps []Step `json:"steps"`
	// Custom reports whether a developer-chosen order was applied.
	Custom bool `json:"custom"`
}

// Build makes the path for a gap analysis. customOrder, if not empty, is a
// preferred order of step IDs (for example one the arguer accepted); it is
// followed as far as the dependencies allow, and unknown IDs are ignored.
func Build(c *catalog.Catalog, res gap.Result, customOrder []string) Path {
	items := res.ToLearn()
	inPath := make(map[skillgraph.ID]bool, len(items))
	for _, it := range items {
		inPath[it.SkillID] = true
	}

	var steps []Step
	firstOf := map[skillgraph.ID]string{}
	lastOf := map[skillgraph.ID]string{}
	for _, it := range items {
		mode := modeFor(it.Status)
		specs := c.Steps(it.SkillID, mode)
		slug := Slug(it.Name)
		for i, spec := range specs {
			s := Step{
				ID:        slug + "/" + spec.Key,
				SkillID:   it.SkillID,
				SkillName: it.Name,
				Title:     fill(spec.Title, it),
				Minutes:   spec.Minutes,
				Kind:      spec.Kind,
				Mode:      mode,
				Resource:  spec.Resource,
				Why:       it.Reason,
			}
			if i > 0 {
				s.DependsOn = []string{steps[len(steps)-1].ID}
			}
			steps = append(steps, s)
		}
		if len(specs) > 0 {
			firstOf[it.SkillID] = steps[len(steps)-len(specs)].ID
			lastOf[it.SkillID] = steps[len(steps)-1].ID
		}
	}

	// A skill's first step waits for the last step of each prerequisite on the path.
	for i := range steps {
		s := &steps[i]
		if firstOf[s.SkillID] != s.ID {
			continue
		}
		for _, pre := range c.Prereqs(s.SkillID) {
			if inPath[pre] {
				s.DependsOn = append(s.DependsOn, lastOf[pre])
			}
		}
	}

	depth := skillDepths(c, items)
	skillRank := map[skillgraph.ID]int{}
	for i, it := range items {
		skillRank[it.SkillID] = i
	}
	customRank := map[string]int{}
	for i, id := range customOrder {
		if _, seen := customRank[id]; !seen {
			customRank[id] = i
		}
	}

	// A dependency inherits the earliest custom position of anything waiting on
	// it, so moving Docker forward also moves Linux (which Docker needs) forward.
	customRank = pullDependenciesForward(steps, customRank)

	stepIndex := map[string]int{}
	for i, s := range steps {
		stepIndex[s.ID] = i
	}
	less := func(a, b Step) bool {
		ra, aok := customRank[a.ID]
		rb, bok := customRank[b.ID]
		if aok != bok {
			return aok // steps the developer placed come first
		}
		if aok && ra != rb {
			return ra < rb
		}
		if da, db := depth[a.SkillID], depth[b.SkillID]; da != db {
			return da < db
		}
		if ka, kb := skillRank[a.SkillID], skillRank[b.SkillID]; ka != kb {
			return ka < kb
		}
		return stepIndex[a.ID] < stepIndex[b.ID]
	}

	return Path{Steps: topoSort(steps, less), Custom: len(customRank) > 0}
}

func modeFor(s gap.Status) catalog.StepMode {
	switch s {
	case gap.FastTrack:
		return catalog.ModeFast
	case gap.BrushUp:
		return catalog.ModeBrushUp
	default:
		return catalog.ModeFull
	}
}

func fill(title string, it gap.Item) string {
	from := it.ViaName
	if from == "" {
		from = "what you know"
	}
	return strings.NewReplacer("{skill}", it.Name, "{from}", from).Replace(title)
}

// skillDepths returns, for each skill on the path, the length of its longest
// chain of prerequisites that are also on the path. Foundations get depth 0.
func skillDepths(c *catalog.Catalog, items []gap.Item) map[skillgraph.ID]int {
	in := map[skillgraph.ID]bool{}
	for _, it := range items {
		in[it.SkillID] = true
	}
	depth := map[skillgraph.ID]int{}
	var visit func(skillgraph.ID) int
	visit = func(id skillgraph.ID) int {
		if d, ok := depth[id]; ok {
			return d
		}
		d := 0
		for _, pre := range c.Prereqs(id) {
			if in[pre] {
				d = max(d, visit(pre)+1)
			}
		}
		depth[id] = d
		return d
	}
	for _, it := range items {
		visit(it.SkillID)
	}
	return depth
}

func pullDependenciesForward(steps []Step, rank map[string]int) map[string]int {
	if len(rank) == 0 {
		return rank
	}
	deps := map[string][]string{}
	for _, s := range steps {
		deps[s.ID] = s.DependsOn
	}
	out := make(map[string]int, len(rank))
	var lower func(id string, r int)
	lower = func(id string, r int) {
		if old, ok := out[id]; ok && old <= r {
			return
		}
		out[id] = r
		for _, d := range deps[id] {
			lower(d, r)
		}
	}
	for id, r := range rank {
		lower(id, r)
	}
	return out
}

// topoSort orders steps so every step comes after its dependencies, picking
// the "smallest" ready step by less at each point (Kahn's algorithm).
func topoSort(steps []Step, less func(a, b Step) bool) []Step {
	byID := make(map[string]Step, len(steps))
	waiting := make(map[string]int, len(steps))
	dependents := map[string][]string{}
	for _, s := range steps {
		byID[s.ID] = s
		waiting[s.ID] = len(s.DependsOn)
		for _, d := range s.DependsOn {
			dependents[d] = append(dependents[d], s.ID)
		}
	}
	var ready []Step
	for _, s := range steps {
		if waiting[s.ID] == 0 {
			ready = append(ready, s)
		}
	}
	out := make([]Step, 0, len(steps))
	for len(ready) > 0 {
		best := 0
		for i := range ready {
			if less(ready[i], ready[best]) {
				best = i
			}
		}
		s := ready[best]
		ready = slices.Delete(ready, best, best+1)
		out = append(out, s)
		for _, d := range dependents[s.ID] {
			waiting[d]--
			if waiting[d] == 0 {
				ready = append(ready, byID[d])
			}
		}
	}
	return out
}

// Find returns a step by ID.
func (p Path) Find(id string) (Step, bool) {
	i := slices.IndexFunc(p.Steps, func(s Step) bool { return s.ID == id })
	if i < 0 {
		return Step{}, false
	}
	return p.Steps[i], true
}

// IDs returns the step IDs in order.
func (p Path) IDs() []string {
	ids := make([]string, len(p.Steps))
	for i, s := range p.Steps {
		ids[i] = s.ID
	}
	return ids
}

// Minutes returns the total length of the path.
func (p Path) Minutes() int {
	total := 0
	for _, s := range p.Steps {
		total += s.Minutes
	}
	return total
}

// Skills returns the skills on the path in the order they first appear.
func (p Path) Skills() []skillgraph.ID {
	var out []skillgraph.ID
	for _, s := range p.Steps {
		if !slices.Contains(out, s.SkillID) {
			out = append(out, s.SkillID)
		}
	}
	return out
}

// Violation is a step placed before something it depends on.
type Violation struct {
	Step      Step `json:"step"`
	NeedsStep Step `json:"needs"`
}

func (v Violation) String() string {
	return fmt.Sprintf("%q needs %q first", v.Step.Title, v.NeedsStep.Title)
}

// Check reports the dependency violations in a proposed order of this path's
// steps. IDs not on the path are ignored; steps left out are treated as coming last.
func (p Path) Check(order []string) []Violation {
	pos := map[string]int{}
	for i, id := range order {
		if _, dup := pos[id]; !dup {
			pos[id] = i
		}
	}
	at := func(id string) int {
		if i, ok := pos[id]; ok {
			return i
		}
		return len(order) + slices.Index(p.IDs(), id)
	}
	var out []Violation
	for _, s := range p.Steps {
		for _, d := range s.DependsOn {
			if at(d) > at(s.ID) {
				need, _ := p.Find(d)
				out = append(out, Violation{Step: s, NeedsStep: need})
			}
		}
	}
	return out
}

// MoveSkillBefore returns a new order with all of skill's steps moved just
// before the first step of before. It does not check dependencies; use Check.
func (p Path) MoveSkillBefore(skill, before skillgraph.ID) []string {
	var moved, rest []string
	for _, s := range p.Steps {
		if s.SkillID == skill {
			moved = append(moved, s.ID)
		} else {
			rest = append(rest, s.ID)
		}
	}
	i := slices.IndexFunc(rest, func(id string) bool {
		s, _ := p.Find(id)
		return s.SkillID == before
	})
	if i < 0 {
		return append(moved, rest...)
	}
	return slices.Concat(rest[:i], moved, rest[i:])
}

// Slug makes a URL- and ID-safe name: "React.js" -> "react-js", "C#" -> "c-sharp".
func Slug(name string) string {
	name = strings.NewReplacer("#", "-sharp", "+", "p").Replace(strings.ToLower(name))
	var b strings.Builder
	dash := false
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}
