package fuego_test

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-fuego/fuego"
	"github.com/go-fuego/fuego/option"
	"github.com/go-fuego/fuego/param"
)

func TestParams(t *testing.T) {
	t.Run("All options", func(t *testing.T) {
		s := fuego.NewServer()

		route := fuego.Get(s, "/test", func(c fuego.ContextNoBody) (string, error) {
			name := c.QueryParam("name")
			age := c.QueryParamInt("age")
			isok := c.QueryParamBool("is_ok")

			return name + strconv.Itoa(age) + strconv.FormatBool(isok), nil
		},
			option.Query("name", "Name", fuego.ParamRequired(), fuego.ParamDefault("hey"), fuego.ParamExample("example1", "you")),
			option.QueryInt("age", "Age", fuego.ParamNullable(), fuego.ParamDefault(18), fuego.ParamExample("example1", 1)),
			option.QueryBool("is_ok", "Is OK?", fuego.ParamDefault(true), fuego.ParamExample("example1", true)),
		)

		require.NotNil(t, route)
		require.NotNil(t, route.Params)
		require.Len(t, route.Params, 4)
		require.Equal(t, "Name", route.Params["name"].Description)
		require.True(t, route.Params["name"].Required)
		require.Equal(t, "hey", route.Params["name"].Default)
		require.Equal(t, "you", route.Params["name"].Examples["example1"])
		require.Equal(t, "string", route.Params["name"].GoType)

		require.Equal(t, "Age", route.Params["age"].Description)
		require.True(t, route.Params["age"].Nullable)
		require.Equal(t, 18, route.Params["age"].Default)
		require.Equal(t, "integer", route.Params["age"].GoType)

		require.Equal(t, "Is OK?", route.Params["is_ok"].Description)
		require.True(t, route.Params["is_ok"].Default.(bool))

		require.Equal(t, "Accept", route.Params["Accept"].Name)
	})
}

func TestParamEnum(t *testing.T) {
	s := fuego.NewServer()
	values := []any{"name", "age"}
	enum := param.Enum(values...)
	values[0] = "changed"
	fuego.Get(s, "/test", func(c fuego.ContextNoBody) (string, error) {
		return c.QueryParam("sort"), nil
	},
		option.Query("sort", "Sort field", enum, param.Default("name")),
		option.QueryInt("size", "Page size", param.Enum(10, 50)),
		option.QueryArray("priority", "Filter by priorities", reflect.Int, param.Enum(1, 2)),
		option.Query("filter", "Free text filter"),
	)

	parameters := s.OpenAPI.Description().Paths.Find("/test").Get.Parameters
	sort := parameters.GetByInAndName("query", "sort").Schema.Value
	require.Equal(t, []any{"name", "age"}, sort.Enum)
	require.Equal(t, "name", sort.Default)
	require.Equal(t, []any{10, 50}, parameters.GetByInAndName("query", "size").Schema.Value.Enum)
	priority := parameters.GetByInAndName("query", "priority").Schema.Value
	require.Empty(t, priority.Enum)
	require.Equal(t, []any{1, 2}, priority.Items.Value.Enum)
	require.Empty(t, parameters.GetByInAndName("query", "filter").Schema.Value.Enum)

	// The new option describes the API without changing request validation.
	w := httptest.NewRecorder()
	s.Mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/test?sort=created", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "created", w.Body.String())
}
