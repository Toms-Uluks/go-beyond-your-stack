package catalog

import (
	"slices"
	"testing"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

func repoCatalog(t *testing.T) *Catalog {
	t.Helper()
	g, err := skillgraph.LoadFile("../../skills.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(g)
	if err != nil {
		t.Fatalf("built-in catalog must resolve against skills.json: %v", err)
	}
	return c
}

func name(t *testing.T, c *Catalog, n string) skillgraph.ID {
	t.Helper()
	s, ok := c.Graph().Lookup(n)
	if !ok {
		t.Fatalf("no skill %q", n)
	}
	return s.ID
}

func TestCatalogLoads(t *testing.T) {
	c := repoCatalog(t)
	if len(c.Roles()) < 5 {
		t.Fatalf("roles = %d", len(c.Roles()))
	}
	if got := c.Prereqs(name(t, c, "Kubernetes")); !slices.Contains(got, name(t, c, "Docker")) {
		t.Errorf("Kubernetes prereqs = %v, want Docker in them", got)
	}
}

func TestSteps(t *testing.T) {
	c := repoCatalog(t)
	tests := []struct {
		skill    string
		mode     StepMode
		wantKey  string
		minSteps int
	}{
		{"Golang", ModeFull, "tour-basics", 6},
		{"Golang", ModeFast, "map", 4},
		{"Docker", ModeFull, "dockerfile", 3},
		{"Docker", ModeFast, "map", 2}, // curated Docker has no fast variant: falls back to the tool template
		{"Kubernetes", ModeFull, "install", 3},
		{"React.js", ModeFull, "scaffold", 3},
		{"Golang", ModeBrushUp, "refresh", 2},
	}
	for _, tt := range tests {
		t.Run(tt.skill+"/"+string(tt.mode), func(t *testing.T) {
			steps := c.Steps(name(t, c, tt.skill), tt.mode)
			if len(steps) < tt.minSteps {
				t.Fatalf("got %d steps, want at least %d", len(steps), tt.minSteps)
			}
			if !slices.ContainsFunc(steps, func(s StepSpec) bool { return s.Key == tt.wantKey }) {
				t.Errorf("no step %q in %v", tt.wantKey, steps)
			}
			for _, s := range steps {
				if s.Minutes > MaxStepMinutes {
					t.Errorf("step %q is %d minutes", s.Key, s.Minutes)
				}
			}
		})
	}
}

func TestMatchRoles(t *testing.T) {
	c := repoCatalog(t)
	tests := []struct {
		text string
		want string // first role key, "" for none
	}{
		{"I want to become a Go backend developer", "go-backend"},
		{"Move into DevOps and Kubernetes", "devops"},
		{"frontend work with React", "react-frontend"},
		{"Build a RAG chatbot as an AI engineer", "ai-engineer"},
		{"knit a scarf", ""},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			got := c.MatchRoles(tt.text)
			switch {
			case tt.want == "" && len(got) != 0:
				t.Fatalf("matched %s, want none", got[0].Key)
			case tt.want != "" && (len(got) == 0 || got[0].Key != tt.want):
				t.Fatalf("got %v, want %s first", got, tt.want)
			}
		})
	}
}

func TestMentionedSkills(t *testing.T) {
	c := repoCatalog(t)
	got := c.MentionedSkills("A CLI in Go, storing data in Postgres, shipped with Docker. Not golang twice.")
	want := []skillgraph.ID{name(t, c, "Golang"), name(t, c, "PostgreSQL"), name(t, c, "Docker")}
	if !slices.Equal(got, want) {
		t.Fatalf("MentionedSkills = %v, want %v", got, want)
	}
}

func TestLookupAlias(t *testing.T) {
	c := repoCatalog(t)
	for alias, want := range map[string]string{"k8s": "Kubernetes", "Postgres": "PostgreSQL", "Golang": "Golang"} {
		if s, ok := c.LookupAlias(alias); !ok || s.Name != want {
			t.Errorf("LookupAlias(%q) = %v, %v; want %s", alias, s, ok, want)
		}
	}
}
