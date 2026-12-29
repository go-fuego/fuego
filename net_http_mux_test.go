package fuego

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/require"
	"github.com/thejerf/slogassert"
)

// orderMiddleware sets the X-Test-Order Header on the request and
// X-Test-Response header on the response. It is
// used to test the order execution of our middleware
func orderMiddleware(s string) func(http.Handler) http.Handler {
	return func(handler http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Add("X-Test-Order", s)
			w.Header().Set("X-Test-Response", "response")
			handler.ServeHTTP(w, r)
		})
	}
}

// TestUse is used to mainly test the ordering of middleware execution
func TestUse(t *testing.T) {
	t.Run("base", func(t *testing.T) {
		s := NewServer()
		Use(s, orderMiddleware("First!"))
		Get(s, "/test", func(ctx ContextNoBody) (string, error) {
			return "test", nil
		})

		r := httptest.NewRequest(http.MethodGet, "/test", nil)
		r.Header.Set("X-Test-Order", "Start!")
		w := httptest.NewRecorder()

		s.Mux.ServeHTTP(w, r)

		require.Equal(t, []string{"Start!", "First!"}, r.Header["X-Test-Order"])
	})

	t.Run("multiple uses of Use", func(t *testing.T) {
		s := NewServer()
		Use(s, orderMiddleware("First!"))
		Use(s, orderMiddleware("Second!"))
		Get(s, "/test", func(ctx ContextNoBody) (string, error) {
			return "test", nil
		})

		r := httptest.NewRequest(http.MethodGet, "/test", nil)
		r.Header.Set("X-Test-Order", "Start!")
		w := httptest.NewRecorder()

		s.Mux.ServeHTTP(w, r)

		require.Equal(t, []string{"Start!", "First!", "Second!"}, r.Header["X-Test-Order"])
	})

	t.Run("variadic use of Use", func(t *testing.T) {
		s := NewServer()
		Use(s, orderMiddleware("First!"))
		Use(s, orderMiddleware("Second!"), orderMiddleware("Third!"))
		Get(s, "/test", func(ctx ContextNoBody) (string, error) {
			return "test", nil
		})

		r := httptest.NewRequest(http.MethodGet, "/test", nil)
		r.Header.Set("X-Test-Order", "Start!")
		w := httptest.NewRecorder()

		s.Mux.ServeHTTP(w, r)

		require.Equal(t, []string{"Start!", "First!", "Second!", "Third!"}, r.Header["X-Test-Order"])
	})

	t.Run("group middlewares", func(t *testing.T) {
		s := NewServer()
		Use(s, orderMiddleware("First!"))
		group := Group(s, "/group")
		Use(group, orderMiddleware("Second!"))
		Use(group, orderMiddleware("Third!"))
		Get(group, "/test", func(ctx ContextNoBody) (string, error) {
			return "test", nil
		})

		r := httptest.NewRequest(http.MethodGet, "/group/test", nil)
		r.Header.Set("X-Test-Order", "Start!")
		w := httptest.NewRecorder()

		s.Mux.ServeHTTP(w, r)

		require.Equal(t, []string{"Start!", "First!", "Second!", "Third!"}, r.Header["X-Test-Order"])
	})
}

func TestUseStd(t *testing.T) {
	s := NewServer()
	UseStd(s, dummyMiddleware)
	GetStd(s, "/test", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test") != "test" {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("middleware not registered"))
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("test successful"))
	})

	r := httptest.NewRequest(http.MethodGet, "/test", nil)

	w := httptest.NewRecorder()

	s.Mux.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "test successful", w.Body.String())
}

func TestAll(t *testing.T) {
	s := NewServer()
	All(s, "/test", func(ctx ContextNoBody) (string, error) {
		return "test", nil
	})

	t.Run("get", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/test", nil)
		w := httptest.NewRecorder()

		s.Mux.ServeHTTP(w, r)

		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, "test", w.Body.String())
	})

	t.Run("post", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/test", nil)
		w := httptest.NewRecorder()

		s.Mux.ServeHTTP(w, r)

		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, "test", w.Body.String())
	})
}

