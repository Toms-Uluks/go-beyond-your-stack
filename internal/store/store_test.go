package store

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	created, err := s.Create(profile.Profile{Name: "Ada", MinutesPerDay: 20,
		Skills: []profile.SkillEntry{{SkillID: 1, Level: 4, Years: 5}}})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.CreatedAt.IsZero() {
		t.Fatalf("Create did not set id/timestamps: %+v", created)
	}

	if _, err := s.Update(created.ID, func(p *profile.Profile) error {
		p.SetSkill(profile.SkillEntry{SkillID: 52, Level: 1})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Get(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Skills) != 2 || got.Name != "Ada" {
		t.Fatalf("reloaded profile = %+v", got)
	}
}

func TestUpdateErrorLeavesProfileUnchanged(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "data.json"))
	p, _ := s.Create(profile.Profile{Name: "Ada"})

	boom := errors.New("boom")
	_, err := s.Update(p.ID, func(p *profile.Profile) error {
		p.Name = "changed"
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("Update error = %v, want boom", err)
	}
	if got, _ := s.Get(p.ID); got.Name != "Ada" {
		t.Fatalf("name = %q, want unchanged", got.Name)
	}
}

func TestGetReturnsCopy(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "data.json"))
	p, _ := s.Create(profile.Profile{Name: "Ada", Skills: []profile.SkillEntry{{SkillID: 1, Level: 3}}})
	got, _ := s.Get(p.ID)
	got.Skills[0].Level = 5
	if again, _ := s.Get(p.ID); again.Skills[0].Level != 3 {
		t.Fatal("mutating a returned profile changed the store")
	}
}

func TestNotFound(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "data.json"))
	if _, err := s.Get("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get = %v", err)
	}
	if err := s.Delete("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete = %v", err)
	}
	if _, err := s.Update("nope", func(*profile.Profile) error { return nil }); !errors.Is(err, ErrNotFound) {
		t.Errorf("Update = %v", err)
	}
}

func TestConcurrentUpdates(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "data.json"))
	p, _ := s.Create(profile.Profile{Name: "Ada"})

	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = s.Update(p.ID, func(p *profile.Profile) error {
				p.SetSkill(profile.SkillEntry{SkillID: skillgraph.ID(1000 + i), Level: 1})
				return nil
			})
		}()
	}
	wg.Wait()
	if got, _ := s.Get(p.ID); len(got.Skills) != 20 {
		t.Fatalf("skills = %d, want 20 (lost updates)", len(got.Skills))
	}
}

func TestCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("Open should fail on a corrupt file")
	}
}
