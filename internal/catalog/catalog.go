// Package catalog is Pathfinder's hand-written knowledge on top of the skill
// graph: goal roles, hard prerequisites, which known skills transfer to which
// new ones, and the ≤20-minute step templates paths are built from.
package catalog

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

// TransferKind says how much a known skill covers a target skill.
type TransferKind string

// Transfer kinds.
const (
	Skip      TransferKind = "skip"       // the known skill covers the target
	FastTrack TransferKind = "fast-track" // only the differences need learning
)

// Role is a goal with a known set of target skills.
type Role struct {
	Key      string
	Name     string
	Kind     string // "role" or "stack"
	Keywords []string
	Skills   []skillgraph.ID
}

// Transfer says that knowing From makes To cheaper to learn.
type Transfer struct {
	From skillgraph.ID
	To   skillgraph.ID
	Kind TransferKind
	Note string
}

// StepSpec is one ≤20-minute step template.
type StepSpec struct {
	Key      string
	Title    string
	Minutes  int
	Kind     string // read, do, build, check
	Resource string
}

// Catalog is the validated, ID-resolved knowledge base. It is read-only after New.
type Catalog struct {
	graph     *skillgraph.Graph
	roles     []Role
	prereqs   map[skillgraph.ID][]skillgraph.ID
	transfers map[skillgraph.ID][]Transfer // keyed by target
	kinds     map[skillgraph.ID]string
	curated   map[skillgraph.ID]stepTemplates
}

type roleSpec struct {
	Key, Name, Kind string
	Keywords        []string
	Skills          []string
}

type transferSpec struct {
	From []string
	To   string
	Kind TransferKind
	Note string
}

type stepSpec = StepSpec

type stepTemplates struct {
	Full []StepSpec
	Fast []StepSpec
}

// ErrUnknownName is returned when the catalog names a skill that is not in the graph.
var ErrUnknownName = errors.New("catalog names an unknown skill")

// ErrPrereqCycle is returned when prerequisites loop.
var ErrPrereqCycle = errors.New("prerequisite cycle")

// MaxStepMinutes is the longest a single step may take.
const MaxStepMinutes = 20

