// Package web is Pathfinder's browser UI: server-rendered html/template pages
// with htmx for partial updates. Every form also works without JavaScript
// (it posts and redirects back), htmx just swaps the changed part in place.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/advisor"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/app"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/catalog"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/gap"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/importer"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/path"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// LLMSwitch reports and changes whether the LLM is used.
type LLMSwitch interface {
	Configured() bool
	Enabled() bool
	SetEnabled(on bool)
}

// Clock is the app's notion of "now". In demo mode it can be moved forward
// to show what happens after missed days.
type Clock struct {
	mu     sync.RWMutex
	offset time.Duration
}

// Now returns the real time plus the demo offset.
func (c *Clock) Now() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return time.Now().Add(c.offset)
}

// Advance moves the clock forward by days; zero resets it.
func (c *Clock) Advance(days int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if days == 0 {
		c.offset = 0
		return
	}
	c.offset += time.Duration(days) * 24 * time.Hour
}

// Shifted reports whether the clock is ahead of real time.
func (c *Clock) Shifted() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.offset != 0
}

// Server serves the UI.
type Server struct {
	svc   *app.Service
	llm   LLMSwitch
	clock *Clock
	demo  bool
	log   *slog.Logger
	tmpl  *template.Template
}

// New parses the templates and returns a Server. demo enables the time-travel
// controls used to show missed days in a demo.
func New(svc *app.Service, llm LLMSwitch, clock *Clock, demo bool, log *slog.Logger) (*Server, error) {
	s := &Server{svc: svc, llm: llm, clock: clock, demo: demo, log: log}
	tmpl, err := template.New("").Funcs(s.funcs()).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	s.tmpl = tmpl
	return s, nil
}

// Register adds the UI routes to mux.
func (s *Server) Register(mux *http.ServeMux) {
	static, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))

	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("POST /profiles", s.handleCreate)
	mux.HandleFunc("POST /demo", s.handleDemo)
	mux.HandleFunc("POST /agent", s.handleAgentToggle)
	mux.HandleFunc("POST /clock", s.handleClock)

	mux.HandleFunc("GET /p/{id}", s.handleBoard)
	mux.HandleFunc("POST /p/{id}/delete", s.handleDelete)
	mux.HandleFunc("POST /p/{id}/skills", s.handleSetSkill)
	mux.HandleFunc("POST /p/{id}/skills/{skill}/remove", s.handleRemoveSkill)
	mux.HandleFunc("POST /p/{id}/minutes", s.handleMinutes)
	mux.HandleFunc("POST /p/{id}/goal", s.handleGoal)
	mux.HandleFunc("POST /p/{id}/role", s.handleRole)
	mux.HandleFunc("POST /p/{id}/gap/add", s.handleGapAddByName)
	mux.HandleFunc("POST /p/{id}/gap/{skill}/add", s.handleGapAdd)
	mux.HandleFunc("POST /p/{id}/gap/{skill}/remove", s.handleGapRemove)
	mux.HandleFunc("POST /p/{id}/gap/reset", s.handleGapReset)
	mux.HandleFunc("POST /p/{id}/done", s.handleDone)
	mux.HandleFunc("POST /p/{id}/undo", s.handleUndo)
	mux.HandleFunc("POST /p/{id}/argue", s.handleArgue)
	mux.HandleFunc("POST /p/{id}/order", s.handleApplyOrder)
	mux.HandleFunc("POST /p/{id}/order/reset", s.handleResetOrder)
	mux.HandleFunc("POST /p/{id}/import/text", s.handleImportText)
	mux.HandleFunc("POST /p/{id}/import/url", s.handleImportURL)
	mux.HandleFunc("POST /p/{id}/import/pdf", s.handleImportPDF)
	mux.HandleFunc("POST /p/{id}/import/apply", s.handleImportApply)
}

