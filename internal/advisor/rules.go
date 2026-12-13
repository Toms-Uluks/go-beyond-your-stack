package advisor

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/catalog"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/path"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

// Rules is the deterministic advisor. It never fails for lack of a network.
type Rules struct {
	cat *catalog.Catalog
}

// NewRules returns a rule-based advisor.
func NewRules(c *catalog.Catalog) *Rules { return &Rules{cat: c} }

var _ Advisor = (*Rules)(nil)

// ResolveGoal maps a goal to skills by matching role keywords and named skills.
func (r *Rules) ResolveGoal(_ context.Context, req GoalRequest) (GoalAnswer, error) {
	var targets []skillgraph.ID
	add := func(ids ...skillgraph.ID) {
		for _, id := range ids {
			if !slices.Contains(targets, id) {
				targets = append(targets, id)
			}
		}
	}

	mentioned := r.cat.MentionedSkills(req.Text)
	summary := ""
	// A project is about what it names; a role or a stack brings its usual tools.
	if req.Kind != profile.GoalProject {
		if roles := r.cat.MatchRoles(req.Text); len(roles) > 0 {
			add(roles[0].Skills...)
			summary = "Matched the role " + roles[0].Name
		}
	}
	add(mentioned...)
	if len(targets) == 0 {
		return GoalAnswer{}, ErrNoTargets
	}
	if summary == "" {
		summary = "Used the skills named in the goal"
	} else if len(mentioned) > 0 {
		summary += ", plus the skills named in the goal"
	}
	return GoalAnswer{Targets: targets, Summary: summary + ".", Meta: Meta{Source: SourceRules}}, nil
}

// ExtractSkills finds skill names in text. It cannot judge levels or read PDFs.
func (r *Rules) ExtractSkills(_ context.Context, req ExtractRequest) (ExtractAnswer, error) {
	if len(req.PDF) > 0 {
		return ExtractAnswer{}, fmt.Errorf("reading a PDF: %w", ErrNeedsLLM)
	}
	out := ExtractAnswer{Suggestions: []Suggestion{}, Meta: Meta{Source: SourceRules}}
	g := r.cat.Graph()
	for _, id := range r.cat.MentionedSkills(req.Text) {
		s, _ := g.Skill(id)
		out.Suggestions = append(out.Suggestions, Suggestion{
			SkillID:  id,
			Name:     s.Name,
			Evidence: snippet(req.Text, id, r.cat),
		})
	}
	return out, nil
}

// snippet returns a short excerpt around the first mention of a skill.
func snippet(text string, id skillgraph.ID, c *catalog.Catalog) string {
	lower := strings.ToLower(text)
	idx, size := -1, 0
	for _, n := range c.Names(id) {
		if i := wordIndex(lower, n); i >= 0 && (idx < 0 || i < idx) {
			idx, size = i, len(n)
		}
	}
	if idx < 0 {
		return ""
	}
	start, end := max(0, idx-50), min(len(text), idx+size+50)
	return strings.Join(strings.Fields(text[start:end]), " ")
}

// wordIndex finds needle in s as a whole word.
func wordIndex(s, needle string) int {
	for from := 0; ; {
		i := strings.Index(s[from:], needle)
		if i < 0 {
			return -1
		}
		i += from
		before := i == 0 || !isWordByte(s[i-1])
		after := i+len(needle) >= len(s) || !isWordByte(s[i+len(needle)])
		if before && after {
			return i
		}
		from = i + 1
	}
}

func isWordByte(b byte) bool {
	return b < 128 && (unicode.IsLetter(rune(b)) || unicode.IsDigit(rune(b)))
}

// Argue handles "X before Y", "X first", "X after Y" and "why ...?" with
// dependency reasoning only.
func (r *Rules) Argue(_ context.Context, req ArgueRequest) (ArgueAnswer, error) {
	ans := ArgueAnswer{Meta: Meta{Source: SourceRules}}
	move, ok := r.parseMove(req)
	if !ok {
		ans.Decision = Explain
		ans.Reply = r.explainOrder(req)
		return ans, nil
	}
	return EvaluateMove(r.cat, req, move, ans), nil
}

// parseMove reads a reorder request from the message, using skills on the path.
func (r *Rules) parseMove(req ArgueRequest) (Move, bool) {
	text := " " + strings.ToLower(req.Message) + " "
	onPath := req.Path.Skills()
	var named []skillgraph.ID
	for _, id := range r.cat.MentionedSkills(req.Message) {
		if slices.Contains(onPath, id) {
			named = append(named, id)
		}
	}
	if len(named) == 0 || strings.Contains(text, "why") {
		return Move{}, false
	}
	first := onPath[0]
	switch {
	case len(named) >= 2 && strings.Contains(text, " after "):
		return Move{Skill: named[1], Before: named[0]}, true
	case len(named) >= 2:
		return Move{Skill: named[0], Before: named[1]}, true
	case containsAny(text, " first ", " start with ", " begin with ", " earlier ", " sooner ", " now "):
		return Move{Skill: named[0], Before: first}, true
	}
	return Move{}, false
}

func containsAny(s string, subs ...string) bool {
	return slices.ContainsFunc(subs, func(sub string) bool { return strings.Contains(s, sub) })
}