func TestGet(t *testing.T) {
	s := NewServer()
	Get(s, "/test", func(ctx ContextNoBody) (string, error) {
		return "test", nil
	})

	r := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()

	s.Mux.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "test", w.Body.String())
}

func TestPost(t *testing.T) {
	s := NewServer()
	Post(s, "/test", func(ctx ContextNoBody) (string, error) {
		return "test", nil
	})

	r := httptest.NewRequest(http.MethodPost, "/test", nil)
	w := httptest.NewRecorder()

	s.Mux.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "test", w.Body.String())
}

func TestPut(t *testing.T) {
	s := NewServer()
	Put(s, "/test", func(ctx ContextNoBody) (string, error) {
		return "test", nil
	})

	r := httptest.NewRequest(http.MethodPut, "/test", nil)
	w := httptest.NewRecorder()

	s.Mux.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "test", w.Body.String())
}

func TestPatch(t *testing.T) {
	s := NewServer()
	Patch(s, "/test", func(ctx ContextNoBody) (string, error) {
		return "test", nil
	})

	r := httptest.NewRequest(http.MethodPatch, "/test", nil)
	w := httptest.NewRecorder()

	s.Mux.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "test", w.Body.String())
}

func TestDelete(t *testing.T) {
	s := NewServer()
	Delete(s, "/test", func(ctx ContextNoBody) (string, error) {
		return "test", nil
	})

	r := httptest.NewRequest(http.MethodDelete, "/test", nil)
	w := httptest.NewRecorder()

	s.Mux.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "test", w.Body.String())
}

func TestHandle(t *testing.T) {
	s := NewServer()
	Handle(s, "/test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("test successful"))
	}), OptionMiddleware(orderMiddleware("Handle")))

	r := httptest.NewRequest(http.MethodGet, "/test", nil)

	w := httptest.NewRecorder()

	s.Mux.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "test successful", w.Body.String())
	require.Equal(t, []string{"Handle"}, r.Header["X-Test-Order"])

	t.Run("group options", func(t *testing.T) {
		s := NewServer()
		Use(s, orderMiddleware("server"))
		group := Group(s, "/api", OptionMiddleware(orderMiddleware("group")))
		Handle(group, "/test", http.NotFoundHandler(), OptionMiddleware(orderMiddleware("route")))

		r := httptest.NewRequest(http.MethodGet, "/api/test", nil)
		s.Mux.ServeHTTP(httptest.NewRecorder(), r)

		require.Equal(t, []string{"server", "group", "route"}, r.Header["X-Test-Order"])
	})

	t.Run("keeps a subtree with WithStripTrailingSlash", func(t *testing.T) {
		s := NewServer(WithStripTrailingSlash())
		Handle(s, "/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/static/app.css", nil))

		require.Equal(t, http.StatusOK, w.Code)
	})
}

func TestAllStd(t *testing.T) {
	s := NewServer()
	AllStd(s, "/test", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("test successful"))
	})

	t.Run("get", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPatch, "/test", nil)

		w := httptest.NewRecorder()

		s.Mux.ServeHTTP(w, r)

		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, "test successful", w.Body.String())
	})

	t.Run("post", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/test", nil)

		w := httptest.NewRecorder()

		s.Mux.ServeHTTP(w, r)

		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, "test successful", w.Body.String())
	})
}

func TestGetStd(t *testing.T) {
	s := NewServer()
	GetStd(s, "/test", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("test successful"))
	})

	r := httptest.NewRequest(http.MethodGet, "/test", nil)

	w := httptest.NewRecorder()

	s.Mux.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "test successful", w.Body.String())
}

func TestPostStd(t *testing.T) {
	s := NewServer()
	PostStd(s, "/test", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("test successful"))
	})

	r := httptest.NewRequest(http.MethodPost, "/test", nil)

	w := httptest.NewRecorder()

	s.Mux.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "test successful", w.Body.String())
}

func TestPutStd(t *testing.T) {
	s := NewServer()
	PutStd(s, "/test", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("test successful"))
	})

	r := httptest.NewRequest(http.MethodPut, "/test", nil)

	w := httptest.NewRecorder()

	s.Mux.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "test successful", w.Body.String())
}