// SameOrigin rejects cross-site form posts (a basic CSRF guard for a local app).
func SameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || u.Host != r.Host {
					http.Error(w, "cross-origin request refused", http.StatusForbidden)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// --- view models ---

type flash struct {
	Error string
	Note  string
	Diff  *path.Diff
}

type agentView struct {
	Configured bool
	Enabled    bool
}

type page struct {
	Title   string
	View    app.View
	Flash   flash
	Goal    *advisor.GoalAnswer
	Agent   agentView
	Skills  []skillgraph.Skill
	Roles   []catalog.Role
	Now     time.Time
	Demo    bool
	Shifted bool
	// Profiles is used by the index page.
	Profiles []profile.Profile
}

func (s *Server) basePage() page {
	return page{
		Title:   "Pathfinder",
		Agent:   agentView{Configured: s.llm.Configured(), Enabled: s.llm.Enabled()},
		Skills:  s.svc.Catalog().Graph().All(),
		Roles:   s.svc.Catalog().Roles(),
		Now:     s.clock.Now(),
		Demo:    s.demo,
		Shifted: s.clock.Shifted(),
	}
}

// --- rendering helpers ---

func isHTMX(r *http.Request) bool { return r.Header.Get("HX-Request") == "true" }

func (s *Server) render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := s.tmpl.ExecuteTemplate(w, name, data); err != nil {
		s.log.Error("render", "template", name, "err", err)
	}
}

// board answers a change: the board partial for htmx, a redirect otherwise.
// Input errors are shown on the board; other errors become error pages.
func (s *Server) board(w http.ResponseWriter, r *http.Request, ch *app.Change, goal *advisor.GoalAnswer, err error) {
	id := r.PathValue("id")
	p := s.basePage()
	var inv app.InvalidError
	switch {
	case errors.Is(err, store.ErrNotFound):
		s.notFound(w)
		return
	case errors.As(err, &inv):
		v, verr := s.svc.View(id)
		if verr != nil {
			s.serverError(w, verr)
			return
		}
		p.View, p.Flash.Error = v, inv.Error()
	case err != nil:
		s.serverError(w, err)
		return
	default:
		p.View = ch.View
		if ch.Diff.Changed() {
			p.Flash.Diff = &ch.Diff
		}
		p.Goal = goal
	}
	if !isHTMX(r) {
		http.Redirect(w, r, "/p/"+id, http.StatusSeeOther)
		return
	}
	s.render(w, http.StatusOK, "board", p)
}

func (s *Server) notFound(w http.ResponseWriter) {
	p := s.basePage()
	p.Flash.Error = "That profile doesn't exist."
	p.Profiles = s.svc.List()
	s.render(w, http.StatusNotFound, "index", p)
}

func (s *Server) serverError(w http.ResponseWriter, err error) {
	s.log.Error("request failed", "err", err)
	http.Error(w, "Something went wrong. Check the server log.", http.StatusInternalServerError)
}

func skillParam(r *http.Request) (skillgraph.ID, error) {
	n, err := strconv.Atoi(r.PathValue("skill"))
	if err != nil {
		return 0, app.InvalidError{Err: errors.New("bad skill id")}
	}
	return skillgraph.ID(n), nil
}

func formInt(r *http.Request, key string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(r.FormValue(key)))
	return n
}

func formFloat(r *http.Request, key string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(r.FormValue(key)), 64)
	return f
}

// --- pages ---

func (s *Server) handleIndex(w http.ResponseWriter, _ *http.Request) {
	p := s.basePage()
	p.Profiles = s.svc.List()
	s.render(w, http.StatusOK, "index", p)
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	p, err := s.svc.Create(r.FormValue("name"), formInt(r, "minutes"), nil)
	if err != nil {
		pg := s.basePage()
		pg.Profiles = s.svc.List()
		pg.Flash.Error = err.Error()
		s.render(w, http.StatusUnprocessableEntity, "index", pg)
		return
	}
	http.Redirect(w, r, "/p/"+p.ID, http.StatusSeeOther)
}

