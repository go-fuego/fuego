package fuegochi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/go-fuego/fuego"
	"github.com/go-fuego/fuego/extra/fuegochi"
)

func TestMountedTypedRoute(t *testing.T) {
	app, root := fuego.NewServer(), chi.NewRouter()
	app.OpenAPI.Config.DisableLocalSave = true
	type payload struct {
		Name string `json:"name" validate:"required"`
	}
	type reply struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	mark := func(key string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				w.Header().Add("X-Middleware", key)
				next.ServeHTTP(w, req)
			})
		}
	}
	root.Route("/api", func(api chi.Router) {
		api.Use(mark("chi"))
		r := fuegochi.New(app, api, "/api")
		fuegochi.Post(r, "/items/{id:[0-9]{2,4}}", func(c fuego.ContextWithBody[payload]) (reply, error) {
			body, err := c.Body()
			return reply{ID: c.PathParam("id"), Name: body.Name}, err
		}, fuego.OptionDefaultStatusCode(http.StatusCreated), fuego.OptionMiddleware(mark("fuego")))
	})
	send := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		root.ServeHTTP(w, req)
		return w
	}

	ok := send("/api/items/42", `{"name":"sample"}`)
	var got reply
	err := json.Unmarshal(ok.Body.Bytes(), &got)
	if ok.Code != http.StatusCreated || err != nil || got != (reply{ID: "42", Name: "sample"}) {
		t.Fatalf("valid response: status %d, body %q, decode error %v", ok.Code, ok.Body, err)
	}
	if got := strings.Join(ok.Header().Values("X-Middleware"), ","); got != "chi,fuego" {
		t.Fatalf("middleware order = %q", got)
	}
	if bad := send("/api/items/42", "{}"); bad.Code < 400 || bad.Code >= 500 {
		t.Fatalf("invalid body must be a client error: %d, %s", bad.Code, bad.Body)
	}
	if bad := send("/api/items/no", `{"name":"sample"}`); bad.Code != http.StatusNotFound {
		t.Fatalf("Chi constraint was not applied: %d", bad.Code)
	}
	spec := app.OutputOpenAPISpec()
	path := spec.Paths.Find("/api/items/{id}")
	if path == nil || path.Post == nil || path.Post.RequestBody == nil || spec.Paths.Len() != 1 {
		t.Fatalf("expected one documented POST with a request body under /api/items/{id}")
	}
}

func TestAddStd(t *testing.T) {
	app, router := fuego.NewServer(), chi.NewRouter()
	app.OpenAPI.Config.DisableLocalSave = true
	fuegochi.AddStd(fuegochi.New(app, router, ""), http.MethodDelete, "/items/{id}", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("X-Item", chi.URLParam(req, "id"))
		w.WriteHeader(http.StatusNoContent)
	})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/items/example", nil))
	if w.Code != http.StatusNoContent || w.Header().Get("X-Item") != "example" {
		t.Fatalf("unexpected native handler response: %d, %v", w.Code, w.Header())
	}
	path := app.OutputOpenAPISpec().Paths.Find("/items/{id}")
	if path == nil || path.Delete == nil {
		t.Fatal("native handler missing from OpenAPI")
	}
}