func TestPatchStd(t *testing.T) {
	s := NewServer()
	PatchStd(s, "/test", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("test successful"))
	})

	r := httptest.NewRequest(http.MethodPatch, "/test", nil)

	w := httptest.NewRecorder()

	s.Mux.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "test successful", w.Body.String())
}

func TestDeleteStd(t *testing.T) {
	s := NewServer()
	DeleteStd(s, "/test", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("test successful"))
	})

	r := httptest.NewRequest(http.MethodDelete, "/test", nil)

	w := httptest.NewRecorder()

	s.Mux.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "test successful", w.Body.String())
}

func TestRegister(t *testing.T) {
	t.Run("register route", func(t *testing.T) {
		s := NewServer()

		route := Register(s, Route[any, any, any]{
			BaseRoute: BaseRoute{
				Path:   "/test",
				Method: http.MethodGet,
			},
		}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

		require.NotNil(t, route)
	})

	t.Run("register route with operation pre-created", func(t *testing.T) {
		s := NewServer()

		route := Register(s, Route[any, any, any]{
			BaseRoute: BaseRoute{
				Path:   "/test",
				Method: http.MethodGet,
				Operation: &openapi3.Operation{
					Tags:        []string{"my-tag"},
					Summary:     "my-summary",
					Description: "my-description",
					OperationID: "my-operation-id",
				},
			},
		}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

		require.NotNil(t, route)
		require.Equal(t, []string{"my-tag"}, route.Operation.Tags)
		require.Equal(t, "my-summary", route.Operation.Summary)
		require.Contains(t, route.Operation.Description, "my-description")
		require.Equal(t, "my-operation-id", route.Operation.OperationID)
	})

	t.Run("register route with operation pre-created but with overrides", func(t *testing.T) {
		s := NewServer()

		route := Register(s, Route[any, any, any]{
			BaseRoute: BaseRoute{
				Path:   "/test",
				Method: http.MethodGet,
				Operation: &openapi3.Operation{
					Tags:        []string{"my-tag"},
					Summary:     "my-summary",
					Description: "my-description\n",
					OperationID: "my-operation-id",
				},
			},
		}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}),
			OptionOperationID("new-operation-id"),
			OptionSummary("new-summary"),
			OptionOverrideDescription("new-description"),
			OptionTags("new-tag"),
		)

		require.NotNil(t, route)
		require.Equal(t, []string{"my-tag", "new-tag"}, route.Operation.Tags)
		require.Equal(t, "new-summary", route.Operation.Summary)
		require.Equal(t, "new-description", route.Operation.Description)
		require.Equal(t, "new-operation-id", route.Operation.OperationID)
	})
}

func TestGroupInheritance(t *testing.T) {
	s := NewServer()
	group := Group(s, "/group",
		OptionHeader("Header-1", ""),
	)
	group2 := Group(group, "/group2",
		OptionHeader("Header-2", ""),
	)

	t.Run("group inheritance", func(t *testing.T) {
		route := Get(group2, "/test", func(ctx ContextNoBody) (string, error) {
			return "test", nil
		})

		require.Len(t, route.Operation.Parameters, 3)
		require.NotNil(t, route.Operation.Parameters.GetByInAndName("header", "Header-1"))
		require.NotNil(t, route.Operation.Parameters.GetByInAndName("header", "Header-2"))
		require.NotNil(t, route.Operation.Parameters.GetByInAndName("header", "Accept"))
		require.Nil(t, route.Operation.Parameters.GetByInAndName("header", "Not-exists"))
	})
}

