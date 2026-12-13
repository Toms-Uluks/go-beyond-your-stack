// Package app is Pathfinder's use-case layer. The JSON API and the web UI both
// call it, so they cannot drift apart. Every change to a profile returns the
// new view and a diff of the learning path, which is how the progress check
// answers "what happens if the path changes".
package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/advisor"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/catalog"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/gap"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/importer"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/path"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

// Store is the persistence the service needs.
type Store interface {
	List() []profile.Profile
	Get(id string) (profile.Profile, error)
	Create(p profile.Profile) (profile.Profile, error)
	Update(id string, fn func(*profile.Profile) error) (profile.Profile, error)
	Delete(id string) error
}

// InvalidError marks errors caused by bad input.
type InvalidError struct{ Err error }

func (e InvalidError) Error() string { return e.Err.Error() }
func (e InvalidError) Unwrap() error { return e.Err }

func invalid(format string, args ...any) error {
	return InvalidError{fmt.Errorf(format, args...)}
}

// PageFetcher downloads a web page as text.
type PageFetcher interface {
	FetchText(ctx context.Context, url string) (string, error)
}

// Service runs Pathfinder's use cases.
type Service struct {
	cat     *catalog.Catalog
	store   Store
	adv     advisor.Advisor
	fetcher PageFetcher
	now     func() time.Time
}

// New returns a Service.
func New(cat *catalog.Catalog, store Store, adv advisor.Advisor, fetcher PageFetcher) *Service {
	return &Service{cat: cat, store: store, adv: adv, fetcher: fetcher, now: time.Now}
}

// SetClock replaces the clock; for tests and demos of missed days.
func (s *Service) SetClock(now func() time.Time) { s.now = now }

// Catalog returns the catalog the service uses.
func (s *Service) Catalog() *catalog.Catalog { return s.cat }

// View is everything derived from one profile.
type View struct {
	Profile  profile.Profile `json:"profile"`
	Gap      gap.Result      `json:"gap"`
	Path     path.Path       `json:"path"`
	Progress path.Progress   `json:"progress"`
}

// Change is a view after an edit, plus what the edit did to the path.
type Change struct {
	View
	Diff path.Diff `json:"diff"`
}

func (s *Service) build(p *profile.Profile) (gap.Result, path.Path) {
	res := gap.Analyze(s.cat, p)
	return res, path.Build(s.cat, res, p.CustomOrder)
}

func (s *Service) view(p profile.Profile) View {
	res, pth := s.build(&p)
	return View{Profile: p, Gap: res, Path: pth, Progress: path.Track(pth, &p, s.now())}
}

// List returns all profiles.
func (s *Service) List() []profile.Profile { return s.store.List() }

// View returns a profile with its gap, path and progress.
func (s *Service) View(id string) (View, error) {
	p, err := s.store.Get(id)
	if err != nil {
		return View{}, err
	}
	return s.view(p), nil
}

// Create makes a new profile.
func (s *Service) Create(name string, minutesPerDay int, skills []profile.SkillEntry) (profile.Profile, error) {
	p := profile.Profile{Name: strings.TrimSpace(name), MinutesPerDay: minutesPerDay}
	if p.MinutesPerDay == 0 {
		p.MinutesPerDay = profile.DefaultMinutesPerDay
	}
	for _, e := range skills {
		p.SetSkill(e)
	}
	if err := p.Validate(s.cat.Graph()); err != nil {
		return profile.Profile{}, InvalidError{err}
	}
	return s.store.Create(p)
}

// Delete removes a profile.
func (s *Service) Delete(id string) error { return s.store.Delete(id) }

// change applies fn, validates, saves and reports the effect on the path.
func (s *Service) change(id string, fn func(*profile.Profile) error) (Change, error) {
	var before path.Path
	p, err := s.store.Update(id, func(p *profile.Profile) error {
		_, before = s.build(p)
		if err := fn(p); err != nil {
			return err
		}
		if err := p.Validate(s.cat.Graph()); err != nil {
			return InvalidError{err}
		}
		return nil
	})
	if err != nil {
		return Change{}, err
	}
	v := s.view(p)
	return Change{View: v, Diff: path.Compare(before, v.Path, &p)}, nil
}

