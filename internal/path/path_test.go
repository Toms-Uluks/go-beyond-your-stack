package path

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/catalog"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/gap"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

type fixture struct {
	c  *catalog.Catalog
	id func(string) skillgraph.ID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	g, err := skillgraph.LoadFile("../../skills.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := catalog.New(g)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{c: c, id: func(n string) skillgraph.ID {
		s, ok := g.Lookup(n)
		if !ok {
			t.Fatalf("no skill %q", n)
		}
		return s.ID
	}}
}

// laravelDev is a PHP/Laravel developer aiming at Go backend work.
func (f fixture) laravelDev() *profile.Profile {
	p := &profile.Profile{MinutesPerDay: 20}
	for n, lvl := range map[string]int{"PHP": 4, "Laravel": 4, "MySQL": 3, "Git": 4} {
		p.SetSkill(profile.SkillEntry{SkillID: f.id(n), Level: lvl})
	}
	for _, n := range []string{"Golang", "PostgreSQL", "Docker", "Kubernetes", "Git"} {
		p.Goal.Targets = append(p.Goal.Targets, f.id(n))
	}
	return p
}

func (f fixture) build(p *profile.Profile) Path {
	return Build(f.c, gap.Analyze(f.c, p), p.CustomOrder)
}

func TestBuildRespectsDependencies(t *testing.T) {
	f := newFixture(t)
	p := f.build(f.laravelDev())

	if len(p.Steps) == 0 {
		t.Fatal("empty path")
	}
	if v := p.Check(p.IDs()); len(v) != 0 {
		t.Fatalf("built order violates dependencies: %v", v)
	}
	for _, s := range p.Steps {
		if s.Minutes > catalog.MaxStepMinutes {
			t.Errorf("step %s is %d minutes", s.ID, s.Minutes)
		}
	}

	order := p.Skills()
	pos := func(n string) int { return slices.Index(order, f.id(n)) }
	if !(pos("Linux") < pos("Docker") && pos("Docker") < pos("Kubernetes")) {
		t.Errorf("skill order %v: want Linux < Docker < Kubernetes", order)
	}
	if pos("Git") != -1 {
		t.Error("Git is known and should not be on the path")
	}
}

func TestFastTrackSteps(t *testing.T) {
	f := newFixture(t)
	p := f.build(f.laravelDev())

	s, ok := p.Find("golang/map")
	if !ok {
		t.Fatalf("expected the fast-track Go step; steps: %v", p.IDs())
	}
	if !strings.Contains(s.Title, "PHP") || s.Mode != catalog.ModeFast {
		t.Errorf("fast-track step = %+v, want it to name PHP", s)
	}
	if _, ok := p.Find("golang/tour-basics"); ok {
		t.Error("a PHP developer should skip the Go basics step")
	}
}

func TestCustomOrder(t *testing.T) {
	f := newFixture(t)
	prof := f.laravelDev()
	base := f.build(prof)

	// Ask for Docker before Go. Docker depends on Linux, so Linux must still come first.
	prof.CustomOrder = base.MoveSkillBefore(f.id("Docker"), f.id("Golang"))
	p := f.build(prof)
	if !p.Custom {
		t.Error("custom order not marked")
	}
	if v := p.Check(p.IDs()); len(v) != 0 {
		t.Fatalf("custom order broke dependencies: %v", v)
	}
	order := p.Skills()
	if slices.Index(order, f.id("Docker")) > slices.Index(order, f.id("Golang")) {
		t.Errorf("Docker should come before Go now: %v", order)
	}
}