func TestGroupTagsOnRoute(t *testing.T) {
	t.Run("route tag inheritance", func(t *testing.T) {
		s := NewServer(
			WithRouteOptions(OptionTags("my-server-tag")),
		)
		route := Get(s, "/path", func(ctx ContextNoBody) (string, error) {
			return "test", nil
		})
		require.Equal(t, []string{"my-server-tag"}, route.Operation.Tags)
	})

	t.Run("route tag add", func(t *testing.T) {
		s := NewServer(
			WithRouteOptions(OptionTags("my-server-tag")),
		)

		route := Get(s, "/path", func(ctx ContextNoBody) (string, error) {
			return "test", nil
		},
			OptionTags("my-route-tag"),
		)

		require.Equal(t, []string{"my-server-tag", "my-route-tag"}, route.Operation.Tags)
	})

	t.Run("do not add empty tag group", func(t *testing.T) {
		s := NewServer()
		groupEmpty := Group(s, "")
		groupSlash := Group(s, "/")
		routeEmpty := Get(groupEmpty, "/empty", dummyController)
		routeSlash := Get(groupSlash, "/slash", dummyController)

		require.Nil(t, routeEmpty.Operation.Tags)
		require.Nil(t, routeSlash.Operation.Tags)
	})
}

func TestHideOpenapiRoutes(t *testing.T) {
	t.Run("hide main server", func(t *testing.T) {
		s := NewServer()
		Get(s, "/not-hidden", func(ctx ContextNoBody) (string, error) { return "", nil })
		s.Hide()
		Get(s, "/test", func(ctx ContextNoBody) (string, error) { return "", nil })

		require.NotNil(t, s.OpenAPI.Description().Paths.Find("/not-hidden"))
		require.Nil(t, s.OpenAPI.Description().Paths.Find("/test"))
	})

	t.Run("hide group", func(t *testing.T) {
		s := NewServer()
		Get(s, "/not-hidden", func(ctx ContextNoBody) (string, error) { return "", nil })

		g := Group(s, "/group").Hide()
		Get(g, "/test", func(ctx ContextNoBody) (string, error) { return "", nil })

		require.NotNil(t, s.OpenAPI.Description().Paths.Find("/not-hidden"))
		require.Nil(t, s.OpenAPI.Description().Paths.Find("/group/test"))
	})

	t.Run("hide group but not other group", func(t *testing.T) {
		s := NewServer()
		g := Group(s, "/group").Hide()
		Get(g, "/test", func(ctx ContextNoBody) (string, error) { return "test", nil })

		g2 := Group(s, "/group2")
		Get(g2, "/test", func(ctx ContextNoBody) (string, error) { return "test", nil })

		require.Nil(t, s.OpenAPI.Description().Paths.Find("/group/test"))
		require.NotNil(t, s.OpenAPI.Description().Paths.Find("/group2/test"))
	})

	t.Run("hide group but show sub group", func(t *testing.T) {
		s := NewServer()
		g := Group(s, "/group").Hide()
		Get(g, "/test", func(ctx ContextNoBody) (string, error) { return "test", nil })

		g2 := Group(g, "/sub").Show()
		Get(g2, "/test", func(ctx ContextNoBody) (string, error) { return "test", nil })

		require.Nil(t, s.OpenAPI.Description().Paths.Find("/group/test"))
		require.NotNil(t, s.OpenAPI.Description().Paths.Find("/group/sub/test"))
	})
}

func BenchmarkRequest(b *testing.B) {
	type Resp struct {
		Name string `json:"name"`
	}

	b.Run("fuego server and fuego post", func(b *testing.B) {
		s := NewServer()
		Post(s, "/test", func(c ContextWithBody[MyStruct]) (Resp, error) {
			body, err := c.Body()
			if err != nil {
				return Resp{}, err
			}

			return Resp{Name: body.B}, nil
		})

		for range b.N {
			r := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(`{"b":"M. John","c":3}`))
			w := httptest.NewRecorder()

			s.Mux.ServeHTTP(w, r)

			if w.Code != http.StatusOK || w.Body.String() != crlf(`{"name":"M. John"}`) {
				b.Fail()
			}
		}
	})

	b.Run("fuego server and std post", func(b *testing.B) {
		s := NewServer()
		PostStd(s, "/test", func(w http.ResponseWriter, r *http.Request) {
			var body MyStruct
			err := json.NewDecoder(r.Body).Decode(&body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			resp := Resp{
				Name: body.B,
			}
			err = json.NewEncoder(w).Encode(resp)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
		})

		for range b.N {
			r := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(`{"b":"M. John","c":3}`))
			w := httptest.NewRecorder()

			s.Mux.ServeHTTP(w, r)

			if w.Code != http.StatusOK || w.Body.String() != crlf(`{"name":"M. John"}`) {
				b.Fail()
			}
		}
	})

	b.Run("std server and std post", func(b *testing.B) {
		mux := http.NewServeMux()
		mux.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
			var body MyStruct
			err := json.NewDecoder(r.Body).Decode(&body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			resp := Resp{
				Name: body.B,
			}
			err = json.NewEncoder(w).Encode(resp)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
		})

		for range b.N {
			r := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(`{"b":"M. John","c":3}`))
			w := httptest.NewRecorder()

			mux.ServeHTTP(w, r)

			if w.Code != http.StatusOK || w.Body.String() != crlf(`{"name":"M. John"}`) {
				b.Fail()
			}
		}
	})
}