// SetSkill adds or updates a skill.
func (s *Service) SetSkill(id string, e profile.SkillEntry) (Change, error) {
	if err := profile.ValidateEntry(s.cat.Graph(), e); err != nil {
		return Change{}, InvalidError{err}
	}
	return s.change(id, func(p *profile.Profile) error { p.SetSkill(e); return nil })
}

// SetSkills adds or updates several skills at once (for example after an import review).
func (s *Service) SetSkills(id string, entries []profile.SkillEntry) (Change, error) {
	for _, e := range entries {
		if err := profile.ValidateEntry(s.cat.Graph(), e); err != nil {
			return Change{}, InvalidError{err}
		}
	}
	return s.change(id, func(p *profile.Profile) error {
		for _, e := range entries {
			p.SetSkill(e)
		}
		return nil
	})
}

// RemoveSkill deletes a skill from the profile.
func (s *Service) RemoveSkill(id string, skill skillgraph.ID) (Change, error) {
	return s.change(id, func(p *profile.Profile) error { p.RemoveSkill(skill); return nil })
}

// SetMinutesPerDay changes the daily budget.
func (s *Service) SetMinutesPerDay(id string, minutes int) (Change, error) {
	return s.change(id, func(p *profile.Profile) error { p.MinutesPerDay = minutes; return nil })
}

// GoalResult is a goal change and how the goal was understood.
type GoalResult struct {
	Change
	Goal advisor.GoalAnswer `json:"goal"`
}

// SetGoal maps a free-text goal to skills (through the agent) and saves it.
func (s *Service) SetGoal(ctx context.Context, id string, kind profile.GoalKind, text string) (GoalResult, error) {
	text = strings.TrimSpace(text)
	if !kind.Valid() {
		return GoalResult{}, InvalidError{profile.ErrBadGoalKind}
	}
	if text == "" {
		return GoalResult{}, invalid("describe your goal")
	}
	if _, err := s.store.Get(id); err != nil {
		return GoalResult{}, err
	}
	// Ask the agent before taking the store lock: the call can take seconds.
	ans, err := s.adv.ResolveGoal(ctx, advisor.GoalRequest{Kind: kind, Text: text})
	if errors.Is(err, advisor.ErrNoTargets) {
		return GoalResult{}, invalid("couldn't map %q to skills; try naming a role or the technologies, or pick a role", text)
	}
	if err != nil {
		return GoalResult{}, err
	}
	ch, err := s.change(id, func(p *profile.Profile) error {
		p.Goal = profile.Goal{Kind: kind, Text: text, Targets: ans.Targets, Source: string(ans.Meta.Source)}
		p.ResetGapEdits()
		p.CustomOrder = nil
		return nil
	})
	return GoalResult{Change: ch, Goal: ans}, err
}

// SetRole sets the goal to a catalog role without asking the agent.
func (s *Service) SetRole(id, roleKey string) (Change, error) {
	role, ok := s.cat.Role(roleKey)
	if !ok {
		return Change{}, invalid("unknown role %q", roleKey)
	}
	return s.change(id, func(p *profile.Profile) error {
		p.Goal = profile.Goal{Kind: profile.GoalRole, Text: role.Name, Targets: slices.Clone(role.Skills), Source: "catalog"}
		p.ResetGapEdits()
		p.CustomOrder = nil
		return nil
	})
}

// AddToGap asks to learn a skill on top of the goal.
func (s *Service) AddToGap(id string, skill skillgraph.ID) (Change, error) {
	return s.change(id, func(p *profile.Profile) error { p.AddToGap(skill); return nil })
}

// RemoveFromGap leaves a skill out of the gap.
func (s *Service) RemoveFromGap(id string, skill skillgraph.ID) (Change, error) {
	return s.change(id, func(p *profile.Profile) error { p.RemoveFromGap(skill); return nil })
}

