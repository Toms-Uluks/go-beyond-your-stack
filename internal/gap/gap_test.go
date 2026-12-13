package gap

import (
	"slices"
	"testing"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/catalog"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

func setup(t *testing.T) (*catalog.Catalog, func(string) skillgraph.ID) {
	t.Helper()
	g, err := skillgraph.LoadFile("../../skills.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := catalog.New(g)
	if err != nil {
		t.Fatal(err)
	}
	return c, func(n string) skillgraph.ID {
		s, ok := g.Lookup(n)
		if !ok {
			t.Fatalf("no skill %q", n)
		}
		return s.ID
	}
}

func TestAnalyze(t *testing.T) {
	c, id := setup(t)

	tests := []struct {
		name    string
		skills  map[string]int
		targets []string
		added   []string
		removed []string
		want    map[string]Status // skill -> status; absent from map means "not checked"
		absent  []string          // skills that must not appear
	}{
		{
			name:    "laravel dev going to go backend",
			skills:  map[string]int{"PHP": 4, "Laravel": 4, "MySQL": 3, "Git": 4, "Docker": 2},
			targets: []string{"Golang", "REST API", "PostgreSQL", "Docker", "Git", "Kubernetes"},
			want: map[string]Status{
				"Golang":     FastTrack, // via PHP
				"REST API":   Skip,      // via Laravel
				"PostgreSQL": FastTrack, // via MySQL
				"Docker":     BrushUp,   // level 2
				"Git":        Have,
				"Kubernetes": Missing,
				"Linux":      Missing, // prerequisite of Docker and Kubernetes
			},
			absent: []string{"SQL"}, // prerequisite of PostgreSQL, but covered by MySQL: dropped as noise
		},
		{
			name:    "manual add and remove",
			skills:  map[string]int{"JavaScript": 4},
			targets: []string{"TypeScript", "React.js"},
			added:   []string{"Vite"},
			removed: []string{"React.js"},
			want:    map[string]Status{"TypeScript": FastTrack, "Vite": Missing},
			absent:  []string{"React.js", "HTML", "CSS"}, // removed skill does not pull in its prereqs
		},
		{
			name:    "removed prerequisite is not pulled in",
			targets: []string{"Kubernetes"},
			removed: []string{"Linux"},
			want:    map[string]Status{"Kubernetes": Missing, "Docker": Missing},
			absent:  []string{"Linux"},
		},
		{
			name:    "low level in source skill does not fast-track",
			skills:  map[string]int{"PHP": 1},
			targets: []string{"Golang"},
			want:    map[string]Status{"Golang": Missing},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &profile.Profile{}
			for n, lvl := range tt.skills {
				p.SetSkill(profile.SkillEntry{SkillID: id(n), Level: lvl})
			}
			for _, n := range tt.targets {
				p.Goal.Targets = append(p.Goal.Targets, id(n))
			}
			for _, n := range tt.added {
				p.AddToGap(id(n))
			}
			for _, n := range tt.removed {
				p.RemoveFromGap(id(n))
			}

			res := Analyze(c, p)
			for n, want := range tt.want {
				it, ok := res.Find(id(n))
				if !ok {
					t.Errorf("%s missing from result", n)
					continue
				}
				if it.Status != want {
					t.Errorf("%s: status %s (%s), want %s", n, it.Status, it.Reason, want)
				}
			}
			for _, n := range tt.absent {
				if _, ok := res.Find(id(n)); ok {
					t.Errorf("%s should not be in the result", n)
				}
			}
		})
	}
}

func TestPrereqOriginAndReason(t *testing.T) {
	c, id := setup(t)
	p := &profile.Profile{Goal: profile.Goal{Targets: []skillgraph.ID{id("Kubernetes")}}}
	res := Analyze(c, p)

	linux, ok := res.Find(id("Linux"))
	if !ok {
		t.Fatal("Linux not pulled in")
	}
	if linux.Origin != FromPrereq || !slices.Contains(linux.For, id("Kubernetes")) || !slices.Contains(linux.For, id("Docker")) {
		t.Fatalf("Linux item = %+v, want prerequisite for Kubernetes and Docker", linux)
	}
	if got := len(res.ToLearn()); got != 3 {
		t.Errorf("ToLearn = %d items, want 3 (Kubernetes, Docker, Linux)", got)
	}
}
