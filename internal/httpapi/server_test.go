package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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

func newTestServer(t *testing.T) http.Handler {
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
	return New(app.New(cat, st, fb, importer.NewFetcher()), fb, log).Handler()
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCatalogRoutes(t *testing.T) {
	h := newTestServer(t)
	tests := []struct {
		name, method, path string
		wantStatus         int
		wantBody           string
	}{
		{"health", http.MethodGet, "/healthz", http.StatusOK, `"ok"`},
		{"list skills", http.MethodGet, "/api/skills", http.StatusOK, `"TypeScript"`},
		{"skill detail", http.MethodGet, "/api/skills/88", http.StatusOK, `"prerequisites":[`},
		{"leaf has empty children", http.MethodGet, "/api/skills/181", http.StatusOK, `"children":[]`},
		{"unknown skill", http.MethodGet, "/api/skills/999999", http.StatusNotFound, "skill not found"},
		{"bad id", http.MethodGet, "/api/skills/abc", http.StatusBadRequest, "must be a number"},
		{"roles", http.MethodGet, "/api/roles", http.StatusOK, `"go-backend"`},
		{"llm state", http.MethodGet, "/api/llm", http.StatusOK, `"configured":false`},
		{"wrong method", http.MethodPost, "/api/skills", http.StatusMethodNotAllowed, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(t, h, tt.method, tt.path, "")
			if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Fatalf("%d %s, want %d containing %q", rec.Code, rec.Body, tt.wantStatus, tt.wantBody)
			}
		})
	}
}

// TestFlow walks the five core capabilities through the API.
func TestFlow(t *testing.T) {
	h := newTestServer(t)

	rec := do(t, h, http.MethodPost, "/api/profiles",
		`{"name":"Ada","skills":[{"skill":"php","level":4,"years":6},{"skill":"Laravel","level":4,"years":5}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var p struct{ ID string }
	_ = json.NewDecoder(rec.Body).Decode(&p)
	base := "/api/profiles/" + p.ID

	steps := []struct {
		name, method, path, body string
		wantStatus               int
		wantBody                 string
	}{
		{"set goal", http.MethodPut, base + "/goal", `{"kind":"role","text":"Go backend developer"}`, http.StatusOK, `"fallback_reason":"no LLM configured`},
		{"gap shows fast-track", http.MethodGet, base, "", http.StatusOK, `"status":"fast-track"`},
		{"path has Go steps", http.MethodGet, base, "", http.StatusOK, `"id":"golang/map"`},
		{"complete a step", http.MethodPut, base + "/done/golang/map", "", http.StatusOK, `"done":1`},
		{"step not on path", http.MethodPut, base + "/done/cobol/hello", "", http.StatusUnprocessableEntity, "not on the path"},
		{"remove from gap shows diff", http.MethodDelete, base + "/gap/19", "", http.StatusOK, `"dropped":[{`},
		{"argue", http.MethodPost, base + "/argue", `{"message":"Docker before Go"}`, http.StatusOK, `"applicable":true`},
		{"argue impossible", http.MethodPost, base + "/argue", `{"message":"Microservices before Docker"}`, http.StatusOK, `"decision":"refuse"`},
		{"import text", http.MethodPost, "/api/import/text", `{"text":"5 years of Python and Django"}`, http.StatusOK, `"name":"Django"`},
		{"bulk set skills", http.MethodPost, base + "/skills", `{"skills":[{"skill":"Docker","level":3,"years":2}]}`, http.StatusOK, `"skill_id":13`},
		{"bad level", http.MethodPut, base + "/skills/26", `{"level":9}`, http.StatusUnprocessableEntity, "level"},
		{"unknown field", http.MethodPut, base + "/skills/26", `{"lvl":2}`, http.StatusBadRequest, "unknown field"},
		{"unmappable goal", http.MethodPut, base + "/goal", `{"kind":"project","text":"bake bread"}`, http.StatusUnprocessableEntity, "couldn't map"},
		{"set role", http.MethodPut, base + "/goal", `{"role":"devops"}`, http.StatusOK, `"source":"catalog"`},
		{"switch llm on without key stays off", http.MethodPut, "/api/llm", `{"enabled":true}`, http.StatusOK, `"enabled":false`},
		{"delete", http.MethodDelete, base, "", http.StatusNoContent, ""},
		{"gone", http.MethodGet, base, "", http.StatusNotFound, "not found"},
	}
	for _, st := range steps {
		rec := do(t, h, st.method, st.path, st.body)
		if rec.Code != st.wantStatus || !strings.Contains(rec.Body.String(), st.wantBody) {
			t.Fatalf("%s: %d %.300s, want %d containing %q", st.name, rec.Code, rec.Body, st.wantStatus, st.wantBody)
		}
	}
}

func TestArgueApplyOrder(t *testing.T) {
	h := newTestServer(t)
	rec := do(t, h, http.MethodPost, "/api/profiles", `{"name":"Ada","skills":[{"skill":"PHP","level":4}]}`)
	var p struct{ ID string }
	_ = json.NewDecoder(rec.Body).Decode(&p)
	base := "/api/profiles/" + p.ID
	do(t, h, http.MethodPut, base+"/goal", `{"role":"go-backend"}`)

	rec = do(t, h, http.MethodPost, base+"/argue", `{"message":"Docker first"}`)
	var ans struct {
		Order []string `json:"order"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&ans); err != nil || len(ans.Order) == 0 {
		t.Fatalf("argue: %v %s", err, rec.Body)
	}
	body, _ := json.Marshal(map[string]any{"order": ans.Order})
	rec = do(t, h, http.MethodPut, base+"/order", string(body))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"custom":true`) {
		t.Fatalf("apply order: %d %.300s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodDelete, base+"/order", "")
	if !strings.Contains(rec.Body.String(), `"custom":false`) {
		t.Fatalf("reset order: %.300s", rec.Body)
	}
}

func TestImportEndpoints(t *testing.T) {
	h := newTestServer(t)
	tests := []struct {
		name, path, ctype, body string
		wantStatus              int
		wantBody                string
	}{
		{"url to private address is refused", "/api/import/url", "application/json", `{"url":"http://127.0.0.1:1/admin"}`, http.StatusUnprocessableEntity, "private network"},
		{"url must be http", "/api/import/url", "application/json", `{"url":"file:///etc/passwd"}`, http.StatusUnprocessableEntity, "http://"},
		{"pdf missing file", "/api/import/pdf", "multipart/form-data; boundary=x", "--x--\r\n", http.StatusBadRequest, "upload a PDF"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", tt.ctype)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Fatalf("%d %s, want %d containing %q", rec.Code, rec.Body, tt.wantStatus, tt.wantBody)
			}
		})
	}
}

func TestImportPDFWithoutLLM(t *testing.T) {
	h := newTestServer(t)
	var buf strings.Builder
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "cv.pdf")
	_, _ = fw.Write([]byte("%PDF-1.7\nfake"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import/pdf", strings.NewReader(buf.String()))
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "paste the text instead") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
