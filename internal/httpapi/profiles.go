package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/store"
)

// skillInput lets API clients name a skill by ID or by name.
type skillInput struct {
	SkillID skillgraph.ID `json:"skill_id"`
	Skill   string        `json:"skill"`
	Level   int           `json:"level"`
	Years   float64       `json:"years"`
}

func (s *Server) resolveSkill(in skillInput) (profile.SkillEntry, error) {
	id := in.SkillID
	if id == 0 && strings.TrimSpace(in.Skill) != "" {
		sk, ok := s.graph.Lookup(in.Skill)
		if !ok {
			return profile.SkillEntry{}, fmt.Errorf("%q: %w", in.Skill, profile.ErrUnknownSkill)
		}
		id = sk.ID
	}
	e := profile.SkillEntry{SkillID: id, Level: in.Level, Years: in.Years}
	return e, profile.ValidateEntry(s.graph, e)
}

type createProfileRequest struct {
	Name          string       `json:"name"`
	MinutesPerDay int          `json:"minutes_per_day"`
	Skills        []skillInput `json:"skills"`
}

func (s *Server) handleListProfiles(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, http.StatusOK, nonNil(s.store.List()))
}

func (s *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	var req createProfileRequest
	if !s.decode(w, r, &req) {
		return
	}
	p := profile.Profile{Name: strings.TrimSpace(req.Name), MinutesPerDay: req.MinutesPerDay}
	if p.MinutesPerDay == 0 {
		p.MinutesPerDay = profile.DefaultMinutesPerDay
	}
	for _, in := range req.Skills {
		e, err := s.resolveSkill(in)
		if err != nil {
			s.writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		p.SetSkill(e)
	}
	if err := p.Validate(s.graph); err != nil {
		s.writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	created, err := s.store.Create(p)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Delete(r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePutSkill(w http.ResponseWriter, r *http.Request) {
	id, ok := s.skillIDParam(w, r)
	if !ok {
		return
	}
	var in skillInput
	if !s.decode(w, r, &in) {
		return
	}
	in.SkillID, in.Skill = id, ""
	e, err := s.resolveSkill(in)
	if err != nil {
		s.writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.update(w, r, func(p *profile.Profile) error {
		p.SetSkill(e)
		return nil
	})
}

func (s *Server) handleDeleteSkill(w http.ResponseWriter, r *http.Request) {
	id, ok := s.skillIDParam(w, r)
	if !ok {
		return
	}
	s.update(w, r, func(p *profile.Profile) error {
		p.RemoveSkill(id)
		return nil
	})
}

// update applies fn to the profile named in the path, validates and saves it.
func (s *Server) update(w http.ResponseWriter, r *http.Request, fn func(*profile.Profile) error) {
	p, err := s.store.Update(r.PathValue("id"), func(p *profile.Profile) error {
		if err := fn(p); err != nil {
			return err
		}
		return validationError{p.Validate(s.graph)}.orNil()
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, p)
}

func (s *Server) skillIDParam(w http.ResponseWriter, r *http.Request) (skillgraph.ID, bool) {
	n, err := strconv.Atoi(r.PathValue("skill"))
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "skill id must be a number")
		return 0, false
	}
	return skillgraph.ID(n), true
}

// validationError marks errors that are the client's fault (HTTP 422).
type validationError struct{ err error }

func (v validationError) Error() string { return v.err.Error() }
func (v validationError) Unwrap() error { return v.err }
func (v validationError) orNil() error {
	if v.err == nil {
		return nil
	}
	return v
}

// fail maps domain errors to HTTP status codes.
func (s *Server) fail(w http.ResponseWriter, err error) {
	var ve validationError
	switch {
	case errors.Is(err, store.ErrNotFound):
		s.writeError(w, http.StatusNotFound, err.Error())
	case errors.As(err, &ve):
		s.writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		s.log.Error("request failed", "err", err)
		s.writeError(w, http.StatusInternalServerError, "internal error")
	}
}
