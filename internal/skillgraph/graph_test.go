package skillgraph

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func ptr(id ID) *ID { return &id }

func TestNewValidation(t *testing.T) {
	tests := []struct {
		name    string
		skills  []Skill
		wantErr error
	}{
		{
			name: "valid forest",
			skills: []Skill{
				{ID: 7, Name: "JavaScript"},
				{ID: 26, Name: "TypeScript", ParentID: ptr(7)},
				{ID: 181, Name: "Angular", ParentID: ptr(26)},
			},
		},
		{
			name:    "duplicate id",
			skills:  []Skill{{ID: 1, Name: "PHP"}, {ID: 1, Name: "Laravel"}},
			wantErr: ErrDuplicateID,
		},
		{
			name:    "duplicate name ignoring case",
			skills:  []Skill{{ID: 1, Name: "PHP"}, {ID: 2, Name: " php "}},
			wantErr: ErrDuplicateName,
		},
		{
			name:    "empty name",
			skills:  []Skill{{ID: 1, Name: "  "}},
			wantErr: ErrEmptyName,
		},
		{
			name:    "unknown parent",
			skills:  []Skill{{ID: 4, Name: "Laravel", ParentID: ptr(1)}},
			wantErr: ErrUnknownParent,
		},
		{
			name: "cycle",
			skills: []Skill{
				{ID: 1, Name: "A", ParentID: ptr(2)},
				{ID: 2, Name: "B", ParentID: ptr(1)},
			},
			wantErr: ErrCycle,
		},
		{
			name:    "self parent",
			skills:  []Skill{{ID: 1, Name: "A", ParentID: ptr(1)}},
			wantErr: ErrCycle,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(tt.skills)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("New() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestQueries(t *testing.T) {
	g, err := Load(strings.NewReader(`[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 26, "name": "TypeScript", "parent_id": 7},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 181, "name": "Angular", "parent_id": 26},
		{"id": 1, "name": "PHP", "parent_id": null}
	]`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got := g.Len(); got != 5 {
		t.Errorf("Len() = %d, want 5", got)
	}
	if s, ok := g.Lookup("  typescript "); !ok || s.ID != 26 {
		t.Errorf("Lookup(typescript) = %v, %v; want id 26", s, ok)
	}
	if _, ok := g.Lookup("Rust"); ok {
		t.Error("Lookup(Rust) found a skill that does not exist")
	}
	if got, want := g.Roots(), []ID{1, 7}; !slices.Equal(got, want) {
		t.Errorf("Roots() = %v, want %v", got, want)
	}
	if got, want := g.Children(7), []ID{26, 33}; !slices.Equal(got, want) {
		t.Errorf("Children(7) = %v, want %v", got, want)
	}
	if got, want := g.Ancestors(181), []ID{26, 7}; !slices.Equal(got, want) {
		t.Errorf("Ancestors(181) = %v, want %v", got, want)
	}
	if got := g.All()[0].Name; got != "Angular" {
		t.Errorf("All()[0] = %q, want Angular (sorted by name)", got)
	}
}

func TestLoadFileRepoSkills(t *testing.T) {
	g, err := LoadFile("../../skills.json")
	if err != nil {
		t.Fatalf("the repo's skills.json must load cleanly: %v", err)
	}
	if g.Len() == 0 {
		t.Fatal("skills.json loaded with no skills")
	}
	if _, ok := g.Lookup("Golang"); !ok {
		t.Error("expected Golang in skills.json")
	}
}
