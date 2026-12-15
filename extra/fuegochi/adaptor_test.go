package fuegochi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/go-fuego/fuego"
	"github.com/go-fuego/fuego/extra/fuegochi"
)

func TestMountedTypedRoute(t *testing.T) {
	app, root := fuego.NewEngine(), chi.NewRouter()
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
		r := fuegochi.WithMountPath(api, "/api")
		fuegochi.Post(app, r, "/items/{id:[0-9]{2,4}}", func(c fuego.ContextWithBody[payload]) (reply, error) {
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
	require.Equal(t, http.StatusCreated, ok.Code, "body: %s", ok.Body)
	require.NoError(t, json.Unmarshal(ok.Body.Bytes(), &got))
	require.Equal(t, reply{ID: "42", Name: "sample"}, got)
	require.Equal(t, []string{"chi", "fuego"}, ok.Header().Values("X-Middleware"))

	bad := send("/api/items/42", "{}")
	require.GreaterOrEqual(t, bad.Code, http.StatusBadRequest, "body: %s", bad.Body)
	require.Less(t, bad.Code, http.StatusInternalServerError, "body: %s", bad.Body)
	require.Equal(t, http.StatusNotFound, send("/api/items/no", `{"name":"sample"}`).Code)

	spec := app.OutputOpenAPISpec()
	require.Equal(t, 1, spec.Paths.Len())
	path := spec.Paths.Find("/api/items/{id}")
	require.NotNil(t, path)
	require.NotNil(t, path.Post)
	require.NotNil(t, path.Post.RequestBody)
}

func TestDeleteChi(t *testing.T) {
	app, router := fuego.NewEngine(), chi.NewRouter()
	app.OpenAPI.Config.DisableLocalSave = true
	fuegochi.DeleteChi(app, router, "/items/{id}", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("X-Item", chi.URLParam(req, "id"))
		w.WriteHeader(http.StatusNoContent)
	})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/items/example", nil))
	require.Equal(t, http.StatusNoContent, w.Code)
	require.Equal(t, "example", w.Header().Get("X-Item"))
	path := app.OutputOpenAPISpec().Paths.Find("/items/{id}")
	require.NotNil(t, path)
	require.NotNil(t, path.Delete)
}

func TestOpenAPIRoutes(t *testing.T) {
	engine := fuego.NewEngine()
	engine.OpenAPI.Config.DisableLocalSave = true
	engine.OpenAPI.Config.SpecURL = "/docs/schema.json"
	engine.OpenAPI.Config.SwaggerURL = "/docs"
	engine.OpenAPI.Config.SwaggerMiddlewares = []func(http.Handler) http.Handler{
		func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Docs", "true")
				next.ServeHTTP(w, r)
			})
		},
	}
	router := chi.NewRouter()
	fuegochi.Put(engine, router, "/items/{id}", func(c fuego.ContextNoBody) (string, error) {
		return c.PathParam("id"), nil
	})
	engine.RegisterOpenAPIRoutes(&fuegochi.OpenAPIHandler{Router: router})

	request := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w
	}
	got := request(http.MethodPut, "/items/sample")
	require.Equal(t, http.StatusOK, got.Code)
	require.Contains(t, got.Body.String(), "sample")

	spec := request(http.MethodGet, "/docs/schema.json")
	var doc struct {
		Paths map[string]map[string]json.RawMessage
	}
	require.Equal(t, http.StatusOK, spec.Code)
	require.Equal(t, "true", spec.Header().Get("X-Docs"))
	require.NoError(t, json.Unmarshal(spec.Body.Bytes(), &doc))
	require.Len(t, doc.Paths, 1)
	require.NotNil(t, doc.Paths["/items/{id}"]["put"])

	ui := request(http.MethodGet, "/docs")
	require.Equal(t, http.StatusOK, ui.Code)
	require.Equal(t, "true", ui.Header().Get("X-Docs"))
	require.Contains(t, ui.Body.String(), "/docs/schema.json")
}
