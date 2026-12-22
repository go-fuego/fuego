package fuego_test

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-fuego/fuego"
	"github.com/go-fuego/fuego/option"
	"github.com/go-fuego/fuego/param"
)

func TestParamsValidation(t *testing.T) {
	t.Run("Should enforce Required query parameter", func(t *testing.T) {
		s := fuego.NewServer()

		fuego.Get(s, "/test", dummyController,
			option.Query("name", "Name", param.Required(), param.Example("example1", "you")),
		)
		r := httptest.NewRequest("GET", "/test", nil)
		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, r)
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "name is a required query param")
	})

	t.Run("Should enforce Required header", func(t *testing.T) {
		s := fuego.NewServer()

		fuego.Get(s, "/test", dummyController,
			option.Header("foo", "header that is foo", param.Required()),
		)
		r := httptest.NewRequest("GET", "/test", nil)
		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, r)
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "foo is a required header")
	})

	t.Run("Should enforce Required cookie", func(t *testing.T) {
		s := fuego.NewServer()

		fuego.Get(s, "/test", dummyController,
			option.Cookie("bar", "cookie that is bar", param.Required()),
		)
		r := httptest.NewRequest("GET", "/test", nil)
		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, r)
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "bar is a required cookie")
	})
}

func TestParamsEnumValidation(t *testing.T) {
	t.Run("Should reject query param not in enum", func(t *testing.T) {
		s := fuego.NewServer()
		fuego.Get(s, "/test", dummyController,
			option.Query("sort", "Sort field", param.Enum("name", "age")),
		)
		r := httptest.NewRequest("GET", "/test?sort=invalid", nil)
		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, r)
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "invalid value")
	})

	t.Run("Should accept query param in enum", func(t *testing.T) {
		s := fuego.NewServer()
		fuego.Get(s, "/test", dummyController,
			option.Query("sort", "Sort field", param.Enum("name", "age")),
		)
		r := httptest.NewRequest("GET", "/test?sort=name", nil)
		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, r)
		require.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("Should skip enum check when param not provided", func(t *testing.T) {
		s := fuego.NewServer()
		fuego.Get(s, "/test", dummyController,
			option.Query("sort", "Sort field", param.Enum("name", "age")),
		)
		r := httptest.NewRequest("GET", "/test", nil)
		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, r)
		require.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("Should check every item of an array query param", func(t *testing.T) {
		s := fuego.NewServer()
		fuego.Get(s, "/test", dummyController,
			option.QueryArray("priority", "Priorities", reflect.Int, param.Enum(1, 2)),
		)
		for query, want := range map[string]int{
			"":                        http.StatusOK,
			"?priority=1":             http.StatusOK,
			"?priority=1&priority=2":  http.StatusOK,
			"?priority=99&priority=1": http.StatusBadRequest,
			"?priority=1&priority=99": http.StatusBadRequest,
		} {
			w := httptest.NewRecorder()
			s.Mux.ServeHTTP(w, httptest.NewRequest("GET", "/test"+query, nil))
			require.Equal(t, want, w.Code, query)
			if want == http.StatusBadRequest {
				require.Contains(t, w.Body.String(), `invalid value \"99\"`, query)
			}
		}
	})

	t.Run("Should reject header not in enum", func(t *testing.T) {
		s := fuego.NewServer()
		fuego.Get(s, "/test", dummyController,
			option.Header("X-Mode", "Mode", param.Enum("fast", "slow")),
		)
		r := httptest.NewRequest("GET", "/test", nil)
		r.Header.Set("X-Mode", "turbo")
		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, r)
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "invalid value")
	})

	t.Run("Should reject cookie not in enum", func(t *testing.T) {
		s := fuego.NewServer()
		fuego.Get(s, "/test", dummyController,
			option.Cookie("theme", "Theme", param.Enum("light", "dark")),
		)
		r := httptest.NewRequest("GET", "/test", nil)
		r.AddCookie(&http.Cookie{Name: "theme", Value: "neon"})
		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, r)
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "invalid value")
	})
}
