package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/advisor"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/app"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/catalog"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/importer"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/store"
)

func newTestUI(t *testing.T) (http.Handler, *app.Service, *Clock) {
	t.Helper()
	g, err := skillgraph.LoadFile("../../skills.json")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.New(g)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	fb := advisor.NewFallback(nil, advisor.NewRules(cat), time.Second, log)
	clock := &Clock{}
	svc := app.New(cat, st, fb, importer.NewFetcher())
	svc.SetClock(clock.Now)
	ui, err := New(svc, fb, clock, true, log)
	if err != nil {
		t.Fatalf("templates must parse: %v", err)
	}
	mux := http.NewServeMux()
	ui.Register(mux)
	return SameOrigin(mux), svc, clock
}

func post(t *testing.T, h http.Handler, path string, form url.Values, htmx bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestPagesRender(t *testing.T) {
	h, _, _ := newTestUI(t)
	for path, want := range map[string]string{
		"/":                          "Start a profile",
		"/static/app.css":            "--accent",
		"/static/htmx-2.0.11.min.js": "htmx",
	} {
		rec := get(t, h, path)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET %s: %d, want body with %q", path, rec.Code, want)
		}
	}
	if rec := get(t, h, "/p/nope"); rec.Code != http.StatusNotFound {
		t.Errorf("missing profile: %d", rec.Code)
	}
}

func TestDemoFlow(t *testing.T) {
	h, svc, clock := newTestUI(t)

	rec := post(t, h, "/demo", nil, false)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("demo: %d", rec.Code)
	}
	board := rec.Header().Get("Location")
	id := strings.TrimPrefix(board, "/p/")

	page := get(t, h, board).Body.String()
	for _, want := range []string{"Sam (demo)", "Go backend developer", "Fast-track", "Argue with the order", "golang/map", "Agent: <strong>rules only"} {
		if !strings.Contains(page, want) {
			t.Errorf("board missing %q", want)
		}
	}

	// htmx actions return the board partial, not a whole page.
	rec = post(t, h, board+"/done", url.Values{"step": {"golang/map"}}, true)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "<html") || !strings.Contains(rec.Body.String(), "1/") {
		t.Fatalf("done: %d %.200s", rec.Code, rec.Body)
	}

	// Input errors are shown on the board.
	rec = post(t, h, board+"/skills", url.Values{"skill": {"Cobol"}, "level": {"3"}}, true)
	if !strings.Contains(rec.Body.String(), "unknown skill") {
		t.Errorf("unknown skill not reported: %.300s", rec.Body)
	}

	// Gap edit shows what changed.
	redis, _ := svc.Catalog().Graph().Lookup("Redis")
	rec = post(t, h, board+"/gap/"+strconv.Itoa(int(redis.ID))+"/remove", nil, true)
	if !strings.Contains(rec.Body.String(), "Your path changed") {
		t.Errorf("no diff flash: %.300s", rec.Body)
	}

	// Argue returns the reply partial with an apply button.
	rec = post(t, h, board+"/argue", url.Values{"message": {"Docker before Go"}}, true)
	if body := rec.Body.String(); !strings.Contains(body, "Agreed") || !strings.Contains(body, "Apply this order") {
		t.Errorf("argue: %.400s", body)
	}
	rec = post(t, h, board+"/argue", url.Values{"message": {"Microservices before Docker"}}, true)
	if body := rec.Body.String(); !strings.Contains(body, "Not possible") || strings.Contains(body, "Apply this order") {
		t.Errorf("impossible argue: %.400s", body)
	}

	// Import review shows suggestions for review.
	rec = post(t, h, board+"/import/text", url.Values{"text": {"Built APIs with FastAPI and Postgres for 3 years"}}, true)
	if body := rec.Body.String(); !strings.Contains(body, "Review before saving") || !strings.Contains(body, "FastAPI") {
		t.Errorf("import: %.400s", body)
	}
	fastapi, _ := svc.Catalog().Graph().Lookup("FastAPI")
	fid := strconv.Itoa(int(fastapi.ID))
	rec = post(t, h, board+"/import/apply", url.Values{"skill": {fid}, "level_" + fid: {"3"}, "years_" + fid: {"3"}}, true)
	if !strings.Contains(rec.Body.String(), "FastAPI") {
		t.Errorf("import apply: %.300s", rec.Body)
	}

	// Two days later: welcome back, with a recap.
	clock.Advance(3)
	if page := get(t, h, board).Body.String(); !strings.Contains(page, "Welcome back") || !strings.Contains(page, "Recap:") {
		t.Errorf("after a break the board should offer a recap")
	}

	// Without htmx, forms redirect back to the board.
	rec = post(t, h, board+"/undo", url.Values{"step": {"golang/map"}}, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/p/"+id {
		t.Errorf("non-htmx post: %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestSameOriginRejectsCrossSitePosts(t *testing.T) {
	h, _, _ := newTestUI(t)
	req := httptest.NewRequest(http.MethodPost, "/demo", nil)
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin post: %d", rec.Code)
	}
}

// The daily budget belongs to the goal (D9), not to the skill profile.
func TestDailyBudgetIsPartOfTheGoal(t *testing.T) {
	h, _, _ := newTestUI(t)
	board := post(t, h, "/demo", nil, false).Header().Get("Location")
	page := get(t, h, board).Body.String()

	section := func(id string) string {
		start := strings.Index(page, `id="`+id+`"`)
		end := strings.Index(page[start:], "</section>")
		if start < 0 || end < 0 {
			t.Fatalf("no section %q", id)
		}
		return page[start : start+end]
	}
	if !strings.Contains(section("goal"), `name="minutes"`) {
		t.Error("the daily budget should be set in the Goal section")
	}
	if strings.Contains(section("profile"), `name="minutes"`) {
		t.Error("the daily budget should no longer be in the Skill profile section")
	}

	rec := post(t, h, board+"/minutes", url.Values{"minutes": {"45"}}, true)
	if !strings.Contains(rec.Body.String(), `value="45" selected`) {
		t.Errorf("budget change not reflected: %.300s", rec.Body)
	}
}
