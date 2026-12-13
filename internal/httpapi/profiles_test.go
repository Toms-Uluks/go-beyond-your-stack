package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
)

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestProfileLifecycle(t *testing.T) {
	h := newTestServer(t)

	rec := do(t, h, http.MethodPost, "/api/profiles",
		`{"name":"Ada","skills":[{"skill":"javascript","level":4,"years":6}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var p profile.Profile
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.MinutesPerDay != profile.DefaultMinutesPerDay || len(p.Skills) != 1 || p.Skills[0].SkillID != 7 {
		t.Fatalf("created profile = %+v", p)
	}

	steps := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{"add skill", http.MethodPut, "/api/profiles/" + p.ID + "/skills/26", `{"level":2,"years":1}`, http.StatusOK, `"skill_id":26`},
		{"bad level", http.MethodPut, "/api/profiles/" + p.ID + "/skills/26", `{"level":9}`, http.StatusUnprocessableEntity, "level"},
		{"unknown skill", http.MethodPut, "/api/profiles/" + p.ID + "/skills/999", `{"level":2}`, http.StatusUnprocessableEntity, "unknown skill"},
		{"unknown field", http.MethodPut, "/api/profiles/" + p.ID + "/skills/26", `{"lvl":2}`, http.StatusBadRequest, "unknown field"},
		{"remove skill", http.MethodDelete, "/api/profiles/" + p.ID + "/skills/7", "", http.StatusOK, `"skill_id":26`},
		{"get", http.MethodGet, "/api/profiles/" + p.ID, "", http.StatusOK, `"name":"Ada"`},
		{"list", http.MethodGet, "/api/profiles", "", http.StatusOK, p.ID},
		{"delete", http.MethodDelete, "/api/profiles/" + p.ID, "", http.StatusNoContent, ""},
		{"gone", http.MethodGet, "/api/profiles/" + p.ID, "", http.StatusNotFound, "not found"},
	}
	for _, st := range steps {
		rec := do(t, h, st.method, st.path, st.body)
		if rec.Code != st.wantStatus || !strings.Contains(rec.Body.String(), st.wantBody) {
			t.Fatalf("%s: %d %s, want %d containing %q", st.name, rec.Code, rec.Body, st.wantStatus, st.wantBody)
		}
	}
}

func TestCreateProfileValidation(t *testing.T) {
	h := newTestServer(t)
	tests := []struct{ name, body, want string }{
		{"no name", `{"name":""}`, "name is required"},
		{"unknown skill name", `{"name":"A","skills":[{"skill":"Cobol","level":3}]}`, "Cobol"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(t, h, http.MethodPost, "/api/profiles", tt.body)
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), tt.want) {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
		})
	}
}