func TestGroup(t *testing.T) {
	s := NewServer()

	main := Group(s, "/")
	Use(main, dummyMiddleware) // middleware is scoped to the group
	Get(main, "/main", func(ctx ContextNoBody) (string, error) {
		return "main", nil
	})

	group1 := Group(s, "/group")
	Get(group1, "/route1", func(ctx ContextNoBody) (string, error) {
		return "route1", nil
	})

	group2 := Group(s, "/group2")
	Use(group2, dummyMiddleware) // middleware is scoped to the group
	Get(group2, "/route2", func(ctx ContextNoBody) (string, error) {
		return "route2", nil
	})

	subGroup := Group(group1, "/sub")

	Get(subGroup, "/route3", func(ctx ContextNoBody) (string, error) {
		return "route3", nil
	})

	t.Run("route1", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/group/route1", nil)
		w := httptest.NewRecorder()

		s.Mux.ServeHTTP(w, r)

		require.Equal(t, "route1", w.Body.String())
		require.Empty(t, w.Header().Get("X-Test-Response"), "middleware is not set to this group")
	})

	t.Run("route2", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/group2/route2", nil)
		w := httptest.NewRecorder()

		s.Mux.ServeHTTP(w, r)

		require.Equal(t, "route2", w.Body.String())
		require.Equal(t, "response", w.Header().Get("X-Test-Response"))
	})

	t.Run("route3", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/group/sub/route3", nil)
		w := httptest.NewRecorder()

		s.Mux.ServeHTTP(w, r)

		require.Equal(t, "route3", w.Body.String())
		require.Empty(t, w.Header().Get("X-Test-Response"), "middleware is not inherited")
	})

	t.Run("main group", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/main", nil)
		w := httptest.NewRecorder()

		s.Mux.ServeHTTP(w, r)

		require.Equal(t, "main", w.Body.String())
		require.Equal(t, "response", w.Header().Get("X-Test-Response"), "middleware is not set to this group")
	})

	t.Run("group path can end with a slash (but with a warning)", func(t *testing.T) {
		handler := slogassert.New(t, slog.LevelWarn, nil)

		s := NewServer(
			WithLogHandler(handler),
		)

		g := Group(s, "/slash/")
		require.Equal(t, "/slash/", g.basePath)

		handler.AssertMessage("Group path should not end with a slash.")
	})
}

func TestGroupTags(t *testing.T) {
	t.Run("inherit tags", func(t *testing.T) {
		s := NewServer(
			WithRouteOptions(OptionTags("my-server-tag")),
		)
		group := Group(s, "/slash")
		route := Get(group, "/test", dummyController)

		require.Equal(t, []string{"my-server-tag", "slash"}, route.Operation.Tags)
	})
	t.Run("override parent tags", func(t *testing.T) {
		s := NewServer(
			WithRouteOptions(OptionTags("my-server-tag")),
		)
		group := Group(s, "/slash",
			OptionTags("my-group-tag"),
		)
		route := Get(group, "/test", dummyController)

		require.Equal(t, []string{"my-server-tag", "slash", "my-group-tag"}, route.Operation.Tags)
	})
	t.Run("add child group tag", func(t *testing.T) {
		s := NewServer(
			WithRouteOptions(OptionTags("my-server-tag")),
		)
		group := Group(s, "/slash",
			OptionTags("my-group-tag"),
		)
		route := Get(group, "/test", dummyController)

		require.Equal(t, []string{"my-server-tag", "slash", "my-group-tag"}, route.Operation.Tags)
	})

	t.Run("multiple groups inheritance", func(t *testing.T) {
		s := NewServer(
			WithRouteOptions(OptionTags("my-server-tag")),
		)
		group := Group(s, "/slash",
			OptionTags("my-group-tag"),
		)
		childGroup := Group(group, "/slash",
			OptionTags("my-childGroup-tag"),
		)
		route := Get(childGroup, "/test", dummyController)

		require.Equal(t, []string{"my-server-tag", "slash", "my-group-tag", "my-childGroup-tag"}, route.Operation.Tags)
	})
}

