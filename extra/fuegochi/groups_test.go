package fuegochi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/go-fuego/fuego"
	"github.com/go-fuego/fuego/extra/fuegochi"
)

func TestMountedRouterNesting(t *testing.T) {
	app, root := fuego.NewEngine(), chi.NewRouter()
	app.OpenAPI.Config.DisableLocalSave = true

	mark := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Grouped", "yes")
			next.ServeHTTP(w, r)
		})
	}
	native := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}

	root.Route("/api", func(original chi.Router) {
		api := fuegochi.WithMountPath(original, "/api/")
		g := api.Group(func(g chi.Router) {
			g.Use(mark)
			articles := g.Route("/articles/{id:[0-9]{2,4}}/", func(r chi.Router) {
				fuegochi.Get(app, r.With(), "/", func(c fuego.ContextNoBody) (string, error) {
					return c.PathParam("id"), nil
				})
			})
			fuegochi.DeleteChi(app, articles.Group(nil), "/draft", native)
		})
		fuegochi.HeadChi(app, g.With(), "/status", native)
		fuegochi.GetChi(app, api, "/outside", native)
	})

	for _, tc := range []struct {
		method, path, specPath string
		status                 int
		grouped                bool
	}{
		{http.MethodGet, "/api/articles/42/", "/api/articles/{id}/", http.StatusOK, true},
		{http.MethodDelete, "/api/articles/42/draft", "/api/articles/{id}/draft", http.StatusNoContent, true},
		{http.MethodHead, "/api/status", "/api/status", http.StatusNoContent, true},
		{http.MethodGet, "/api/outside", "/api/outside", http.StatusNoContent, false},
		{http.MethodGet, "/api/articles/no/", "", http.StatusNotFound, false},
	} {
		w := httptest.NewRecorder()
		root.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status || (w.Header().Get("X-Grouped") == "yes") != tc.grouped {
			t.Errorf("%s %s: status %d, grouped=%q; want %d, grouped=%v", tc.method, tc.path, w.Code, w.Header().Get("X-Grouped"), tc.status, tc.grouped)
		}
		if tc.specPath != "" {
			path := app.OutputOpenAPISpec().Paths.Find(tc.specPath)
			if path == nil || path.GetOperation(tc.method) == nil {
				t.Errorf("%s %s missing from OpenAPI", tc.method, tc.specPath)
			}
		}
	}
	if n := app.OutputOpenAPISpec().Paths.Len(); n != 4 {
		t.Errorf("OpenAPI has %d paths; want 4", n)
	}
}