// ResetGap clears manual gap edits.
func (s *Service) ResetGap(id string) (Change, error) {
	return s.change(id, func(p *profile.Profile) error { p.ResetGapEdits(); return nil })
}

// CompleteStep marks a step done.
func (s *Service) CompleteStep(id, stepID string) (Change, error) {
	return s.change(id, func(p *profile.Profile) error {
		if _, pth := s.build(p); !slices.Contains(pth.IDs(), stepID) {
			return invalid("step %q is not on the path", stepID)
		}
		p.MarkDone(stepID, s.now())
		return nil
	})
}

// UndoStep marks a step not done.
func (s *Service) UndoStep(id, stepID string) (Change, error) {
	return s.change(id, func(p *profile.Profile) error { p.Undo(stepID); return nil })
}

// Argue lets the developer push back on the order of their path.
func (s *Service) Argue(ctx context.Context, id, message string) (advisor.ArgueAnswer, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return advisor.ArgueAnswer{}, invalid("say what you'd like to change")
	}
	if len(message) > 1000 {
		return advisor.ArgueAnswer{}, invalid("keep it under 1000 characters")
	}
	p, err := s.store.Get(id)
	if err != nil {
		return advisor.ArgueAnswer{}, err
	}
	res, pth := s.build(&p)
	if len(pth.Steps) == 0 {
		return advisor.ArgueAnswer{}, invalid("your path is empty; set a goal first")
	}
	return s.adv.Argue(ctx, advisor.ArgueRequest{Message: message, Profile: &p, Gap: res, Path: pth})
}

// ApplyOrder saves a step order (normally one the arguer produced). Dependencies
// still win: Build pulls prerequisites forward, so the result is always valid.
func (s *Service) ApplyOrder(id string, order []string) (Change, error) {
	if len(order) == 0 {
		return Change{}, invalid("empty order")
	}
	return s.change(id, func(p *profile.Profile) error {
		_, pth := s.build(p)
		known := pth.IDs()
		for _, stepID := range order {
			if !slices.Contains(known, stepID) {
				return invalid("step %q is not on the path", stepID)
			}
		}
		p.CustomOrder = slices.Clone(order)
		return nil
	})
}

// ResetOrder goes back to the default order.
func (s *Service) ResetOrder(id string) (Change, error) {
	return s.change(id, func(p *profile.Profile) error { p.CustomOrder = nil; return nil })
}

// ExtractSkills reads skills from a document for the developer to review.
// Nothing is saved: the developer accepts suggestions with SetSkills.
func (s *Service) ExtractSkills(ctx context.Context, req advisor.ExtractRequest) (advisor.ExtractAnswer, error) {
	if strings.TrimSpace(req.Text) == "" && len(req.PDF) == 0 {
		return advisor.ExtractAnswer{}, invalid("paste some text or upload a PDF")
	}
	ans, err := s.adv.ExtractSkills(ctx, req)
	if errors.Is(err, advisor.ErrNeedsLLM) {
		return advisor.ExtractAnswer{}, InvalidError{fmt.Errorf("%w; paste the text instead", err)}
	}
	return ans, err
}

// ImportURL reads a portfolio page and extracts skills from its text.
func (s *Service) ImportURL(ctx context.Context, url string) (advisor.ExtractAnswer, error) {
	text, err := s.fetcher.FetchText(ctx, url)
	if err != nil {
		// Every fetch failure is about the address or the page the user gave.
		return advisor.ExtractAnswer{}, InvalidError{fmt.Errorf("couldn't read that page: %w", err)}
	}
	return s.ExtractSkills(ctx, advisor.ExtractRequest{Text: text})
}

// ImportPDF extracts skills from an uploaded PDF (a CV or a LinkedIn "Save to PDF" export).
func (s *Service) ImportPDF(ctx context.Context, data []byte) (advisor.ExtractAnswer, error) {
	if err := importer.CheckPDF(data); err != nil {
		return advisor.ExtractAnswer{}, InvalidError{err}
	}
	return s.ExtractSkills(ctx, advisor.ExtractRequest{PDF: data})
}
