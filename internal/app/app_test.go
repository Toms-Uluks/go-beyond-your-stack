package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/advisor"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/catalog"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/importer"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/path"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/store"
)

type fixture struct {
	svc *Service
	id  func(string) skillgraph.ID
	now *time.Time
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	g, err := skillgraph.LoadFile("../../skills.json")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.New(g)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	adv := advisor.NewFallback(nil, advisor.NewRules(cat), time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	svc := New(cat, st, adv, importer.NewFetcher())
	now := time.Date(2026, 12, 7, 8, 30, 0, 0, time.UTC)
	svc.SetClock(func() time.Time { return now })
	return fixture{svc: svc, now: &now, id: func(n string) skillgraph.ID {
		s, ok := g.Lookup(n)
		if !ok {
			t.Fatalf("no skill %q", n)
		}
		return s.ID
	}}
}

func TestEndToEnd(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	p, err := f.svc.Create("Ada", 20, []profile.SkillEntry{
		{SkillID: f.id("PHP"), Level: 4, Years: 6},
		{SkillID: f.id("Laravel"), Level: 4, Years: 5},
		{SkillID: f.id("MySQL"), Level: 3, Years: 5},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Goal through the agent (rules here: no API key).
	gr, err := f.svc.SetGoal(ctx, p.ID, profile.GoalRole, "Go backend developer")
	if err != nil {
		t.Fatal(err)
	}
	if gr.Goal.Meta.Source != advisor.SourceRules || !strings.Contains(gr.Goal.Meta.FallbackReason, "ANTHROPIC_API_KEY") {
		t.Errorf("goal meta = %+v", gr.Goal.Meta)
	}
	if len(gr.Path.Steps) == 0 || len(gr.Diff.Added) != len(gr.Path.Steps) {
		t.Fatalf("first goal should add every step: %d steps, %d added", len(gr.Path.Steps), len(gr.Diff.Added))
	}

	// Do today's session.
	first := gr.Progress.Next.ID
	ch, err := f.svc.CompleteStep(p.ID, first)
	if err != nil {
		t.Fatal(err)
	}
	if ch.Progress.Done != 1 || ch.Progress.Next.ID == first {
		t.Fatalf("progress after one step = %+v", ch.Progress)
	}

	// Change the path: leave Redis out. The finished step must stay finished.
	ch, err = f.svc.RemoveFromGap(p.ID, f.id("Redis"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(ch.Diff.Dropped, func(s path.Step) bool { return s.SkillName == "Redis" }) || ch.Diff.DoneKept != 1 {
		t.Errorf("diff after removing Redis = %+v", ch.Diff)
	}

	// Argue, then apply the order.
	ans, err := f.svc.Argue(ctx, p.ID, "Docker before Go please")
	if err != nil {
		t.Fatal(err)
	}
	if !ans.Applicable {
		t.Fatalf("argue = %+v", ans)
	}
	ch, err = f.svc.ApplyOrder(p.ID, ans.Order)
	if err != nil {
		t.Fatal(err)
	}
	if !ch.Path.Custom || !ch.Diff.Reordered {
		t.Errorf("order not applied: custom=%v diff=%+v", ch.Path.Custom, ch.Diff)
	}

	// Two days off: recap, not a backlog.
	*f.now = f.now.AddDate(0, 0, 3)
	v, err := f.svc.View(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v.Progress.MissedDays != 2 || v.Progress.Recap == nil {
		t.Errorf("after a break: %+v", v.Progress)
	}
}

func TestInvalidInput(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	p, _ := f.svc.Create("Ada", 20, nil)

	tests := []struct {
		name string
		run  func() error
	}{
		{"bad level", func() error {
			_, err := f.svc.SetSkill(p.ID, profile.SkillEntry{SkillID: f.id("PHP"), Level: 7})
			return err
		}},
		{"unmappable goal", func() error {
			_, err := f.svc.SetGoal(ctx, p.ID, profile.GoalProject, "bake sourdough")
			return err
		}},
		{"bad goal kind", func() error {
			_, err := f.svc.SetGoal(ctx, p.ID, "dream", "Go")
			return err
		}},
		{"step not on path", func() error {
			_, err := f.svc.CompleteStep(p.ID, "nope/never")
			return err
		}},
		{"argue with empty path", func() error {
			_, err := f.svc.Argue(ctx, p.ID, "Docker first")
			return err
		}},
		{"pdf without llm", func() error {
			_, err := f.svc.ExtractSkills(ctx, advisor.ExtractRequest{PDF: []byte("%PDF")})
			return err
		}},
		{"unknown role", func() error {
			_, err := f.svc.SetRole(p.ID, "astronaut")
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var inv InvalidError
			if err := tt.run(); !errors.As(err, &inv) {
				t.Fatalf("err = %v, want InvalidError", err)
			}
		})
	}
}

func TestNotFound(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.View("missing"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("View: %v", err)
	}
	if _, err := f.svc.SetGoal(context.Background(), "missing", profile.GoalRole, "Go"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("SetGoal: %v", err)
	}
}

func TestSetRole(t *testing.T) {
	f := newFixture(t)
	p, _ := f.svc.Create("Ada", 20, nil)
	ch, err := f.svc.SetRole(p.ID, "devops")
	if err != nil {
		t.Fatal(err)
	}
	if ch.Profile.Goal.Source != "catalog" || !slices.Contains(ch.Profile.Goal.Targets, f.id("Kubernetes")) {
		t.Errorf("goal = %+v", ch.Profile.Goal)
	}
}
