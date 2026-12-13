package profile

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

func testGraph(t *testing.T) *skillgraph.Graph {
	t.Helper()
	g, err := skillgraph.Load(strings.NewReader(`[
		{"id": 1, "name": "PHP", "parent_id": null},
		{"id": 4, "name": "Laravel", "parent_id": 1},
		{"id": 52, "name": "Golang", "parent_id": null}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestValidate(t *testing.T) {
	g := testGraph(t)
	valid := func() Profile {
		return Profile{
			Name:          "Ada",
			Skills:        []SkillEntry{{SkillID: 1, Level: 4, Years: 6}},
			Goal:          Goal{Kind: GoalStack, Text: "Go", Targets: []skillgraph.ID{52}},
			MinutesPerDay: 20,
		}
	}

	tests := []struct {
		name    string
		mutate  func(*Profile)
		wantErr error
	}{
		{"valid", func(*Profile) {}, nil},
		{"no name", func(p *Profile) { p.Name = " " }, ErrNoName},
		{"level too high", func(p *Profile) { p.Skills[0].Level = 6 }, ErrBadLevel},
		{"level zero", func(p *Profile) { p.Skills[0].Level = 0 }, ErrBadLevel},
		{"negative years", func(p *Profile) { p.Skills[0].Years = -1 }, ErrBadYears},
		{"unknown skill", func(p *Profile) { p.Skills[0].SkillID = 999 }, ErrUnknownSkill},
		{"duplicate skill", func(p *Profile) { p.Skills = append(p.Skills, p.Skills[0]) }, ErrDuplicateSkill},
		{"bad goal kind", func(p *Profile) { p.Goal.Kind = "dream" }, ErrBadGoalKind},
		{"unknown target", func(p *Profile) { p.Goal.Targets = []skillgraph.ID{999} }, ErrUnknownSkill},
		{"unknown added", func(p *Profile) { p.Added = []skillgraph.ID{999} }, ErrUnknownSkill},
		{"minutes too low", func(p *Profile) { p.MinutesPerDay = 2 }, ErrBadMinutes},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := valid()
			tt.mutate(&p)
			err := p.Validate(g)
			if tt.wantErr == nil && err != nil {
				t.Fatalf("Validate() = %v, want nil", err)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("Validate() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestSkillEdits(t *testing.T) {
	p := Profile{}
	p.SetSkill(SkillEntry{SkillID: 1, Level: 2})
	p.SetSkill(SkillEntry{SkillID: 1, Level: 4})
	if e, ok := p.LevelOf(1); !ok || e.Level != 4 || len(p.Skills) != 1 {
		t.Fatalf("SetSkill should replace: got %+v", p.Skills)
	}
	if !p.RemoveSkill(1) || p.RemoveSkill(1) {
		t.Fatal("RemoveSkill should report true once, then false")
	}
}

func TestGapEditsAreExclusive(t *testing.T) {
	p := Profile{}
	p.AddToGap(4)
	p.RemoveFromGap(4)
	if slices.Contains(p.Added, 4) || !slices.Contains(p.Removed, 4) {
		t.Fatalf("after remove: added=%v removed=%v", p.Added, p.Removed)
	}
	p.AddToGap(4)
	p.AddToGap(4)
	if !slices.Equal(p.Added, []skillgraph.ID{4}) || len(p.Removed) != 0 {
		t.Fatalf("after add: added=%v removed=%v", p.Added, p.Removed)
	}
}

func TestProgress(t *testing.T) {
	p := Profile{}
	day1 := time.Date(2026, 12, 1, 8, 40, 0, 0, time.UTC)
	day2 := day1.AddDate(0, 0, 1)
	p.MarkDone("s1", day1)
	p.MarkDone("s2", day2)
	if !p.IsDone("s1") || !p.Progress.StartedOn.Equal(day1) || !p.Progress.LastActive.Equal(day2) {
		t.Fatalf("progress = %+v", p.Progress)
	}
	p.Undo("s1")
	if p.IsDone("s1") {
		t.Fatal("Undo should clear the step")
	}
}
