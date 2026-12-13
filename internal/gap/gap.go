// Package gap works out which skills a developer is missing for their goal.
//
// The targets are the goal's skills plus manual additions, minus manual
// removals. Each target is classified against the profile; anything still to
// learn pulls in its unmet hard prerequisites, recursively.
package gap

import (
	"slices"
	"strconv"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/catalog"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

// WorkingLevel is the level at which a skill counts as known.
const WorkingLevel = 3

// fastTrackLevel is the minimum level in a related skill for a fast-track.
const fastTrackLevel = 2

// Status classifies one skill in the gap.
type Status string

// Statuses, from "nothing to do" to "learn from scratch".
const (
	Have      Status = "have"       // known at working level
	Skip      Status = "skip"       // covered by a skill you know
	FastTrack Status = "fast-track" // learn only the differences from a skill you know
	BrushUp   Status = "brush-up"   // known a little; refresh
	Missing   Status = "missing"    // learn from scratch
)

// NeedsLearning reports whether the status puts steps on the path.
func (s Status) NeedsLearning() bool {
	return s == FastTrack || s == BrushUp || s == Missing
}

// Origin says why a skill is in the gap.
type Origin string

// Origins.
const (
	FromGoal   Origin = "goal"
	FromAdded  Origin = "added"
	FromPrereq Origin = "prerequisite"
)

// Item is one skill in the analysis.
type Item struct {
	SkillID skillgraph.ID `json:"skill_id"`
	Name    string        `json:"name"`
	Status  Status        `json:"status"`
	Origin  Origin        `json:"origin"`
	Reason  string        `json:"reason"`
	// Via is the known skill that makes this one cheaper, for skip and fast-track.
	Via     skillgraph.ID `json:"via,omitempty"`
	ViaName string        `json:"via_name,omitempty"`
	// For is the skill that needs this one, for prerequisites.
	For []skillgraph.ID `json:"for,omitempty"`
	// Level is the developer's current level (0 if they do not have it).
	Level int `json:"level"`
}

// Result is a full gap analysis.
type Result struct {
	Items   []Item          `json:"items"`
	Removed []skillgraph.ID `json:"removed"`
}

// ToLearn returns the items that put steps on the path, in analysis order.
func (r Result) ToLearn() []Item {
	return slices.DeleteFunc(slices.Clone(r.Items), func(it Item) bool { return !it.Status.NeedsLearning() })
}

// Count returns how many items have the given status.
func (r Result) Count(s Status) int {
	n := 0
	for _, it := range r.Items {
		if it.Status == s {
			n++
		}
	}
	return n
}

// Find returns the item for a skill.
func (r Result) Find(id skillgraph.ID) (Item, bool) {
	i := slices.IndexFunc(r.Items, func(it Item) bool { return it.SkillID == id })
	if i < 0 {
		return Item{}, false
	}
	return r.Items[i], true
}

// Targets returns the skills the gap is measured against.
func Targets(p *profile.Profile) []skillgraph.ID {
	var out []skillgraph.ID
	for _, id := range append(slices.Clone(p.Goal.Targets), p.Added...) {
		if !slices.Contains(out, id) && !slices.Contains(p.Removed, id) {
			out = append(out, id)
		}
	}
	return out
}

// Analyze compares a profile with its goal.
func Analyze(c *catalog.Catalog, p *profile.Profile) Result {
	g := c.Graph()
	res := Result{Removed: slices.Clone(p.Removed)}
	index := map[skillgraph.ID]int{}

	type job struct {
		id     skillgraph.ID
		origin Origin
		forID  skillgraph.ID
	}
	var queue []job
	for _, id := range Targets(p) {
		origin := FromGoal
		if !slices.Contains(p.Goal.Targets, id) {
			origin = FromAdded
		}
		queue = append(queue, job{id: id, origin: origin})
	}

	for len(queue) > 0 {
		j := queue[0]
		queue = queue[1:]
		if i, ok := index[j.id]; ok {
			if j.forID != 0 && !slices.Contains(res.Items[i].For, j.forID) {
				res.Items[i].For = append(res.Items[i].For, j.forID)
			}
			continue
		}
		item := classify(c, p, j.id)
		item.Origin = j.origin
		if j.forID != 0 {
			item.For = []skillgraph.ID{j.forID}
			if item.Status.NeedsLearning() {
				item.Reason = "needed before " + name(g, j.forID) + "; " + item.Reason
			}
		}
		index[j.id] = len(res.Items)
		res.Items = append(res.Items, item)

		if item.Status.NeedsLearning() {
			for _, pre := range c.Prereqs(j.id) {
				if !slices.Contains(p.Removed, pre) {
					queue = append(queue, job{id: pre, origin: FromPrereq, forID: j.id})
				}
			}
		}
	}

	// Prerequisites already known add noise, not information: keep only those that need work.
	res.Items = slices.DeleteFunc(res.Items, func(it Item) bool {
		return it.Origin == FromPrereq && !it.Status.NeedsLearning()
	})
	return res
}

func classify(c *catalog.Catalog, p *profile.Profile, id skillgraph.ID) Item {
	g := c.Graph()
	item := Item{SkillID: id, Name: name(g, id)}
	own, has := p.LevelOf(id)
	if has {
		item.Level = own.Level
	}
	if has && own.Level >= WorkingLevel {
		item.Status = Have
		item.Reason = "you have it at level " + strconv.Itoa(own.Level) + " (" + profile.LevelLabel(own.Level) + ")"
		return item
	}

	// Best transfer: a skip beats a fast-track; a higher source level beats a lower one.
	var best *catalog.Transfer
	bestLevel := 0
	for _, t := range c.TransfersTo(id) {
		src, ok := p.LevelOf(t.From)
		if !ok {
			continue
		}
		need := fastTrackLevel
		if t.Kind == catalog.Skip {
			need = WorkingLevel
		}
		if src.Level < need {
			continue
		}
		better := best == nil ||
			(t.Kind == catalog.Skip && best.Kind != catalog.Skip) ||
			(t.Kind == best.Kind && src.Level > bestLevel)
		if better {
			best, bestLevel = &t, src.Level
		}
	}
	if best != nil {
		item.Via, item.ViaName = best.From, name(g, best.From)
		if best.Kind == catalog.Skip {
			item.Status = Skip
			item.Reason = "covered by " + item.ViaName + ": " + best.Note
		} else {
			item.Status = FastTrack
			item.Reason = "you know " + item.ViaName + ": " + best.Note
		}
		return item
	}

	if has {
		item.Status = BrushUp
		item.Reason = "you have it at level " + strconv.Itoa(own.Level) + "; refresh to working level"
		return item
	}
	item.Status = Missing
	item.Reason = "new to you"
	return item
}

func name(g *skillgraph.Graph, id skillgraph.ID) string {
	if s, ok := g.Skill(id); ok {
		return s.Name
	}
	return "skill " + strconv.Itoa(int(id))
}
