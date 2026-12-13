package httpapi

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/advisor"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/app"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/importer"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

// skillInput lets API clients name a skill by ID or by name (aliases work too).
type skillInput struct {
	SkillID skillgraph.ID `json:"skill_id"`
	Skill   string        `json:"skill"`
	Level   int           `json:"level"`
	Years   float64       `json:"years"`
}

func (s *Server) resolveSkill(in skillInput) (profile.SkillEntry, error) {
	id := in.SkillID
	if id == 0 && strings.TrimSpace(in.Skill) != "" {
		sk, ok := s.svc.Catalog().LookupAlias(in.Skill)
		if !ok {
			return profile.SkillEntry{}, app.InvalidError{Err: fmt.Errorf("%q: %w", in.Skill, profile.ErrUnknownSkill)}
		}
		id = sk.ID
	}
	return profile.SkillEntry{SkillID: id, Level: in.Level, Years: in.Years}, nil
}

func (s *Server) resolveSkills(ins []skillInput) ([]profile.SkillEntry, error) {
	out := make([]profile.SkillEntry, 0, len(ins))
	for _, in := range ins {
		e, err := s.resolveSkill(in)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

func (s *Server) handleListProfiles(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, http.StatusOK, nonNil(s.svc.List()))
}

func (s *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name          string       `json:"name"`
		MinutesPerDay int          `json:"minutes_per_day"`
		Skills        []skillInput `json:"skills"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	skills, err := s.resolveSkills(req.Skills)
	if err != nil {
		s.fail(w, err)
		return
	}
	p, err := s.svc.Create(req.Name, req.MinutesPerDay, skills)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.View(r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Delete(r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSetMinutes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MinutesPerDay int `json:"minutes_per_day"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	s.respond(w)(s.svc.SetMinutesPerDay(r.PathValue("id"), req.MinutesPerDay))
}

func (s *Server) handleSetSkills(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Skills []skillInput `json:"skills"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	entries, err := s.resolveSkills(req.Skills)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.respond(w)(s.svc.SetSkills(r.PathValue("id"), entries))
}

func (s *Server) handlePutSkill(w http.ResponseWriter, r *http.Request) {
	id, ok := s.skillParam(w, r)
	if !ok {
		return
	}
	var in skillInput
	if !s.decode(w, r, &in) {
		return
	}
	s.respond(w)(s.svc.SetSkill(r.PathValue("id"), profile.SkillEntry{SkillID: id, Level: in.Level, Years: in.Years}))
}

func (s *Server) handleDeleteSkill(w http.ResponseWriter, r *http.Request) {
	if id, ok := s.skillParam(w, r); ok {
		s.respond(w)(s.svc.RemoveSkill(r.PathValue("id"), id))
	}
}

func (s *Server) handleSetGoal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind profile.GoalKind `json:"kind"`
		Text string           `json:"text"`
		Role string           `json:"role"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	if req.Role != "" {
		s.respond(w)(s.svc.SetRole(r.PathValue("id"), req.Role))
		return
	}
	res, err := s.svc.SetGoal(r.Context(), r.PathValue("id"), req.Kind, req.Text)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGapAdd(w http.ResponseWriter, r *http.Request) {
	if id, ok := s.skillParam(w, r); ok {
		s.respond(w)(s.svc.AddToGap(r.PathValue("id"), id))
	}
}

func (s *Server) handleGapRemove(w http.ResponseWriter, r *http.Request) {
	if id, ok := s.skillParam(w, r); ok {
		s.respond(w)(s.svc.RemoveFromGap(r.PathValue("id"), id))
	}
}

func (s *Server) handleGapReset(w http.ResponseWriter, r *http.Request) {
	s.respond(w)(s.svc.ResetGap(r.PathValue("id")))
}

func (s *Server) handleStepDone(w http.ResponseWriter, r *http.Request) {
	s.respond(w)(s.svc.CompleteStep(r.PathValue("id"), r.PathValue("step")))
}

func (s *Server) handleStepUndo(w http.ResponseWriter, r *http.Request) {
	s.respond(w)(s.svc.UndoStep(r.PathValue("id"), r.PathValue("step")))
}

func (s *Server) handleArgue(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Message string `json:"message"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	ans, err := s.svc.Argue(r.Context(), r.PathValue("id"), req.Message)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, ans)
}

func (s *Server) handleApplyOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Order []string `json:"order"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	s.respond(w)(s.svc.ApplyOrder(r.PathValue("id"), req.Order))
}

func (s *Server) handleResetOrder(w http.ResponseWriter, r *http.Request) {
	s.respond(w)(s.svc.ResetOrder(r.PathValue("id")))
}

func (s *Server) handleImportText(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	ans, err := s.svc.ExtractSkills(r.Context(), advisor.ExtractRequest{Text: req.Text})
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, ans)
}

func (s *Server) handleImportURL(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	s.writeExtract(w)(s.svc.ImportURL(r.Context(), req.URL))
}

// handleImportPDF takes a multipart upload in the "file" field.
func (s *Server) handleImportPDF(w http.ResponseWriter, r *http.Request) {
	data, ok := s.readUpload(w, r)
	if !ok {
		return
	}
	s.writeExtract(w)(s.svc.ImportPDF(r.Context(), data))
}

func (s *Server) writeExtract(w http.ResponseWriter) func(advisor.ExtractAnswer, error) {
	return func(ans advisor.ExtractAnswer, err error) {
		if err != nil {
			s.fail(w, err)
			return
		}
		s.writeJSON(w, http.StatusOK, ans)
	}
}

// readUpload reads the "file" field of a multipart form, capped at the PDF limit.
func (s *Server) readUpload(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, importer.MaxPDFBytes+1<<20)
	file, _, err := r.FormFile("file")
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "upload a PDF in the \"file\" field (max 10 MB)")
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, importer.MaxPDFBytes+1))
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "could not read the upload")
		return nil, false
	}
	return data, true
}

// respond writes a Change or an error. Use as s.respond(w)(s.svc.Something(...)).
func (s *Server) respond(w http.ResponseWriter) func(app.Change, error) {
	return func(ch app.Change, err error) {
		if err != nil {
			s.fail(w, err)
			return
		}
		s.writeJSON(w, http.StatusOK, ch)
	}
}

func (s *Server) skillParam(w http.ResponseWriter, r *http.Request) (skillgraph.ID, bool) {
	n, err := strconv.Atoi(r.PathValue("skill"))
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "skill id must be a number")
		return 0, false
	}
	return skillgraph.ID(n), true
}
