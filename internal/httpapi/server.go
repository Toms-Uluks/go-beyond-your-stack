// Package httpapi exposes Pathfinder as a JSON API.
package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/app"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/store"
)

// LLMSwitch reports and changes whether the LLM is used.
type LLMSwitch interface {
	Configured() bool
	Enabled() bool
	SetEnabled(on bool)
}

// Server holds the dependencies of the HTTP handlers.
type Server struct {
	svc *app.Service
	llm LLMSwitch
	log *slog.Logger
}

// New returns a Server.
func New(svc *app.Service, llm LLMSwitch, log *slog.Logger) *Server {
	return &Server{svc: svc, llm: llm, log: log}
}

// Register adds the API routes to mux.
func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", s.handleHealth)

	mux.HandleFunc("GET /api/skills", s.handleListSkills)
	mux.HandleFunc("GET /api/skills/{id}", s.handleGetSkill)
	mux.HandleFunc("GET /api/roles", s.handleListRoles)

	mux.HandleFunc("GET /api/profiles", s.handleListProfiles)
	mux.HandleFunc("POST /api/profiles", s.handleCreateProfile)
	mux.HandleFunc("GET /api/profiles/{id}", s.handleGetProfile)
	mux.HandleFunc("DELETE /api/profiles/{id}", s.handleDeleteProfile)
	mux.HandleFunc("PUT /api/profiles/{id}/minutes", s.handleSetMinutes)

	mux.HandleFunc("POST /api/profiles/{id}/skills", s.handleSetSkills)
	mux.HandleFunc("PUT /api/profiles/{id}/skills/{skill}", s.handlePutSkill)
	mux.HandleFunc("DELETE /api/profiles/{id}/skills/{skill}", s.handleDeleteSkill)

	mux.HandleFunc("PUT /api/profiles/{id}/goal", s.handleSetGoal)
	mux.HandleFunc("PUT /api/profiles/{id}/gap/{skill}", s.handleGapAdd)
	mux.HandleFunc("DELETE /api/profiles/{id}/gap/{skill}", s.handleGapRemove)
	mux.HandleFunc("DELETE /api/profiles/{id}/gap", s.handleGapReset)

	mux.HandleFunc("PUT /api/profiles/{id}/done/{step...}", s.handleStepDone)
	mux.HandleFunc("DELETE /api/profiles/{id}/done/{step...}", s.handleStepUndo)

	mux.HandleFunc("POST /api/profiles/{id}/argue", s.handleArgue)
	mux.HandleFunc("PUT /api/profiles/{id}/order", s.handleApplyOrder)
	mux.HandleFunc("DELETE /api/profiles/{id}/order", s.handleResetOrder)

	mux.HandleFunc("POST /api/import/text", s.handleImportText)
	mux.HandleFunc("POST /api/import/url", s.handleImportURL)
	mux.HandleFunc("POST /api/import/pdf", s.handleImportPDF)

	mux.HandleFunc("GET /api/llm", s.handleGetLLM)
	mux.HandleFunc("PUT /api/llm", s.handleSetLLM)
}

// Handler returns a mux with only the API routes; handy in tests.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.Register(mux)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleListSkills(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, http.StatusOK, s.svc.Catalog().Graph().All())
}

type skillDetail struct {
	skillgraph.Skill
	Ancestors []skillgraph.ID `json:"ancestors"`
	Children  []skillgraph.ID `json:"children"`
	Prereqs   []skillgraph.ID `json:"prerequisites"`
}

func (s *Server) handleGetSkill(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "skill id must be a number")
		return
	}
	id := skillgraph.ID(n)
	g := s.svc.Catalog().Graph()
	skill, ok := g.Skill(id)
	if !ok {
		s.writeError(w, http.StatusNotFound, "skill not found")
		return
	}
	s.writeJSON(w, http.StatusOK, skillDetail{
		Skill:     skill,
		Ancestors: nonNil(g.Ancestors(id)),
		Children:  nonNil(g.Children(id)),
		Prereqs:   nonNil(s.svc.Catalog().Prereqs(id)),
	})
}

type roleOut struct {
	Key    string          `json:"key"`
	Name   string          `json:"name"`
	Skills []skillgraph.ID `json:"skills"`
}

func (s *Server) handleListRoles(w http.ResponseWriter, _ *http.Request) {
	var out []roleOut
	for _, r := range s.svc.Catalog().Roles() {
		out = append(out, roleOut{Key: r.Key, Name: r.Name, Skills: r.Skills})
	}
	s.writeJSON(w, http.StatusOK, out)
}

type llmState struct {
	Configured bool `json:"configured"`
	Enabled    bool `json:"enabled"`
}

func (s *Server) handleGetLLM(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, http.StatusOK, llmState{Configured: s.llm.Configured(), Enabled: s.llm.Enabled()})
}

func (s *Server) handleSetLLM(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	s.llm.SetEnabled(req.Enabled)
	s.log.Info("llm switched", "enabled", s.llm.Enabled())
	s.handleGetLLM(w, r)
}

// nonNil makes empty lists encode as [] instead of null.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// maxBodyBytes caps JSON request bodies. CV text is the largest legitimate input.
const maxBodyBytes = 1 << 20

// decode reads a JSON body into v, writing a 4xx and returning false on failure.
func (s *Server) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			s.writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return false
		}
		s.writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		s.log.Error("encode response", "err", err)
	}
}

func (s *Server) writeError(w http.ResponseWriter, status int, msg string) {
	s.writeJSON(w, status, map[string]string{"error": msg})
}

// fail maps service errors to HTTP status codes.
func (s *Server) fail(w http.ResponseWriter, err error) {
	var inv app.InvalidError
	switch {
	case errors.Is(err, store.ErrNotFound):
		s.writeError(w, http.StatusNotFound, err.Error())
	case errors.As(err, &inv):
		s.writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		s.log.Error("request failed", "err", err)
		s.writeError(w, http.StatusInternalServerError, "internal error")
	}
}