func Test_GroupRouteMiddleware(t *testing.T) {
	s := NewServer()
	groupOne := Group(s, "/one",
		OptionHeader("X-Header", "header description"),
		OptionMiddleware(orderMiddleware("group one middleware")),
	)
	groupTwo := Group(groupOne, "",
		OptionMiddleware(orderMiddleware("group two middleware")),
	)

	Get(groupTwo, "/", func(ctx ContextNoBody) (string, error) {
		return "just /", nil
	})
	Get(groupOne, "/zap", func(ctx ContextNoBody) (string, error) {
		return "zap", nil
	})
	Get(groupTwo, "/foo", func(ctx ContextNoBody) (string, error) {
		return "foo", nil
	}, OptionMiddleware(dummyMiddleware))

	t.Run("should have both middlewares", func(t *testing.T) {
		t.Run("sequential ordering of registration", func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/one/", nil)
			w := httptest.NewRecorder()
			s.Mux.ServeHTTP(w, r)
			require.Equal(t, []string{"group one middleware", "group two middleware"}, r.Header["X-Test-Order"])
		})
		t.Run("out of order registration", func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/one/foo", nil)
			w := httptest.NewRecorder()
			s.Mux.ServeHTTP(w, r)
			require.Equal(t, []string{"group one middleware", "group two middleware"}, r.Header["X-Test-Order"])
		})
	})
	t.Run("should have group one middleware", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/one/zap", nil)
		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, r)
		require.Equal(t, []string{"group one middleware"}, r.Header["X-Test-Order"])
	})
}

func ExampleContextNoBody_SetCookie() {
	s := NewServer()
	Get(s, "/test", func(c ContextNoBody) (string, error) {
		c.SetCookie(http.Cookie{
			Name:  "name",
			Value: "value",
		})
		return "test", nil
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/test", nil)

	s.Mux.ServeHTTP(w, r)

	fmt.Println(w.Result().Cookies()[0].Name)
	fmt.Println(w.Result().Cookies()[0].Value)

	// Output:
	// name
	// value
}

func ExampleContextNoBody_SetHeader() {
	s := NewServer()
	Get(s, "/test", func(c ContextNoBody) (string, error) {
		c.SetHeader("X-Test", "test")
		return "test", nil
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/test", nil)

	s.Mux.ServeHTTP(w, r)

	fmt.Println(w.Header().Get("X-Test"))

	// Output:
	// test
}

func wrappedFunc(custom string) func(string) string {
	return func(s string) string {
		return s + custom
	}
}

func TestNameFromNamespace(t *testing.T) {
	testCases := []struct {
		name string

		opts           []func(string) string
		route          Route[any, any, any]
		expectedOutput string
	}{
		{
			name: "base",

			route: Route[any, any, any]{
				BaseRoute: BaseRoute{
					FullName: "pkg.test.MyFunc1",
				},
			},
			expectedOutput: "MyFunc1",
		},
		{
			name: "with camelToHuman",

			route: Route[any, any, any]{
				BaseRoute: BaseRoute{
					FullName: "pkg.test.MyFunc1",
				},
			},
			opts: []func(string) string{
				camelToHuman,
			},
			expectedOutput: "my func1",
		},
		{
			name: "with inline opt",

			route: Route[any, any, any]{
				BaseRoute: BaseRoute{
					FullName: "pkg.test.MyFunc1",
				},
			},
			opts: []func(string) string{
				camelToHuman,
				func(s string) string {
					return s + " foo"
				},
			},
			expectedOutput: "my func1 foo",
		},
		{
			name: "with wrapped func",

			route: Route[any, any, any]{
				BaseRoute: BaseRoute{
					FullName: "pkg.test.MyFunc1",
				},
			},
			opts: []func(string) string{
				wrappedFunc("Foo"),
				camelToHuman,
			},
			expectedOutput: "my func1 foo",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := tc.route.NameFromNamespace(tc.opts...)
			require.Equal(t, tc.expectedOutput, actual)
		})
	}
}

func BenchmarkCamelToHuman(b *testing.B) {
	b.Run("camelToHuman", func(b *testing.B) {
		for range b.N {
			camelToHuman("listAllRecipes")
		}
	})
}

func TestCamelToHuman(t *testing.T) {
	testCases := []struct {
		input  string
		output string
	}{
		{"listAllRecipes", "list all recipes"},
		{"get5Recipes", "get5 recipes"},
		{"getHTTP", "get h t t p"},
		{"getHTTP2", "get h t t p2"},
		{"getHTTP2Server", "get h t t p2 server"},
	}

	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			require.Equal(t, tc.output, camelToHuman(tc.input))
		})
	}
}