// explainOrder describes why the path starts where it does.
func (r *Rules) explainOrder(req ArgueRequest) string {
	skills := req.Path.Skills()
	if len(skills) == 0 {
		return "Your path is empty: there is nothing to reorder."
	}
	g := r.cat.Graph()
	var parts []string
	for _, id := range skills {
		s, _ := g.Skill(id)
		var needs []string
		for _, pre := range r.cat.Prereqs(id) {
			if slices.Contains(skills, pre) {
				p, _ := g.Skill(pre)
				needs = append(needs, p.Name)
			}
		}
		if len(needs) > 0 {
			parts = append(parts, fmt.Sprintf("%s comes after %s, which it builds on", s.Name, strings.Join(needs, " and ")))
		}
	}
	reply := "Foundations come first, then the skills built on them, in your goal's order."
	if len(parts) > 0 {
		reply += " " + strings.Join(parts, "; ") + "."
	}
	return reply + ` Ask me to move something, for example "Docker before Go".`
}

// EvaluateMove applies a move and decides whether it is allowed. The verdict
// on hard prerequisites is always made here, in code, whoever proposed the move.
func EvaluateMove(c *catalog.Catalog, req ArgueRequest, m Move, ans ArgueAnswer) ArgueAnswer {
	g := c.Graph()
	skill, _ := g.Skill(m.Skill)
	before, _ := g.Skill(m.Before)
	ans.Move = &m

	if m.Skill == m.Before {
		ans.Decision, ans.Applicable = Explain, false
		ans.Reply = skill.Name + " is already where it is. Name two different skills to reorder."
		return ans
	}
	proposed, argued := ans.Decision, ans.Reply
	if chain := prereqChain(c, m.Skill, m.Before); chain != nil {
		names := make([]string, len(chain))
		for i, id := range chain {
			s, _ := g.Skill(id)
			names[i] = s.Name
		}
		fact := fmt.Sprintf("I can't put %s before %s: %s.", skill.Name, before.Name, describeChain(names))
		switch {
		case proposed == Accept:
			// The LLM wanted to allow it; the dependency check overrules it.
			fact += " (The model suggested allowing this; the prerequisite check overruled it.)"
		case argued != "":
			fact = argued + " " + fact
		}
		ans.Decision, ans.Applicable, ans.Order, ans.Reply = Refuse, false, nil, fact
		return ans
	}
	if proposed == Refuse {
		// Only hard prerequisites can refuse; anything else is an opinion the developer may overrule.
		ans.Decision = Reject
	}

	order := req.Path.MoveSkillBefore(m.Skill, m.Before)
	rebuilt := path.Build(c, req.Gap, order)
	ans.Order = rebuilt.IDs()
	ans.Applicable = true

	// Name the prerequisites that move forward with the skill.
	pulled := pulledForward(req.Path, rebuilt, m.Skill, m.Before)
	if ans.Decision == "" {
		ans.Decision = Accept
	}
	if ans.Reply == "" {
		ans.Reply = fmt.Sprintf("Fine by me: nothing in %s depends on %s, so %s can come first.", before.Name, skill.Name, skill.Name)
	}
	if len(pulled) > 0 {
		verb, pronoun := "moves", "it"
		if len(pulled) > 1 {
			verb, pronoun = "move", "them"
		}
		ans.Reply += fmt.Sprintf(" %s %s up too, because %s needs %s.", joinNames(g, pulled), verb, skill.Name, pronoun)
	}
	return ans
}

// prereqChain returns a prerequisite path from skill down to target
// (skill → ... → target) if skill depends on target, or nil.
func prereqChain(c *catalog.Catalog, skill, target skillgraph.ID) []skillgraph.ID {
	prev := map[skillgraph.ID]skillgraph.ID{}
	queue := []skillgraph.ID{skill}
	seen := map[skillgraph.ID]bool{skill: true}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == target {
			chain := []skillgraph.ID{cur}
			for cur != skill {
				cur = prev[cur]
				chain = append([]skillgraph.ID{cur}, chain...)
			}
			return chain
		}
		for _, p := range c.Prereqs(cur) {
			if !seen[p] {
				seen[p] = true
				prev[p] = cur
				queue = append(queue, p)
			}
		}
	}
	return nil
}

func describeChain(names []string) string {
	if len(names) == 2 {
		return names[0] + " builds directly on " + names[1]
	}
	return strings.Join(names, " builds on ") + ", so the order is fixed"
}

func pulledForward(before, after path.Path, moved, ahead skillgraph.ID) []skillgraph.ID {
	posBefore := map[skillgraph.ID]int{}
	for i, id := range before.Skills() {
		posBefore[id] = i
	}
	aheadPos := posBefore[ahead]
	var out []skillgraph.ID
	afterSkills := after.Skills()
	movedPos := slices.Index(afterSkills, moved)
	for i, id := range afterSkills {
		if i < movedPos && id != moved && posBefore[id] > aheadPos {
			out = append(out, id)
		}
	}
	return out
}

func joinNames(g *skillgraph.Graph, ids []skillgraph.ID) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		s, _ := g.Skill(id)
		names[i] = s.Name
	}
	return strings.Join(names, " and ")
}