// handleDemo creates a ready-made persona: a Laravel developer heading for Go.
func (s *Server) handleDemo(w http.ResponseWriter, r *http.Request) {
	g := s.svc.Catalog().Graph()
	var skills []profile.SkillEntry
	for _, e := range []struct {
		name  string
		level int
		years float64
	}{
		{"PHP", 4, 6}, {"Laravel", 4, 5}, {"MySQL", 3, 5}, {"JavaScript", 3, 4}, {"Git", 4, 6}, {"Docker", 2, 1},
	} {
		if sk, ok := g.Lookup(e.name); ok {
			skills = append(skills, profile.SkillEntry{SkillID: sk.ID, Level: e.level, Years: e.years})
		}
	}
	p, err := s.svc.Create("Sam (demo)", profile.DefaultMinutesPerDay, skills)
	if err == nil {
		_, err = s.svc.SetRole(p.ID, "go-backend")
	}
	if err != nil {
		s.serverError(w, err)
		return
	}
	http.Redirect(w, r, "/p/"+p.ID, http.StatusSeeOther)
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.View(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w)
		return
	}
	if err != nil {
		s.serverError(w, err)
		return
	}
	p := s.basePage()
	p.View = v
	p.Title = v.Profile.Name + " · Pathfinder"
	s.render(w, http.StatusOK, "boardpage", p)
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Delete(r.PathValue("id")); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.serverError(w, err)
		return
	}
	if isHTMX(r) {
		w.Header().Set("HX-Redirect", "/")
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleAgentToggle(w http.ResponseWriter, r *http.Request) {
	s.llm.SetEnabled(r.FormValue("enabled") == "true")
	s.log.Info("llm switched from the UI", "enabled", s.llm.Enabled())
	if !isHTMX(r) {
		http.Redirect(w, r, refererOr(r, "/"), http.StatusSeeOther)
		return
	}
	s.render(w, http.StatusOK, "agent", agentView{Configured: s.llm.Configured(), Enabled: s.llm.Enabled()})
}

func (s *Server) handleClock(w http.ResponseWriter, r *http.Request) {
	if !s.demo {
		http.NotFound(w, r)
		return
	}
	s.clock.Advance(formInt(r, "days"))
	if isHTMX(r) {
		w.Header().Set("HX-Refresh", "true")
		return
	}
	http.Redirect(w, r, refererOr(r, "/"), http.StatusSeeOther)
}

// refererOr returns the local path of the Referer, or def.
func refererOr(r *http.Request, def string) string {
	u, err := url.Parse(r.Referer())
	if err != nil || u.Host != r.Host || !strings.HasPrefix(u.Path, "/") {
		return def
	}
	return u.Path
}

// --- profile ---

func (s *Server) handleSetSkill(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("skill"))
	sk, ok := s.svc.Catalog().LookupAlias(name)
	if !ok {
		s.board(w, r, nil, nil, app.InvalidError{Err: errors.New("unknown skill " + strconv.Quote(name) + "; pick one from the list")})
		return
	}
	ch, err := s.svc.SetSkill(r.PathValue("id"), profile.SkillEntry{SkillID: sk.ID, Level: formInt(r, "level"), Years: formFloat(r, "years")})
	s.board(w, r, &ch, nil, err)
}

func (s *Server) handleRemoveSkill(w http.ResponseWriter, r *http.Request) {
	id, err := skillParam(r)
	if err != nil {
		s.board(w, r, nil, nil, err)
		return
	}
	ch, err := s.svc.RemoveSkill(r.PathValue("id"), id)
	s.board(w, r, &ch, nil, err)
}

func (s *Server) handleMinutes(w http.ResponseWriter, r *http.Request) {
	ch, err := s.svc.SetMinutesPerDay(r.PathValue("id"), formInt(r, "minutes"))
	s.board(w, r, &ch, nil, err)
}

// --- goal and gap ---

func (s *Server) handleGoal(w http.ResponseWriter, r *http.Request) {
	res, err := s.svc.SetGoal(r.Context(), r.PathValue("id"), profile.GoalKind(r.FormValue("kind")), r.FormValue("text"))
	s.board(w, r, &res.Change, &res.Goal, err)
}

func (s *Server) handleRole(w http.ResponseWriter, r *http.Request) {
	ch, err := s.svc.SetRole(r.PathValue("id"), r.FormValue("role"))
	s.board(w, r, &ch, nil, err)
}

func (s *Server) handleGapAdd(w http.ResponseWriter, r *http.Request) {
	id, err := skillParam(r)
	if err != nil {
		s.board(w, r, nil, nil, err)
		return
	}
	ch, err := s.svc.AddToGap(r.PathValue("id"), id)
	s.board(w, r, &ch, nil, err)
}

