package fuego

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

type fixedArrayParams struct {
	IDs [2]int `query:"id"`
}

func newFixedArrayParamsContext(target string) *netHttpContext[any, fixedArrayParams] {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	return NewNetHTTPContext[any, fixedArrayParams](BaseRoute{}, httptest.NewRecorder(), req, readOptions{})
}

func fixedArrayParamsWithoutPanic(ctx *netHttpContext[any, fixedArrayParams]) (got fixedArrayParams, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	return ctx.Params()
}

func TestParamsWithFixedArray(t *testing.T) {
	t.Run("values", func(t *testing.T) {
		got, err := fixedArrayParamsWithoutPanic(newFixedArrayParamsContext("/test?id=1&id=2"))
		require.NoError(t, err)
		require.Equal(t, [2]int{1, 2}, got.IDs)
	})

	t.Run("too many values", func(t *testing.T) {
		_, err := fixedArrayParamsWithoutPanic(newFixedArrayParamsContext("/test?id=1&id=2&id=3"))
		require.Error(t, err)
		require.Contains(t, err.Error(), "too many values")
	})
}
