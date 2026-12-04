// Package httpapi exposes Pathfinder over HTTP.
package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
)

// Server holds the dependencies of the HTTP handlers.
type Server struct {
	graph *skillgraph.Graph
	log   *slog.Logger
}

// New returns a Server backed by the given skill graph.
func New(graph *skillgraph.Graph, log *slog.Logger) *Server {
	return &Server{graph: graph, log: log}
}

// Handler returns the routed HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /api/skills", s.handleListSkills)
	mux.HandleFunc("GET /api/skills/{id}", s.handleGetSkill)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleListSkills(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, http.StatusOK, s.graph.All())
}

type skillDetail struct {
	skillgraph.Skill
	Ancestors []skillgraph.ID `json:"ancestors"`
	Children  []skillgraph.ID `json:"children"`
}

func (s *Server) handleGetSkill(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "skill id must be a number")
		return
	}
	id := skillgraph.ID(n)
	skill, ok := s.graph.Skill(id)
	if !ok {
		s.writeError(w, http.StatusNotFound, "skill not found")
		return
	}
	s.writeJSON(w, http.StatusOK, skillDetail{
		Skill:     skill,
		Ancestors: nonNil(s.graph.Ancestors(id)),
		Children:  nonNil(s.graph.Children(id)),
	})
}

// nonNil makes empty lists encode as [] instead of null.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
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