func (s *Server) handleGapAddByName(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("skill"))
	sk, ok := s.svc.Catalog().LookupAlias(name)
	if !ok {
		s.board(w, r, nil, nil, app.InvalidError{Err: errors.New("unknown skill " + strconv.Quote(name))})
		return
	}
	ch, err := s.svc.AddToGap(r.PathValue("id"), sk.ID)
	s.board(w, r, &ch, nil, err)
}

func (s *Server) handleGapRemove(w http.ResponseWriter, r *http.Request) {
	id, err := skillParam(r)
	if err != nil {
		s.board(w, r, nil, nil, err)
		return
	}
	ch, err := s.svc.RemoveFromGap(r.PathValue("id"), id)
	s.board(w, r, &ch, nil, err)
}

func (s *Server) handleGapReset(w http.ResponseWriter, r *http.Request) {
	ch, err := s.svc.ResetGap(r.PathValue("id"))
	s.board(w, r, &ch, nil, err)
}

// --- progress ---

func (s *Server) handleDone(w http.ResponseWriter, r *http.Request) {
	ch, err := s.svc.CompleteStep(r.PathValue("id"), r.FormValue("step"))
	s.board(w, r, &ch, nil, err)
}

func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	ch, err := s.svc.UndoStep(r.PathValue("id"), r.FormValue("step"))
	s.board(w, r, &ch, nil, err)
}

// --- arguer ---

type argueView struct {
	ProfileID string
	Message   string
	Answer    *advisor.ArgueAnswer
	OrderJSON string
	Error     string
}

func (s *Server) handleArgue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	msg := r.FormValue("message")
	v := argueView{ProfileID: id, Message: msg}
	ans, err := s.svc.Argue(r.Context(), id, msg)
	var inv app.InvalidError
	switch {
	case errors.Is(err, store.ErrNotFound):
		s.notFound(w)
		return
	case errors.As(err, &inv):
		v.Error = inv.Error()
	case err != nil:
		s.serverError(w, err)
		return
	default:
		v.Answer = &ans
		if len(ans.Order) > 0 {
			b, _ := json.Marshal(ans.Order)
			v.OrderJSON = string(b)
		}
	}
	s.render(w, http.StatusOK, "argue-reply", v)
}

func (s *Server) handleApplyOrder(w http.ResponseWriter, r *http.Request) {
	var order []string
	if err := json.Unmarshal([]byte(r.FormValue("order")), &order); err != nil {
		s.board(w, r, nil, nil, app.InvalidError{Err: errors.New("bad order")})
		return
	}
	ch, err := s.svc.ApplyOrder(r.PathValue("id"), order)
	s.board(w, r, &ch, nil, err)
}

func (s *Server) handleResetOrder(w http.ResponseWriter, r *http.Request) {
	ch, err := s.svc.ResetOrder(r.PathValue("id"))
	s.board(w, r, &ch, nil, err)
}

// --- import ---

type importView struct {
	ProfileID string
	Answer    *advisor.ExtractAnswer
	Known     map[skillgraph.ID]profile.SkillEntry
	Error     string
}

func (s *Server) importResult(w http.ResponseWriter, r *http.Request, ans advisor.ExtractAnswer, err error) {
	id := r.PathValue("id")
	v := importView{ProfileID: id}
	var inv app.InvalidError
	switch {
	case errors.As(err, &inv):
		v.Error = inv.Error()
	case err != nil:
		s.serverError(w, err)
		return
	default:
		v.Answer = &ans
		if view, verr := s.svc.View(id); verr == nil {
			v.Known = map[skillgraph.ID]profile.SkillEntry{}
			for _, e := range view.Profile.Skills {
				v.Known[e.SkillID] = e
			}
		}
	}
	s.render(w, http.StatusOK, "import-review", v)
}

func (s *Server) handleImportText(w http.ResponseWriter, r *http.Request) {
	ans, err := s.svc.ExtractSkills(r.Context(), advisor.ExtractRequest{Text: r.FormValue("text")})
	s.importResult(w, r, ans, err)
}

func (s *Server) handleImportURL(w http.ResponseWriter, r *http.Request) {
	ans, err := s.svc.ImportURL(r.Context(), r.FormValue("url"))
	s.importResult(w, r, ans, err)
}

