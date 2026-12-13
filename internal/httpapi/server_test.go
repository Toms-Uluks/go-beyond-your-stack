package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/store"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	g, err := skillgraph.Load(strings.NewReader(`[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 26, "name": "TypeScript", "parent_id": 7}
	]`))
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return New(g, st, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
}

func TestRoutes(t *testing.T) {
	h := newTestServer(t)

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   string
	}{
		{"health", http.MethodGet, "/healthz", http.StatusOK, `"ok"`},
		{"list skills", http.MethodGet, "/api/skills", http.StatusOK, `"TypeScript"`},
		{"get skill with ancestors", http.MethodGet, "/api/skills/26", http.StatusOK, `"ancestors":[7]`},
		{"leaf has empty children list", http.MethodGet, "/api/skills/26", http.StatusOK, `"children":[]`},
		{"unknown skill", http.MethodGet, "/api/skills/999", http.StatusNotFound, "skill not found"},
		{"bad id", http.MethodGet, "/api/skills/abc", http.StatusBadRequest, "must be a number"},
		{"wrong method", http.MethodPost, "/api/skills", http.StatusMethodNotAllowed, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %s, want it to contain %s", rec.Body.String(), tt.wantBody)
			}
		})
	}
}