func TestCheckFindsViolations(t *testing.T) {
	f := newFixture(t)
	p := f.build(f.laravelDev())

	bad := p.MoveSkillBefore(f.id("Kubernetes"), f.id("Linux"))
	v := p.Check(bad)
	if len(v) == 0 {
		t.Fatal("Kubernetes before Linux should violate dependencies")
	}
	if !strings.Contains(v[0].String(), "needs") {
		t.Errorf("violation text = %q", v[0])
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"React.js": "react-js", "C#": "c-sharp", "C++": "cpp", "AWS S3": "aws-s3", ".NET Core": "net-core"} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTrack(t *testing.T) {
	f := newFixture(t)
	day := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, time.UTC) }

	tests := []struct {
		name       string
		doneOn     []time.Time // the first len(doneOn) steps, finished at these times
		now        time.Time
		wantMissed int
		wantRecap  bool
		wantMsg    string
		check      func(t *testing.T, p Path, pr Progress)
	}{
		{
			name:    "fresh start",
			now:     day(10, 8),
			wantMsg: "Start with",
			check: func(t *testing.T, p Path, pr Progress) {
				if pr.Next == nil || pr.Next.ID != p.Steps[0].ID {
					t.Errorf("Next = %v, want first step", pr.Next)
				}
				if total := minutes(pr.Today); total > 20 && len(pr.Today) > 1 {
					t.Errorf("today = %d minutes over %d steps, want ≤ 20", total, len(pr.Today))
				}
			},
		},
		{
			name:    "session done for today",
			doneOn:  []time.Time{day(10, 8), day(10, 8)},
			now:     day(10, 9),
			wantMsg: "",
			check: func(t *testing.T, p Path, pr Progress) {
				if pr.Done != 2 || pr.Next.ID != p.Steps[2].ID {
					t.Errorf("done=%d next=%v", pr.Done, pr.Next)
				}
			},
		},
		{
			name:       "missed one day",
			doneOn:     []time.Time{day(8, 8)},
			now:        day(10, 8),
			wantMissed: 1,
			wantMsg:    "missed yesterday",
		},
		{
			name:       "back after a long break gets a recap, not a backlog",
			doneOn:     []time.Time{day(1, 8), day(2, 8)},
			now:        day(10, 8),
			wantMissed: 7,
			wantRecap:  true,
			wantMsg:    "No catch-up pile",
			check: func(t *testing.T, p Path, pr Progress) {
				if pr.Recap.Minutes != recapMinutes || !strings.HasPrefix(pr.Recap.Title, "Recap: ") {
					t.Errorf("recap = %+v", pr.Recap)
				}
				if minutes(pr.Today) > 25 {
					t.Errorf("today = %d minutes: a break must not pile up work", minutes(pr.Today))
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prof := f.laravelDev()
			p := f.build(prof)
			for i, at := range tt.doneOn {
				prof.MarkDone(p.Steps[i].ID, at)
			}
			pr := Track(p, prof, tt.now)
			if pr.MissedDays != tt.wantMissed {
				t.Errorf("MissedDays = %d, want %d", pr.MissedDays, tt.wantMissed)
			}
			if (pr.Recap != nil) != tt.wantRecap {
				t.Errorf("Recap = %v, want present=%v", pr.Recap, tt.wantRecap)
			}
			if !strings.Contains(pr.Message, tt.wantMsg) {
				t.Errorf("Message = %q, want it to contain %q", pr.Message, tt.wantMsg)
			}
			if tt.check != nil {
				tt.check(t, p, pr)
			}
		})
	}
}

func TestFinishDateMovesAfterMissedDay(t *testing.T) {
	f := newFixture(t)
	prof := f.laravelDev()
	p := f.build(prof)
	prof.MarkDone(p.Steps[0].ID, time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))

	onTime := Track(p, prof, time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)).FinishBy
	late := Track(p, prof, time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)).FinishBy
	if got := late.Sub(onTime).Hours() / 24; got != 2 {
		t.Errorf("finish moved by %.0f days after missing 2, want 2", got)
	}
}

func TestCompare(t *testing.T) {
	f := newFixture(t)
	prof := f.laravelDev()
	before := f.build(prof)
	prof.MarkDone("golang/map", time.Now())
	prof.MarkDone("linux/install", time.Now())

	// Drop Kubernetes from the goal and learn Redis instead.
	prof.RemoveFromGap(f.id("Kubernetes"))
	prof.AddToGap(f.id("Redis"))
	after := f.build(prof)

	d := Compare(before, after, prof)
	if !d.Changed() {
		t.Fatal("expected a change")
	}
	has := func(steps []Step, skill string) bool {
		return slices.ContainsFunc(steps, func(s Step) bool { return s.SkillName == skill })
	}
	if !has(d.Dropped, "Kubernetes") || !has(d.Added, "Redis") {
		t.Errorf("dropped=%v added=%v", d.Dropped, d.Added)
	}
	if d.DoneKept != 2 || len(d.DoneLost) != 0 {
		t.Errorf("done kept=%d lost=%v, want both finished steps kept", d.DoneKept, d.DoneLost)
	}
}

func minutes(steps []Step) int {
	n := 0
	for _, s := range steps {
		n += s.Minutes
	}
	return n
}
