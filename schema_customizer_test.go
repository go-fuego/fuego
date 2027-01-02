package fuego

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDetermineFieldConstraints(t *testing.T) {
	t.Run("non-struct type is a no-op", func(t *testing.T) {
		schema := &openapi3.Schema{}
		determineFieldConstraints(reflect.TypeFor[string](), schema)
		assert.Empty(t, schema.Required)
	})
	t.Run("private field is skipped", func(t *testing.T) {
		type S struct {
			private string //nolint:unused
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.Empty(t, schema.Required)
	})
	t.Run("json tag - is skipped", func(t *testing.T) {
		type S struct {
			Hidden string `json:"-"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.Empty(t, schema.Required)
	})

	t.Run("field without omitempty is required", func(t *testing.T) {
		type S struct {
			Name string `json:"name"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"name": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.Contains(t, schema.Required, "name")
	})

	t.Run("field with omitempty is not required", func(t *testing.T) {
		type S struct {
			Name string `json:"name,omitempty"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"name": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.NotContains(t, schema.Required, "name")
	})

	t.Run("field with validate:\"required\" is required", func(t *testing.T) {
		type S struct {
			Name string `json:"name,omitempty" validate:"required"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"name": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.Contains(t, schema.Required, "name")
		assert.False(t, schema.Properties["name"].Value.Type.Includes("null"))
	})

	t.Run("field with omitzero is not required", func(t *testing.T) {
		type Nested struct {
			A string `json:"a"`
		}
		type S struct {
			Origin Nested `json:"origin,omitzero"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"origin": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.NotContains(t, schema.Required, "origin")
	})

	t.Run("field with omitzero and validate:\"required\" is required", func(t *testing.T) {
		type Nested struct {
			A string `json:"a"`
		}
		type S struct {
			Origin Nested `json:"origin,omitzero" validate:"required"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"origin": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.Contains(t, schema.Required, "origin")
	})

	t.Run("field with omitempty and omitzero is not required", func(t *testing.T) {
		type S struct {
			Name string `json:"name,omitempty,omitzero"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"name": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.NotContains(t, schema.Required, "name")
	})

	t.Run("field with omitempty and string option is not required", func(t *testing.T) {
		type S struct {
			Name string `json:"name,omitempty,string"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"name": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.NotContains(t, schema.Required, "name")
	})

	t.Run("field named omitempty is required", func(t *testing.T) {
		type S struct {
			OmitEmpty string `json:"omitempty"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"omitempty": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.Contains(t, schema.Required, "omitempty")
	})

	t.Run("json option starting with omitempty is not optional", func(t *testing.T) {
		type S struct {
			Name string `json:"name,omitemptyish"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"name": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.Contains(t, schema.Required, "name")
	})

	t.Run("slice field is nullable", func(t *testing.T) {
		type S struct {
			Items []string `json:"items"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"items": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.True(t, schema.Properties["items"].Value.Type.Includes("null"))
	})

	t.Run("map field is nullable", func(t *testing.T) {
		type S struct {
			Meta map[string]string `json:"meta"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"meta": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.True(t, schema.Properties["meta"].Value.Type.Includes("null"))
	})

	t.Run("string field is not nullable", func(t *testing.T) {
		type S struct {
			Name string `json:"name"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"name": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		assert.False(t, schema.Properties["name"].Value.Type.Includes("null"))
	})

	t.Run("required fields are sorted", func(t *testing.T) {
		type S struct {
			Zebra string `json:"zebra"`
			Apple string `json:"apple"`
			Mango string `json:"mango"`
		}
		schema := &openapi3.Schema{
			Properties: openapi3.Schemas{
				"zebra": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
				"apple": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
				"mango": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
			},
		}
		determineFieldConstraints(reflect.TypeFor[S](), schema)
		require.Len(t, schema.Required, 3)
		assert.Equal(t, []string{"apple", "mango", "zebra"}, schema.Required)
	})
}

func TestParseValidateOneof(t *testing.T) {
	t.Run("string oneof adds enum values", func(t *testing.T) {
		schema := &openapi3.Schema{Type: &openapi3.Types{openapi3.TypeString}}
		parseValidate(reflect.TypeFor[string](), reflect.StructTag(`validate:"oneof=a b c"`), schema)
		assert.Equal(t, []any{"a", "b", "c"}, schema.Enum)
	})

	t.Run("integer oneof adds typed enum values", func(t *testing.T) {
		schema := &openapi3.Schema{Type: &openapi3.Types{openapi3.TypeInteger}}
		parseValidate(reflect.TypeFor[int](), reflect.StructTag(`validate:"oneof=1 2 3"`), schema)
		assert.Equal(t, []any{1, 2, 3}, schema.Enum)
	})

	t.Run("number oneof adds typed enum values", func(t *testing.T) {
		schema := &openapi3.Schema{Type: &openapi3.Types{openapi3.TypeNumber}}
		parseValidate(reflect.TypeFor[float64](), reflect.StructTag(`validate:"oneof=1.5 2.5"`), schema)
		assert.Equal(t, []any{1.5, 2.5}, schema.Enum)
	})

	t.Run("oneof works alongside required", func(t *testing.T) {
		schema := &openapi3.Schema{Type: &openapi3.Types{openapi3.TypeString}}
		parseValidate(reflect.TypeFor[string](), reflect.StructTag(`validate:"required,oneof=foo bar"`), schema)
		assert.Equal(t, []any{"foo", "bar"}, schema.Enum)
	})

	t.Run("no oneof leaves enum nil", func(t *testing.T) {
		schema := &openapi3.Schema{Type: &openapi3.Types{openapi3.TypeString}}
		parseValidate(reflect.TypeFor[string](), reflect.StructTag(`validate:"required"`), schema)
		assert.Nil(t, schema.Enum)
	})
}

func TestParseValidateLimits(t *testing.T) {
	type Item struct {
		Name string `json:"name"`
	}
	type Body struct {
		Text      string              `json:"text" validate:"min=1,max=3"`
		TextGte   string              `json:"textGte" validate:"gte=1,lte=3"`
		Integer   int                 `json:"integer" validate:"gte=1,lte=150"`
		Number    float64             `json:"number" validate:"min=0.5,max=10"`
		Pointer   *int                `json:"pointer" validate:"omitempty,min=5"`
		Wrong     uint8               `json:"wrong" validate:"min=a,max=-b"`
		Bytes     []byte              `json:"bytes" validate:"required,max=3"`
		List      []string            `json:"list" validate:"required,min=1,max=3"`
		Structs   []Item              `json:"structs" validate:"required,min=1,dive"`
		Limits    []uint16            `json:"limits" validate:"required,min=1,max=2"`
		Map       map[string]int      `json:"map" validate:"required,min=1,max=2"`
		Dive      []string            `json:"dive" validate:"required,max=2,dive,min=2,max=5"`
		Colors    []string            `json:"colors" validate:"required,dive,oneof=red blue"`
		Keys      map[string]string   `json:"keys" validate:"required,max=2,dive,keys,max=3,endkeys,max=4"`
		Nested    [][]string          `json:"nested" validate:"required,max=2,dive,max=3,dive,max=4"`
		NestedMap map[string][]string `json:"nestedMap" validate:"required,min=1,dive,min=2,dive,min=3"`
		Lists     [][]string          `json:"lists" validate:"required,min=1,max=2"`
		Maps      []map[string]int    `json:"maps" validate:"required,min=3,max=4"`
		Pointers  []*[]string         `json:"pointers" validate:"required,max=2,dive,max=3,dive,max=4"`
		Infinite  float64             `json:"infinite" validate:"min=1,max=Inf"`
	}

	s := NewServer()
	Post(s, "/", func(c ContextWithBody[Body]) (string, error) { return "", nil })
	schemas := s.OpenAPI.Description().Components.Schemas

	for name, expected := range map[string]string{
		"text":      `{"type":"string","minLength":1,"maxLength":3}`,
		"textGte":   `{"type":"string","minLength":1,"maxLength":3}`,
		"integer":   `{"type":"integer","minimum":1,"maximum":150}`,
		"number":    `{"type":"number","format":"double","minimum":0.5,"maximum":10}`,
		"pointer":   `{"type":"integer","nullable":true,"minimum":5}`,
		"wrong":     `{"type":"integer","minimum":0,"maximum":255}`,
		"bytes":     `{"type":"string","format":"byte"}`,
		"list":      `{"type":"array","minItems":1,"maxItems":3,"items":{"type":"string"}}`,
		"structs":   `{"type":"array","minItems":1,"items":{"$ref":"#/components/schemas/Item"}}`,
		"limits":    `{"type":"array","minItems":1,"maxItems":2,"items":{"type":"integer","minimum":0,"maximum":65535}}`,
		"map":       `{"type":"object","minProperties":1,"maxProperties":2,"additionalProperties":{"type":"integer"}}`,
		"dive":      `{"type":"array","maxItems":2,"items":{"type":"string","minLength":2,"maxLength":5}}`,
		"colors":    `{"type":"array","items":{"type":"string","enum":["red","blue"]}}`,
		"keys":      `{"type":"object","maxProperties":2,"additionalProperties":{"type":"string","maxLength":4}}`,
		"nested":    `{"type":"array","maxItems":2,"items":{"type":"array","maxItems":3,"items":{"type":"string","maxLength":4}}}`,
		"nestedMap": `{"type":"object","minProperties":1,"additionalProperties":{"type":"array","minItems":2,"items":{"type":"string","minLength":3}}}`,
		"lists":     `{"type":"array","minItems":1,"maxItems":2,"items":{"type":"array","items":{"type":"string"}}}`,
		"maps":      `{"type":"array","minItems":3,"maxItems":4,"items":{"type":"object","additionalProperties":{"type":"integer"}}}`,
		"pointers":  `{"type":"array","maxItems":2,"items":{"type":"array","nullable":true,"maxItems":3,"items":{"type":"string","maxLength":4}}}`,
		"infinite":  `{"type":"number","format":"double","minimum":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			actual, err := json.Marshal(schemas["Body"].Value.Properties[name])
			require.NoError(t, err)
			assert.JSONEq(t, expected, string(actual))
		})
	}

	t.Run("rules of a list do not change the schema of its structs", func(t *testing.T) {
		actual, err := json.Marshal(schemas["Item"])
		require.NoError(t, err)
		assert.JSONEq(t, `{"type":"object","required":["name"],"properties":{"name":{"type":"string"}}}`, string(actual))
	})
}

func TestParseValidateAcceptsWhatTheValidatorAccepts(t *testing.T) {
	type Body struct {
		Text         string         `json:"text,omitempty" validate:"omitempty,min=2,max=3"`
		Integer      int            `json:"integer,omitempty" validate:"omitempty,gte=5,lte=9"`
		Number       float64        `json:"number,omitempty" validate:"omitempty,min=0.5"`
		Negative     int            `json:"negative,omitempty" validate:"omitempty,min=-9,max=-5"`
		Pointer      *int           `json:"pointer,omitempty" validate:"omitempty,min=5"`
		MinFirst     string         `json:"minFirst,omitempty" validate:"min=2,omitempty"`
		Items        []string       `json:"items,omitempty" validate:"max=2,dive,omitempty,min=2"`
		ItemPointers []*int         `json:"itemPointers,omitempty" validate:"max=2,dive,omitempty,min=5"`
		List         []string       `json:"list,omitempty" validate:"min=1"`
		ListGte      []string       `json:"listGte,omitempty" validate:"gte=2,dive,omitempty,min=2"`
		ListZero     []string       `json:"listZero,omitempty" validate:"min=0,max=2"`
		ListOmit     []string       `json:"listOmit,omitempty" validate:"omitempty,min=1"`
		ListOmitNil  []string       `json:"listOmitNil,omitempty" validate:"omitnil,min=1"`
		ListDive     []string       `json:"listDive,omitempty" validate:"dive,min=1"`
		Map          map[string]int `json:"map,omitempty" validate:"min=1"`
	}

	s := NewServer()
	Post(s, "/", func(c ContextWithBody[Body]) (string, error) {
		_, err := c.Body()
		return "", err
	})
	properties := s.OpenAPI.Description().Components.Schemas["Body"].Value.Properties

	for _, tc := range []struct {
		name     string
		schema   string
		accepted []string
		rejected []string
	}{
		{"text", `{"type":"string","maxLength":3}`, []string{`""`, `"ab"`}, []string{`"abcd"`}},
		{"integer", `{"type":"integer","maximum":9}`, []string{`0`, `5`}, []string{`10`}},
		{"number", `{"type":"number","format":"double"}`, []string{`0`, `0.5`}, nil},
		{"negative", `{"type":"integer","minimum":-9}`, []string{`0`, `-5`}, []string{`-10`}},
		{"pointer", `{"type":"integer","nullable":true,"minimum":5}`, []string{`null`, `5`}, []string{`0`}},
		{"minFirst", `{"type":"string","minLength":2}`, []string{`"ab"`}, []string{`""`}},
		{"items", `{"type":["array","null"],"maxItems":2,"items":{"type":"string"}}`, []string{`null`, `[""]`}, []string{`["","",""]`}},
		{"itemPointers", `{"type":["array","null"],"maxItems":2,"items":{"type":"integer","nullable":true,"minimum":5}}`, []string{`[null]`, `[5]`}, []string{`[0]`}},
		{"list", `{"type":"array","minItems":1,"items":{"type":"string"}}`, []string{`[""]`}, []string{`null`, `[]`}},
		{"listGte", `{"type":"array","minItems":2,"items":{"type":"string"}}`, []string{`["",""]`}, []string{`null`, `[""]`}},
		{"listZero", `{"type":["array","null"],"maxItems":2,"items":{"type":"string"}}`, []string{`null`, `[]`}, []string{`["","",""]`}},
		{"listOmit", `{"type":["array","null"],"minItems":1,"items":{"type":"string"}}`, []string{`null`, `[""]`}, []string{`[]`}},
		{"listOmitNil", `{"type":["array","null"],"minItems":1,"items":{"type":"string"}}`, []string{`null`, `[""]`}, []string{`[]`}},
		{"listDive", `{"type":["array","null"],"items":{"type":"string","minLength":1}}`, []string{`null`, `[]`}, []string{`[""]`}},
		{"map", `{"type":"object","minProperties":1,"additionalProperties":{"type":"integer"}}`, []string{`{"a":0}`}, []string{`null`, `{}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := properties[tc.name].Value
			actual, err := json.Marshal(schema)
			require.NoError(t, err)
			assert.JSONEq(t, tc.schema, string(actual))

			field, ok := reflect.TypeFor[Body]().FieldByNameFunc(func(name string) bool { return strings.EqualFold(name, tc.name) })
			require.True(t, ok)
			check := func(value string) (validatorErr, schemaErr error) {
				body := reflect.New(field.Type)
				require.NoError(t, json.Unmarshal([]byte(value), body.Interface()))
				var data any
				require.NoError(t, json.Unmarshal([]byte(value), &data))
				return v.Var(body.Elem().Interface(), field.Tag.Get("validate")), schema.VisitJSON(data)
			}
			for _, value := range tc.accepted {
				validatorErr, schemaErr := check(value)
				require.NoError(t, validatorErr, value)
				require.NoError(t, schemaErr, value)
			}
			for _, value := range tc.rejected {
				validatorErr, schemaErr := check(value)
				require.Error(t, validatorErr, value)
				require.Error(t, schemaErr, value)
			}
		})
	}
}

func TestParseValidateKeepsCustomizedItems(t *testing.T) {
	type Color string
	type Bag struct {
		Size int `json:"size"`
	}
	type Body struct {
		Min   []Color `json:"min" validate:"required,min=1"`
		Dive  []Color `json:"dive" validate:"required,min=1,dive,min=2"`
		Oneof []Color `json:"oneof" validate:"required,dive,oneof=a b"`
		Bags  []Bag   `json:"bags" validate:"required,min=2"`
	}

	s := NewServer(WithEngineOptions(WithOpenAPIGeneratorSchemaCustomizer(
		func(_ string, t reflect.Type, _ reflect.StructTag, schema *openapi3.Schema) error {
			switch t {
			case reflect.TypeFor[Color]():
				schema.MinLength = 3
				schema.Enum = []any{"red", "blue"}
			case reflect.TypeFor[Bag]():
				schema.MinProps = 1
			}
			return nil
		},
	)))
	Post(s, "/", func(c ContextWithBody[Body]) (string, error) { return "", nil })
	schemas := s.OpenAPI.Description().Components.Schemas

	body := schemas["Body"].Value.Properties
	for _, name := range []string{"min", "dive", "oneof"} {
		items := body[name].Value.Items.Value
		assert.Equal(t, uint64(3), items.MinLength, name)
		assert.Equal(t, []any{"red", "blue"}, items.Enum, name)
	}
	assert.Equal(t, uint64(1), body["min"].Value.MinItems)
	assert.Equal(t, uint64(2), body["bags"].Value.MinItems)
	assert.Equal(t, uint64(1), schemas["Bag"].Value.MinProps)
}
