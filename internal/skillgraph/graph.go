// Package skillgraph loads and queries the skill taxonomy from skills.json.
//
// The taxonomy is a forest: every skill has at most one parent (for example
// React.js -> JavaScript). Load validates that IDs are unique, that every
// parent exists and that there are no cycles, so callers can walk the graph
// without guarding against bad data.
package skillgraph

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// ID identifies a skill in the taxonomy.
type ID int

// Skill is one node of the taxonomy.
type Skill struct {
	ID       ID     `json:"id"`
	Name     string `json:"name"`
	ParentID *ID    `json:"parent_id"`
}

// Graph is an immutable, validated skill taxonomy. It is safe for concurrent use.
type Graph struct {
	byID     map[ID]Skill
	byName   map[string]ID
	children map[ID][]ID
	roots    []ID
}

// Validation errors returned (wrapped) by Load.
var (
	ErrDuplicateID   = errors.New("duplicate skill id")
	ErrDuplicateName = errors.New("duplicate skill name")
	ErrUnknownParent = errors.New("unknown parent id")
	ErrCycle         = errors.New("cycle in skill parents")
	ErrEmptyName     = errors.New("empty skill name")
)

// LoadFile reads and validates a skills.json file.
func LoadFile(path string) (*Graph, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open skill graph: %w", err)
	}
	defer f.Close()
	return Load(f)
}

// Load decodes and validates a JSON array of skills.
func Load(r io.Reader) (*Graph, error) {
	var skills []Skill
	if err := json.NewDecoder(r).Decode(&skills); err != nil {
		return nil, fmt.Errorf("decode skill graph: %w", err)
	}
	return New(skills)
}

// New builds a validated Graph from a list of skills.
func New(skills []Skill) (*Graph, error) {
	g := &Graph{
		byID:     make(map[ID]Skill, len(skills)),
		byName:   make(map[string]ID, len(skills)),
		children: make(map[ID][]ID),
	}

	for _, s := range skills {
		name := strings.TrimSpace(s.Name)
		if name == "" {
			return nil, fmt.Errorf("skill %d: %w", s.ID, ErrEmptyName)
		}
		if _, ok := g.byID[s.ID]; ok {
			return nil, fmt.Errorf("skill %d: %w", s.ID, ErrDuplicateID)
		}
		key := normalize(name)
		if other, ok := g.byName[key]; ok {
			return nil, fmt.Errorf("skill %d %q (also %d): %w", s.ID, name, other, ErrDuplicateName)
		}
		s.Name = name
		g.byID[s.ID] = s
		g.byName[key] = s.ID
	}

	for _, s := range skills {
		if s.ParentID == nil {
			g.roots = append(g.roots, s.ID)
			continue
		}
		if _, ok := g.byID[*s.ParentID]; !ok {
			return nil, fmt.Errorf("skill %d: parent %d: %w", s.ID, *s.ParentID, ErrUnknownParent)
		}
		g.children[*s.ParentID] = append(g.children[*s.ParentID], s.ID)
	}

	if err := g.checkCycles(); err != nil {
		return nil, err
	}

	slices.Sort(g.roots)
	for id := range g.children {
		slices.Sort(g.children[id])
	}
	return g, nil
}

// checkCycles walks up from every skill; a walk longer than the graph means a cycle.
func (g *Graph) checkCycles() error {
	for id := range g.byID {
		steps := 0
		for cur, ok := g.parent(id); ok; cur, ok = g.parent(cur) {
			steps++
			if steps > len(g.byID) {
				return fmt.Errorf("skill %d: %w", id, ErrCycle)
			}
		}
	}
	return nil
}

func (g *Graph) parent(id ID) (ID, bool) {
	s := g.byID[id]
	if s.ParentID == nil {
		return 0, false
	}
	return *s.ParentID, true
}

// Len returns the number of skills.
func (g *Graph) Len() int { return len(g.byID) }

// Skill returns the skill with the given ID.
func (g *Graph) Skill(id ID) (Skill, bool) {
	s, ok := g.byID[id]
	return s, ok
}

// Lookup finds a skill by name, ignoring case and surrounding whitespace.
func (g *Graph) Lookup(name string) (Skill, bool) {
	id, ok := g.byName[normalize(name)]
	if !ok {
		return Skill{}, false
	}
	return g.byID[id], true
}

// Roots returns the IDs of skills without a parent, sorted.
func (g *Graph) Roots() []ID { return slices.Clone(g.roots) }

// Children returns the direct children of a skill, sorted.
func (g *Graph) Children(id ID) []ID { return slices.Clone(g.children[id]) }

// Ancestors returns the parent chain of a skill, nearest first.
func (g *Graph) Ancestors(id ID) []ID {
	var out []ID
	for cur, ok := g.parent(id); ok; cur, ok = g.parent(cur) {
		out = append(out, cur)
	}
	return out
}

// All returns every skill, sorted by name.
func (g *Graph) All() []Skill {
	out := make([]Skill, 0, len(g.byID))
	for _, s := range g.byID {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Skill) int {
		return strings.Compare(normalize(a.Name), normalize(b.Name))
	})
	return out
}

func normalize(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