// New resolves the built-in catalog against the skill graph.
func New(g *skillgraph.Graph) (*Catalog, error) {
	c := &Catalog{
		graph:     g,
		prereqs:   make(map[skillgraph.ID][]skillgraph.ID),
		transfers: make(map[skillgraph.ID][]Transfer),
		kinds:     make(map[skillgraph.ID]string),
		curated:   make(map[skillgraph.ID]stepTemplates),
	}
	var errs []error
	id := func(name string) skillgraph.ID {
		s, ok := g.Lookup(name)
		if !ok {
			errs = append(errs, fmt.Errorf("%q: %w", name, ErrUnknownName))
		}
		return s.ID
	}

	for _, r := range roleData {
		role := Role{Key: r.Key, Name: r.Name, Kind: r.Kind, Keywords: r.Keywords}
		for _, n := range r.Skills {
			role.Skills = append(role.Skills, id(n))
		}
		c.roles = append(c.roles, role)
	}
	for skill, reqs := range prereqData {
		sid := id(skill)
		for _, r := range reqs {
			c.prereqs[sid] = append(c.prereqs[sid], id(r))
		}
		slices.Sort(c.prereqs[sid])
	}
	for _, t := range transferData {
		to := id(t.To)
		for _, f := range t.From {
			c.transfers[to] = append(c.transfers[to], Transfer{From: id(f), To: to, Kind: t.Kind, Note: t.Note})
		}
	}
	for name, kind := range kindData {
		if _, ok := templateData[kind]; !ok {
			errs = append(errs, fmt.Errorf("skill %q has unknown kind %q", name, kind))
		}
		c.kinds[id(name)] = kind
	}
	for name, t := range curatedData {
		c.curated[id(name)] = t
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if err := c.checkSteps(); err != nil {
		return nil, err
	}
	if err := c.checkPrereqCycles(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Catalog) checkSteps() error {
	check := func(where string, specs []StepSpec) error {
		keys := map[string]bool{}
		for _, s := range specs {
			if s.Minutes <= 0 || s.Minutes > MaxStepMinutes {
				return fmt.Errorf("%s step %q: %d minutes, want 1..%d", where, s.Key, s.Minutes, MaxStepMinutes)
			}
			if keys[s.Key] {
				return fmt.Errorf("%s: duplicate step key %q", where, s.Key)
			}
			keys[s.Key] = true
		}
		return nil
	}
	for kind, t := range templateData {
		if err := errors.Join(check(kind+"/full", t.Full), check(kind+"/fast", t.Fast)); err != nil {
			return err
		}
	}
	for id, t := range c.curated {
		if err := errors.Join(check(fmt.Sprint(id)+"/full", t.Full), check(fmt.Sprint(id)+"/fast", t.Fast)); err != nil {
			return err
		}
	}
	return check("brush-up", brushUpData)
}

func (c *Catalog) checkPrereqCycles() error {
	const (
		unvisited = iota
		visiting
		done
	)
	state := make(map[skillgraph.ID]int)
	var visit func(skillgraph.ID) error
	visit = func(id skillgraph.ID) error {
		switch state[id] {
		case visiting:
			return fmt.Errorf("at skill %d: %w", id, ErrPrereqCycle)
		case done:
			return nil
		}
		state[id] = visiting
		for _, p := range c.prereqs[id] {
			if err := visit(p); err != nil {
				return err
			}
		}
		state[id] = done
		return nil
	}
	for id := range c.prereqs {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}

// Graph returns the skill graph the catalog was built on.
func (c *Catalog) Graph() *skillgraph.Graph { return c.graph }

// Roles returns all known goal roles.
func (c *Catalog) Roles() []Role { return slices.Clone(c.roles) }

// Role finds a role by key.
func (c *Catalog) Role(key string) (Role, bool) {
	i := slices.IndexFunc(c.roles, func(r Role) bool { return r.Key == key })
	if i < 0 {
		return Role{}, false
	}
	return c.roles[i], true
}

// Prereqs returns the hard prerequisites of a skill.
func (c *Catalog) Prereqs(id skillgraph.ID) []skillgraph.ID { return slices.Clone(c.prereqs[id]) }

// TransfersTo returns the transfer rules whose target is id.
func (c *Catalog) TransfersTo(id skillgraph.ID) []Transfer { return slices.Clone(c.transfers[id]) }

// Kind returns the step template kind for a skill.
func (c *Catalog) Kind(id skillgraph.ID) string {
	if k, ok := c.kinds[id]; ok {
		return k
	}
	return "tool"
}

// StepMode says which variant of a skill's steps to use.
type StepMode string

// Step modes.
const (
	ModeFull    StepMode = "full"
	ModeFast    StepMode = "fast-track"
	ModeBrushUp StepMode = "brush-up"
)

// Steps returns the step templates for a skill in the given mode.
func (c *Catalog) Steps(id skillgraph.ID, mode StepMode) []StepSpec {
	if mode == ModeBrushUp {
		return slices.Clone(brushUpData)
	}
	t := templateData[c.Kind(id)]
	if cur, ok := c.curated[id]; ok {
		if cur.Full != nil {
			t.Full = cur.Full
		}
		if cur.Fast != nil {
			t.Fast = cur.Fast
		}
	}
	if mode == ModeFast {
		return slices.Clone(t.Fast)
	}
	return slices.Clone(t.Full)
}

// MatchRoles scores roles against free text and returns matches, best first.
// It is the rule-based way to turn "I want to become a Go backend dev" into targets.
func (c *Catalog) MatchRoles(text string) []Role {
	words := " " + normalizeText(text) + " "
	type scored struct {
		role  Role
		score int
	}
	var hits []scored
	for _, r := range c.roles {
		score := 0
		for _, k := range r.Keywords {
			if strings.Contains(words, " "+k+" ") {
				score += len(strings.Fields(k))*2 + 1 // longer phrases are stronger evidence
			}
		}
		if strings.Contains(words, " "+normalizeText(r.Name)+" ") {
			score += 10
		}
		if score > 0 {
			hits = append(hits, scored{r, score})
		}
	}
	slices.SortStableFunc(hits, func(a, b scored) int { return b.score - a.score })
	out := make([]Role, len(hits))
	for i, h := range hits {
		out[i] = h.role
	}
	return out
}

// MentionedSkills returns skills named in free text, using names and aliases,
// in order of first appearance.
func (c *Catalog) MentionedSkills(text string) []skillgraph.ID {
	words := " " + normalizeText(text) + " "
	type hit struct {
		id  skillgraph.ID
		pos int
	}
	first := map[skillgraph.ID]int{} // earliest position of any name or alias
	add := func(name string, id skillgraph.ID) {
		pos := strings.Index(words, " "+normalizeText(name)+" ")
		if pos < 0 {
			return
		}
		if old, ok := first[id]; !ok || pos < old {
			first[id] = pos
		}
	}
	for _, s := range c.graph.All() {
		add(s.Name, s.ID)
	}
	for alias, name := range aliases {
		if s, ok := c.graph.Lookup(name); ok {
			add(alias, s.ID)
		}
	}
	hits := make([]hit, 0, len(first))
	for id, pos := range first {
		hits = append(hits, hit{id, pos})
	}
	slices.SortFunc(hits, func(a, b hit) int {
		if a.pos != b.pos {
			return a.pos - b.pos
		}
		return int(a.id - b.id)
	})
	out := make([]skillgraph.ID, len(hits))
	for i, h := range hits {
		out[i] = h.id
	}
	return out
}

// aliases maps everyday names to skill names in the graph.
var aliases = map[string]string{
	"go": "Golang", "postgres": "PostgreSQL", "psql": "PostgreSQL", "k8s": "Kubernetes",
	"js": "JavaScript", "ts": "TypeScript", "react": "React.js", "vue": "Vue.js",
	"node": "Node.js", "nodejs": "Node.js", "express": "Express.js", "nestjs": "Nest.js",
	"nextjs": "Next.js", "spring": "Spring Boot", "gh actions": "GitHub Actions",
	"github actions": "GitHub Actions", "gcp": "Google Cloud", "rest": "REST API",
	"llm": "AI Engineering", "openai": "OpenAI API", "mssql": "MSSQL", "sql server": "MSSQL",
	"shell": "Bash", "terraform": "Terraform", "csharp": "C#", "cpp": "C++",
}

// Names returns the lowercase name and everyday aliases of a skill.
func (c *Catalog) Names(id skillgraph.ID) []string {
	s, ok := c.graph.Skill(id)
	if !ok {
		return nil
	}
	names := []string{strings.ToLower(s.Name)}
	for alias, real := range aliases {
		if real == s.Name {
			names = append(names, alias)
		}
	}
	slices.Sort(names[1:])
	return names
}

// LookupAlias resolves a name or everyday alias to a skill.
func (c *Catalog) LookupAlias(name string) (skillgraph.Skill, bool) {
	if s, ok := c.graph.Lookup(name); ok {
		return s, true
	}
	if real, ok := aliases[normalizeText(name)]; ok {
		return c.graph.Lookup(real)
	}
	return skillgraph.Skill{}, false
}

// normalizeText lowercases and turns punctuation (except a few that appear in
// skill names) into spaces, so " React.js, " matches "react.js".
func normalizeText(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '#', r == '+', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	// Trailing dots ("I know Go.") should not glue to words.
	fields := strings.Fields(b.String())
	for i, f := range fields {
		fields[i] = strings.TrimRight(f, ".-")
	}
	return strings.Join(fields, " ")
}
