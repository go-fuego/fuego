package fuego

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type namedInterface interface{ Name() string }

func TestSchemaOfAny(t *testing.T) {
	for name, v := range map[string]any{
		"slice":          []any{},
		"map":            map[string]any{},
		"DataOrTemplate": DataOrTemplate[any]{},
		"pointer":        new(any),
	} {
		t.Run(name, func(t *testing.T) {
			tag := SchemaTagFromType(NewOpenAPI(), v)
			require.Equal(t, "unknown-interface", tag.Name)
		})
	}

	t.Run("a named interface keeps its name", func(t *testing.T) {
		tag := SchemaTagFromType(NewOpenAPI(), []namedInterface{})
		require.Equal(t, "namedInterface", tag.Name)
	})
}

func TestSpecWithAnyIsValid(t *testing.T) {
	s := NewServer()
	Get(s, "/slice", func(ContextNoBody) ([]any, error) { return nil, nil })
	Get(s, "/map", func(ContextNoBody) (map[string]any, error) { return nil, nil })
	Get(s, "/generic", func(ContextNoBody) (DataOrTemplate[any], error) { return DataOrTemplate[any]{}, nil })

	s.OutputOpenAPISpec()

	require.NoError(t, s.OpenAPI.Description().Validate(context.Background()))
}

func TestRequestBodyWithAnyIsDocumented(t *testing.T) {
	s := NewServer()
	route := Post(s, "/body", func(ContextWithBody[map[string]any]) (string, error) { return "", nil })
	noBody := Post(s, "/no-body", func(ContextNoBody) (string, error) { return "", nil })

	s.OutputOpenAPISpec()

	require.NotNil(t, route.Operation.RequestBody)
	require.Nil(t, noBody.Operation.RequestBody)
	require.NoError(t, s.OpenAPI.Description().Validate(context.Background()))
}