func (s *Server) handleImportPDF(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, importer.MaxPDFBytes+1<<20)
	file, _, err := r.FormFile("file")
	if err != nil {
		s.importResult(w, r, advisor.ExtractAnswer{}, app.InvalidError{Err: errors.New("choose a PDF (max 10 MB)")})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, importer.MaxPDFBytes+1))
	if err != nil {
		s.importResult(w, r, advisor.ExtractAnswer{}, app.InvalidError{Err: errors.New("could not read the file")})
		return
	}
	ans, err := s.svc.ImportPDF(r.Context(), data)
	s.importResult(w, r, ans, err)
}

// handleImportApply saves the suggestions the developer kept, with their edits.
func (s *Server) handleImportApply(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.board(w, r, nil, nil, app.InvalidError{Err: err})
		return
	}
	var entries []profile.SkillEntry
	for _, raw := range r.PostForm["skill"] {
		n, err := strconv.Atoi(raw)
		if err != nil {
			continue
		}
		entries = append(entries, profile.SkillEntry{
			SkillID: skillgraph.ID(n),
			Level:   formInt(r, "level_"+raw),
			Years:   formFloat(r, "years_"+raw),
		})
	}
	if len(entries) == 0 {
		s.board(w, r, nil, nil, app.InvalidError{Err: errors.New("no skills selected")})
		return
	}
	ch, err := s.svc.SetSkills(r.PathValue("id"), entries)
	s.board(w, r, &ch, nil, err)
}

// --- template functions ---

// skillGroup is a run of consecutive path steps for one skill.
type skillGroup struct {
	SkillID   skillgraph.ID
	SkillName string
	Mode      catalog.StepMode
	Why       string
	Steps     []path.Step
	Minutes   int
	Done      int
}

func (s *Server) funcs() template.FuncMap {
	g := s.svc.Catalog().Graph()
	return template.FuncMap{
		"skillName": func(id skillgraph.ID) string {
			if sk, ok := g.Skill(id); ok {
				return sk.Name
			}
			return "?"
		},
		"levelLabel": profile.LevelLabel,
		"levels":     func() []int { return []int{1, 2, 3, 4, 5} },
		"date":       func(t time.Time) string { return t.Format("Mon 2 Jan") },
		"isDone":     func(p profile.Profile, id string) bool { return p.IsDone(id) },
		"hasSkill": func(p profile.Profile, id skillgraph.ID) bool {
			_, ok := p.LevelOf(id)
			return ok
		},
		"canRemove": func(it gap.Item) bool { return it.Origin != gap.FromPrereq },
		"groups": func(p path.Path, prof profile.Profile) []skillGroup {
			var out []skillGroup
			for _, st := range p.Steps {
				if len(out) == 0 || out[len(out)-1].SkillID != st.SkillID {
					out = append(out, skillGroup{SkillID: st.SkillID, SkillName: st.SkillName, Mode: st.Mode, Why: st.Why})
				}
				grp := &out[len(out)-1]
				grp.Steps = append(grp.Steps, st)
				grp.Minutes += st.Minutes
				if prof.IsDone(st.ID) {
					grp.Done++
				}
			}
			return out
		},
		"statusOrder": func() []gap.Status {
			return []gap.Status{gap.Missing, gap.BrushUp, gap.FastTrack, gap.Skip, gap.Have}
		},
		"itemsWith": func(res gap.Result, st gap.Status) []gap.Item {
			var out []gap.Item
			for _, it := range res.Items {
				if it.Status == st {
					out = append(out, it)
				}
			}
			return out
		},
		"statusLabel": func(st gap.Status) string {
			switch st {
			case gap.Missing:
				return "Learn from scratch"
			case gap.BrushUp:
				return "Brush up"
			case gap.FastTrack:
				return "Fast-track: only the differences"
			case gap.Skip:
				return "Skip: you know it from elsewhere"
			default:
				return "Already have"
			}
		},
		"hours": func(min int) string {
			if min < 60 {
				return strconv.Itoa(min) + " min"
			}
			return strconv.FormatFloat(float64(min)/60, 'f', 1, 64) + " h"
		},
		"suggestedLevel": func(sug advisor.Suggestion) int {
			if sug.Level == 0 {
				return 3
			}
			return sug.Level
		},
		"stepCount": func(steps []path.Step) int { return len(steps) },
	}
}