// Regression tests for GHSA-86fj-2747-56pc: groups must not share slice
// backing arrays with their parent or siblings.
func TestGroupMiddlewareIsolation(t *testing.T) {
	pass := func(h http.Handler) http.Handler { return h }
	deny := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		})
	}
	secret := func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("secret")) }
	get := func(s *Server, path string) int {
		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w.Code
	}
	newServer := func(n int, oneCall bool) *Server {
		s := NewServer()
		if oneCall {
			mws := make([]func(http.Handler) http.Handler, n)
			for i := range mws {
				mws[i] = pass
			}
			Use(s, mws...)
		} else {
			for range n {
				Use(s, pass)
			}
		}
		return s
	}

	for _, oneCall := range []bool{false, true} {
		for n := range 9 {
			t.Run(fmt.Sprintf("Use sibling n=%d oneCall=%v", n, oneCall), func(t *testing.T) {
				s := newServer(n, oneCall)
				admin := Group(s, "/admin")
				Use(admin, deny)
				user := Group(s, "/user")
				Use(user, pass)
				GetStd(admin, "/x", secret)
				require.Equal(t, http.StatusForbidden, get(s, "/admin/x"))
			})

			t.Run(fmt.Sprintf("parent route after child Use n=%d oneCall=%v", n, oneCall), func(t *testing.T) {
				s := newServer(n, oneCall)
				admin := Group(s, "/admin")
				Use(admin, deny)
				GetStd(s, "/public", secret, OptionMiddleware(pass))
				GetStd(admin, "/x", secret)
				require.Equal(t, http.StatusForbidden, get(s, "/admin/x"))
				require.Equal(t, http.StatusOK, get(s, "/public"))
			})

			t.Run(fmt.Sprintf("OptionMiddleware sibling n=%d oneCall=%v", n, oneCall), func(t *testing.T) {
				s := newServer(n, oneCall)
				api := Group(s, "/api", OptionSummary("a"), OptionDescription("b"))
				admin := Group(api, "/admin", OptionMiddleware(deny))
				Group(api, "/user", OptionMiddleware(pass))
				GetStd(admin, "/x", secret)
				require.Equal(t, http.StatusForbidden, get(s, "/api/admin/x"))
			})

			t.Run(fmt.Sprintf("parent route after child OptionMiddleware n=%d oneCall=%v", n, oneCall), func(t *testing.T) {
				s := newServer(n, oneCall)
				api := Group(s, "/api", OptionSummary("a"), OptionDescription("b"))
				admin := Group(api, "/admin", OptionMiddleware(deny))
				GetStd(api, "/public", secret, OptionMiddleware(pass))
				GetStd(admin, "/x", secret)
				require.Equal(t, http.StatusForbidden, get(s, "/api/admin/x"))
				require.Equal(t, http.StatusOK, get(s, "/api/public"))
			})
		}
	}
}
