package fuego

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3gen"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thejerf/slogassert"
)

type MyStruct struct {
	A    float64        `json:"asking_price" example:"5.99"`
	B    string         `json:"b" validate:"required"`
	C    int            `json:"c" example:"8" validate:"min=3,max=10,required" description:"my description"`
	D    bool           `json:"d" example:"true"`
	F    uint64         `json:"f" example:"10"`
	G    int64          `json:"g,omitempty" example:"-10"`
	More map[string]any `json:"more,omitempty"`
}

type MyStructWithNested struct {
	E                            string     `json:"e" example:"E"`
	F                            int        `json:"f,omitempty"`
	G                            bool       `json:"g"`
	Nested                       MyStruct   `json:"nested" description:"my struct"`
	NestedArray                  []MyStruct `json:"nestedArray,omitempty" description:"my struct"`
	OmitEmptyButValidateRequired string     `json:"omitEmptyButValidateRequired,omitempty" validate:"required"`
}

type MyStructWithEmbedded struct {
	MyStruct
}

type MyStructWithOmitZero struct {
	Origin                    MyStruct `json:"origin,omitzero" description:"omitzero omits structs, omitempty does not"`
	OriginButValidateRequired MyStruct `json:"originButValidateRequired,omitzero" validate:"required"`
	OmitEmpty                 string   `json:"omitEmpty,omitempty"`
	NoOption                  string   `json:"noOption"`
}

type MyOutputStruct struct {
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
}

type InvalidExample struct {
	XMLName xml.Name `xml:"TestStruct"`
	MyInt   int      `json:"e" example:"isString" validate:"min=isString,max=isString" `
}

type testCaseForTagType[V any] struct {
	name        string
	description string
	inputType   V

	expectedTagValue     string
	expectedTagValueType *openapi3.Types
}

func Test_tagFromType(t *testing.T) {
	s := NewServer()
	type DeeplyNested *[]MyStruct
	type MoreDeeplyNested *[]DeeplyNested

	tcs := []testCaseForTagType[any]{
		{
			name:        "unknown_interface",
			description: "behind any interface",
			inputType:   *new(any),

			expectedTagValue: "unknown-interface",
		},
		{
			name:        "simple_struct",
			description: "basic struct",
			inputType:   MyStruct{},

			expectedTagValue:     "MyStruct",
			expectedTagValueType: &openapi3.Types{"object"},
		},
		{
			name:        "nested struct",
			description: "",
			inputType:   MyStructWithNested{},

			expectedTagValue:     "MyStructWithNested",
			expectedTagValueType: &openapi3.Types{"object"},
		},
		{
			name:        "is_pointer",
			description: "",
			inputType:   &MyStruct{},

			expectedTagValue:     "MyStruct",
			expectedTagValueType: &openapi3.Types{"object"},
		},
		{
			name:        "is_array",
			description: "",
			inputType:   []MyStruct{},

			expectedTagValue:     "MyStruct",
			expectedTagValueType: &openapi3.Types{"array"},
		},
		{
			name:        "is_reference_to_array",
			description: "",
			inputType:   &[]MyStruct{},

			expectedTagValue:     "MyStruct",
			expectedTagValueType: &openapi3.Types{"array"},
		},
		{
			name:        "is_deeply_nested",
			description: "behind 4 pointers",
			inputType:   new(DeeplyNested),

			expectedTagValue:     "MyStruct",
			expectedTagValueType: &openapi3.Types{"array"},
		},
		{
			name:        "5_pointers",
			description: "behind 5 pointers",
			inputType:   *new(MoreDeeplyNested),

			expectedTagValue:     "MyStruct",
			expectedTagValueType: &openapi3.Types{"array"},
		},
		{
			name:        "6_pointers",
			description: "behind 6 pointers",
			inputType:   new(MoreDeeplyNested),

			expectedTagValue:     "default",
			expectedTagValueType: &openapi3.Types{"array"},
		},
		{
			name:        "7_pointers",
			description: "behind 7 pointers",
			inputType:   []*MoreDeeplyNested{},

			expectedTagValue: "default",
		},
		{
			name:        "detecting_string",
			description: "",
			inputType:   "string",

			expectedTagValue:     "string",
			expectedTagValueType: &openapi3.Types{"string"},
		},
		{
			name:        "new_string",
			description: "",
			inputType:   new(string),

			expectedTagValue:     "string",
			expectedTagValueType: &openapi3.Types{"string"},
		},
		{
			name:        "string_array",
			description: "",
			inputType:   []string{},

			expectedTagValue:     "string",
			expectedTagValueType: &openapi3.Types{"array"},
		},
		{
			name:        "pointer_string_array",
			description: "",
			inputType:   &[]string{},

			expectedTagValue:     "string",
			expectedTagValueType: &openapi3.Types{"array"},
		},
		{
			name:        "DataOrTemplate",
			description: "",
			inputType:   DataOrTemplate[MyStruct]{},

			expectedTagValue:     "MyStruct",
			expectedTagValueType: &openapi3.Types{"object"},
		},
		{
			name:        "ptr to DataOrTemplate",
			description: "",
			inputType:   &DataOrTemplate[MyStruct]{},

			expectedTagValue:     "MyStruct",
			expectedTagValueType: &openapi3.Types{"object"},
		},
		{
			name:        "DataOrTemplate of an array",
			description: "",
			inputType:   DataOrTemplate[[]MyStruct]{},

			expectedTagValue:     "MyStruct",
			expectedTagValueType: &openapi3.Types{"array"},
		},
		{
			name:        "ptr to DataOrTemplate of an array of ptr",
			description: "",
			inputType:   &DataOrTemplate[[]*MyStruct]{},

			expectedTagValue:     "MyStruct",
			expectedTagValueType: &openapi3.Types{"array"},
		},
		{
			name:        "ptr to DataOrTemplate of a ptr to an array",
			description: "",
			inputType:   &DataOrTemplate[*[]MyStruct]{},

			expectedTagValue:     "MyStruct",
			expectedTagValueType: &openapi3.Types{"array"},
		},
		{
			name:        "ptr to DataOrTemplate of a ptr to an array of ptr",
			description: "",
			inputType:   &DataOrTemplate[*[]*MyStruct]{},

			expectedTagValue:     "default",
			expectedTagValueType: &openapi3.Types{"array"},
		},
	}

	for _, tc := range tcs {
		t.Run(tc.name, func(t *testing.T) {
			tag := SchemaTagFromType(s.OpenAPI, tc.inputType)
			require.Equal(t, tc.expectedTagValue, tag.Name, tc.description)
			if tc.expectedTagValueType != nil {
				require.NotNil(t, tag.Value)
				require.Equal(t, tc.expectedTagValueType, tag.Value.Type, tc.description)
			}
		})
	}

	t.Run("struct with embedded struct with tags", func(t *testing.T) {
		s := NewServer()
		tag := SchemaTagFromType(s.OpenAPI, MyStructWithEmbedded{})
		t.Run("a", func(t *testing.T) {
			a := tag.Value.Properties["asking_price"]
			require.NotNil(t, a)
			require.NotNil(t, a.Value)
			assert.InDelta(t, 5.99, a.Value.Example, 0)
		})
		t.Run("c", func(t *testing.T) {
			c := tag.Value.Properties["c"]
			require.NotNil(t, c)
			require.NotNil(t, c.Value)
			assert.Equal(t, "my description", c.Value.Description)
			assert.Equal(t, 8, c.Value.Example)
			assert.InDelta(t, float64(3), *c.Value.Min, 0)
			assert.InDelta(t, float64(10), *c.Value.Max, 0)
		})
		t.Run("d, boolean example", func(t *testing.T) {
			d := tag.Value.Properties["d"]
			require.NotNil(t, d)
			require.NotNil(t, d.Value)
			assert.Equal(t, true, d.Value.Example)
		})
		t.Run("f", func(t *testing.T) {
			f := tag.Value.Properties["f"]
			require.NotNil(t, f)
			require.NotNil(t, f.Value)
			assert.Equal(t, 10, f.Value.Example)
		})
		t.Run("g", func(t *testing.T) {
			g := tag.Value.Properties["g"]
			require.NotNil(t, g)
			require.NotNil(t, g.Value)
			assert.Equal(t, -10, g.Value.Example)
		})
	})

	t.Run("struct with nested tags", func(t *testing.T) {
		s := NewServer()
		tag := SchemaTagFromType(s.OpenAPI, MyStructWithNested{})
		nestedProperty := tag.Value.Properties["nested"]
		require.NotNil(t, nestedProperty)
		// Nested struct should be a $ref to a component schema
		assert.Equal(t, "#/components/schemas/MyStruct", nestedProperty.Ref)
		// Look up the nested schema from components
		nestedSchema, ok := s.OpenAPI.Description().Components.Schemas["MyStruct"]
		require.True(t, ok)
		require.NotNil(t, nestedSchema)
		require.NotNil(t, nestedSchema.Value)
		c := nestedSchema.Value.Properties["c"]
		require.NotNil(t, c)
		require.NotNil(t, c.Value)
		assert.Equal(t, "my description", c.Value.Description)
		assert.Equal(t, 8, c.Value.Example)
		assert.InDelta(t, float64(3), *c.Value.Min, 0)
		assert.InDelta(t, float64(10), *c.Value.Max, 0)
	})

	t.Run("required properties are reflected", func(t *testing.T) {
		s := NewServer()

		tag := SchemaTagFromType(s.OpenAPI, MyStruct{})

		assert.Equal(t, []string{"asking_price", "b", "c", "d", "f"}, tag.Value.Required)
	})

	t.Run("omitempty values are not required", func(t *testing.T) {
		s := NewServer()

		tag := SchemaTagFromType(s.OpenAPI, MyStructWithNested{})
		assert.NotContains(t, tag.Value.Required, "f")
		assert.NotContains(t, tag.Value.Required, "nestedArray")
		assert.Contains(t, tag.Value.Required, "e")
		assert.Contains(t, tag.Value.Required, "nested")
		assert.Contains(t, tag.Value.Required, "omitEmptyButValidateRequired")
	})

	t.Run("omitzero values are not required", func(t *testing.T) {
		s := NewServer()

		tag := SchemaTagFromType(s.OpenAPI, MyStructWithOmitZero{})
		assert.NotContains(t, tag.Value.Required, "origin")
		assert.Contains(t, tag.Value.Required, "originButValidateRequired")
		assert.NotContains(t, tag.Value.Required, "omitEmpty")
		assert.Contains(t, tag.Value.Required, "noOption")
	})

	t.Run("ensure warnings", func(t *testing.T) {
		handler := slogassert.New(t, slog.LevelWarn, nil)
		s := NewServer(
			WithLogHandler(handler),
		)

		SchemaTagFromType(s.OpenAPI, InvalidExample{})
		handler.AssertMessage("Example might be incorrect (should be integer)")
		handler.AssertMessage("Max might be incorrect (should be integer)")
		handler.AssertMessage("Min might be incorrect (should be integer)")
	})
}

func TestServer_generateOpenAPI(t *testing.T) {
	s := NewServer()
	Get(s, "/", func(ContextNoBody) (MyStruct, error) {
		return MyStruct{}, nil
	})
	Post(s, "/post", func(ContextWithBody[MyStruct]) ([]MyStruct, error) {
		return nil, nil
	})
	Get(s, "/post/{id}", func(ContextNoBody) (MyOutputStruct, error) {
		return MyOutputStruct{}, nil
	})
	Post(s, "/multidimensional/post", func(ContextWithBody[MyStruct]) ([][]MyStruct, error) {
		return nil, nil
	})
	document := s.OutputOpenAPISpec()
	require.NotNil(t, document)
	require.NotNil(t, document.Paths.Find("/"))
	require.Nil(t, document.Paths.Find("/unknown"))
	require.NotNil(t, document.Paths.Find("/post"))
	require.Equal(t, &openapi3.Types{"array"}, document.Paths.Find("/post").Post.Responses.Value("200").Value.Content["application/json"].Schema.Value.Type)
	require.Equal(t, "#/components/schemas/MyStruct", document.Paths.Find("/post").Post.Responses.Value("200").Value.Content["application/json"].Schema.Value.Items.Ref)
	require.Equal(t, &openapi3.Types{"array"}, document.Paths.Find("/multidimensional/post").Post.Responses.Value("200").Value.Content["application/json"].Schema.Value.Type)
	require.Equal(t, &openapi3.Types{"array"}, document.Paths.Find("/multidimensional/post").Post.Responses.Value("200").Value.Content["application/json"].Schema.Value.Items.Value.Type)
	require.Equal(t, "#/components/schemas/MyStruct", document.Paths.Find("/multidimensional/post").Post.Responses.Value("200").Value.Content["application/json"].Schema.Value.Items.Value.Items.Ref)
	require.NotNil(t, document.Paths.Find("/post/{id}").Get.Responses.Value("200"))
	require.NotNil(t, document.Paths.Find("/post/{id}").Get.Responses.Value("200").Value.Content["application/json"])
	require.Nil(t, document.Paths.Find("/post/{id}").Get.Responses.Value("200").Value.Content["application/json"].Schema.Value.Properties["unknown"])
	require.Equal(t, &openapi3.Types{"integer"}, document.Paths.Find("/post/{id}").Get.Responses.Value("200").Value.Content["application/json"].Schema.Value.Properties["quantity"].Value.Type)

	t.Run("openapi doc is available through a route", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/swagger/openapi.json", nil)
		s.Mux.ServeHTTP(w, r)

		require.Equal(t, 200, w.Code)
	})
}

func TestServer_OutputOpenApiSpec(t *testing.T) {
	docPath := "doc/openapi.json"
	t.Run("base", func(t *testing.T) {
		s := NewServer(
			WithEngineOptions(
				WithOpenAPIConfig(
					OpenAPIConfig{
						JSONFilePath: docPath,
					},
				),
			),
		)
		Get(s, "/", func(ContextNoBody) (MyStruct, error) {
			return MyStruct{}, nil
		})

		document := s.OutputOpenAPISpec()
		require.NotNil(t, document)

		file, err := os.Open(docPath)
		require.NoError(t, err)
		require.NotNil(t, file)
		defer os.Remove(file.Name())
		require.Equal(t, 1, lineCounter(t, file))
	})
	t.Run("do not print file", func(t *testing.T) {
		s := NewServer(
			WithEngineOptions(
				WithOpenAPIConfig(OpenAPIConfig{
					JSONFilePath:     docPath,
					DisableLocalSave: true,
				}),
			),
		)
		Get(s, "/", func(ContextNoBody) (MyStruct, error) {
			return MyStruct{}, nil
		})

		document := s.OutputOpenAPISpec()
		require.NotNil(t, document)

		file, err := os.Open(docPath)
		require.Error(t, err)
		require.Nil(t, file)
	})
	t.Run("swagger disabled", func(t *testing.T) {
		s := NewServer(
			WithEngineOptions(
				WithOpenAPIConfig(
					OpenAPIConfig{
						JSONFilePath:     docPath,
						DisableLocalSave: true,
						Disabled:         true,
					},
				),
			),
		)
		Get(s, "/", func(ContextNoBody) (MyStruct, error) {
			return MyStruct{}, nil
		})

		document := s.OutputOpenAPISpec()
		require.Len(t, document.Paths.Map(), 1)
		require.NotNil(t, document)

		file, err := os.Open(docPath)
		require.Error(t, err)
		require.Nil(t, file)
	})
	t.Run("pretty format json file", func(t *testing.T) {
		s := NewServer(
			WithEngineOptions(
				WithOpenAPIConfig(
					OpenAPIConfig{
						JSONFilePath:     docPath,
						PrettyFormatJSON: true,
					},
				),
			),
		)
		Get(s, "/", func(ContextNoBody) (MyStruct, error) {
			return MyStruct{}, nil
		})

		document := s.OutputOpenAPISpec()
		require.NotNil(t, document)

		file, err := os.Open(docPath)
		require.NoError(t, err)
		require.NotNil(t, file)
		defer os.Remove(file.Name())
		require.Greater(t, lineCounter(t, file), 1)
	})
}

func lineCounter(t *testing.T, r io.Reader) int {
	buf := make([]byte, 32*1024)
	count := 1
	lineSep := []byte{'\n'}

	c, err := r.Read(buf)
	require.NoError(t, err)
	count += bytes.Count(buf[:c], lineSep)
	return count
}

func BenchmarkRoutesRegistration(b *testing.B) {
	for b.Loop() {
		s := NewServer(
			WithoutLogger(),
		)
		Get(s, "/", func(ContextNoBody) (MyStruct, error) {
			return MyStruct{}, nil
		})
		for j := range 100 {
			Post(s, fmt.Sprintf("/post/%d", j), func(ContextWithBody[MyStruct]) ([]MyStruct, error) {
				return nil, nil
			})
		}
		for j := range 100 {
			Get(s, fmt.Sprintf("/post/{id}/%d", j), func(ContextNoBody) (MyStruct, error) {
				return MyStruct{}, nil
			})
		}
	}
}

func BenchmarkServer_generateOpenAPI(b *testing.B) {
	for b.Loop() {
		s := NewServer(
			WithoutLogger(),
		)
		Get(s, "/", func(ContextNoBody) (MyStruct, error) {
			return MyStruct{}, nil
		})
		for j := range 100 {
			Post(s, fmt.Sprintf("/post/%d", j), func(ContextWithBody[MyStruct]) ([]MyStruct, error) {
				return nil, nil
			})
		}
		for j := range 100 {
			Get(s, fmt.Sprintf("/post/{id}/%d", j), func(ContextNoBody) (MyStruct, error) {
				return MyStruct{}, nil
			})
		}

		s.OutputOpenAPISpec()
	}
}

func TestValidateSpecURL(t *testing.T) {
	require.True(t, validateSpecURL("/path/to/jsonSpec.json"))
	require.True(t, validateSpecURL("/spec.json"))
	require.True(t, validateSpecURL("/path_/jsonSpec.json"))
	require.True(t, validateSpecURL("/openapi.yaml"))
	require.True(t, validateSpecURL("/_specs.json"))
	require.True(t, validateSpecURL("/SPECS123"))
	require.True(t, validateSpecURL("/openapi/specs/in/a/nested/dir"))
	require.True(t, validateSpecURL("/_"))
	require.True(t, validateSpecURL("/-.json"))

	require.False(t, validateSpecURL("path/to/jsonSpec.json"))
	require.False(t, validateSpecURL("/späcs"))
	require.False(t, validateSpecURL("/$pecs"))
	require.False(t, validateSpecURL("/"))
	require.False(t, validateSpecURL(""))
	require.False(t, validateSpecURL("a"))
}

func TestValidateSwaggerUrl(t *testing.T) {
	require.True(t, validateSwaggerURL("/path/to/jsonSpec"))
	require.True(t, validateSwaggerURL("/swagger"))
	require.True(t, validateSwaggerURL("/Super-useful_swagger-2000"))
	require.True(t, validateSwaggerURL("/Super-useful_swagger-"))
	require.True(t, validateSwaggerURL("/Super-useful_swagger__"))
	require.True(t, validateSwaggerURL("/Super-useful_swaggeR"))
	require.False(t, validateSwaggerURL("/spec.json"))
	require.False(t, validateSwaggerURL("/path_/swagger.json"))
	require.False(t, validateSwaggerURL("path/to/jsonSpec."))
	require.False(t, validateSwaggerURL("path/to/jsonSpec%"))
}

func TestLocalSave(t *testing.T) {
	s := NewServer()
	t.Run("with valid path", func(t *testing.T) {
		err := s.saveOpenAPIToFile("/tmp/jsonSpec.json", []byte("test"))
		require.NoError(t, err)

		// cleanup
		os.Remove("/tmp/jsonSpec.json")
	})

	t.Run("with invalid path", func(t *testing.T) {
		err := s.saveOpenAPIToFile("///jsonSpec.json", []byte("test"))
		require.Error(t, err)
	})
}

func TestAutoGroupTags(t *testing.T) {
	s := NewServer(
		WithEngineOptions(
			WithOpenAPIConfig(OpenAPIConfig{
				DisableLocalSave: true,
				Disabled:         true,
			}),
		),
	)
	Get(s, "/a", func(ContextNoBody) (MyStruct, error) {
		return MyStruct{}, nil
	})

	group := Group(s, "/group")
	Get(group, "/b", func(ContextNoBody) (MyStruct, error) {
		return MyStruct{}, nil
	})

	subGroup := Group(group, "/subgroup")
	Get(subGroup, "/c", func(ContextNoBody) (MyStruct, error) {
		return MyStruct{}, nil
	})

	otherGroup := Group(s, "/other")
	Get(otherGroup, "/d", func(ContextNoBody) (MyStruct, error) {
		return MyStruct{}, nil
	})

	document := s.OutputOpenAPISpec()
	require.NotNil(t, document)
	require.Nil(t, document.Paths.Find("/a").Get.Tags)
	require.Equal(t, []string{"group"}, document.Paths.Find("/group/b").Get.Tags)
	require.Equal(t, []string{"group", "subgroup"}, document.Paths.Find("/group/subgroup/c").Get.Tags)
	require.Equal(t, []string{"other"}, document.Paths.Find("/other/d").Get.Tags)
}

func TestValidationTags(t *testing.T) {
	type MyType struct {
		Name string `json:"name" validate:"required,min=3,max=10" description:"Name of the user" example:"John"`
		Age  int    `json:"age" validate:"min=18,max=100" description:"Age of the user" example:"25"`
	}

	s := NewServer()
	Get(s, "/data", func(ContextNoBody) (MyType, error) {
		return MyType{}, nil
	})

	document := s.OutputOpenAPISpec()
	require.NotNil(t, document)
	require.NotNil(t, document.Paths.Find("/data").Get.Responses.Value("200").Value.Content["application/json"].Schema.Value.Properties["name"].Value.Description)
	require.Equal(t, "Name of the user", document.Paths.Find("/data").Get.Responses.Value("200").Value.Content["application/json"].Schema.Value.Properties["name"].Value.Description)

	myTypeValue := document.Components.Schemas["MyType"].Value
	t.Logf("myType: %+v", myTypeValue)
	t.Logf("name: %+v", myTypeValue.Properties["name"])
	t.Logf("age: %+v", myTypeValue.Properties["age"])

	require.NotNil(t, myTypeValue.Properties["name"].Value.Description)
	require.Equal(t, "John", myTypeValue.Properties["name"].Value.Example)
	require.Equal(t, "Name of the user", myTypeValue.Properties["name"].Value.Description)
	var expected *float64
	require.Equal(t, expected, myTypeValue.Properties["name"].Value.Min)
	require.Equal(t, uint64(3), myTypeValue.Properties["name"].Value.MinLength)
	require.Equal(t, uint64(10), *myTypeValue.Properties["name"].Value.MaxLength)
	require.InDelta(t, float64(18.0), *myTypeValue.Properties["age"].Value.Min, 0)
	require.InDelta(t, float64(100), *myTypeValue.Properties["age"].Value.Max, 0)
}

func TestEmbeddedStructHandling(t *testing.T) {
	s := NewServer()

	// Define a struct with an embedded struct
	type InnerStruct struct {
		FieldA string `json:"field_a" example:"Value A" description:"A field in the inner struct"`
	}

	type OuterStruct struct {
		InnerStruct
		FieldB int `json:"field_b" example:"100" description:"B field in the outer struct"`
	}

	// Register a route that returns OuterStruct
	Get(s, "/embedded", func(ContextNoBody) (OuterStruct, error) {
		return OuterStruct{}, nil
	})

	// Generate OpenAPI spec
	document := s.OutputOpenAPISpec()
	require.NotNil(t, document)

	// Ensure that both the embedded and non-embedded fields are present in the schema
	outerSchema := document.Components.Schemas["OuterStruct"].Value
	require.NotNil(t, outerSchema)

	// Check if embedded struct fields are included
	require.NotNil(t, outerSchema.Properties["field_a"])
	assert.Equal(t, &openapi3.Types{"string"}, outerSchema.Properties["field_a"].Value.Type)
	assert.Equal(t, "Value A", outerSchema.Properties["field_a"].Value.Example)
	assert.Equal(t, "A field in the inner struct", outerSchema.Properties["field_a"].Value.Description)

	// Check if non-embedded struct fields are included
	require.NotNil(t, outerSchema.Properties["field_b"])
	assert.Equal(t, &openapi3.Types{"integer"}, outerSchema.Properties["field_b"].Value.Type)
	assert.Equal(t, 100, outerSchema.Properties["field_b"].Value.Example)
	assert.Equal(t, "B field in the outer struct", outerSchema.Properties["field_b"].Value.Description)

	// Both fields should be required (no omitempty tag)
	assert.Contains(t, outerSchema.Required, "field_a", "embedded struct fields without omitempty should be required")
	assert.Contains(t, outerSchema.Required, "field_b", "outer struct fields without omitempty should be required")
}

func TestDeclareCustom200Response(t *testing.T) {
	// A custom option to add a custom response to the OpenAPI spec.
	// The route returns a PNG image.
	optionReturnsPNG := func(br *BaseRoute) {
		response := openapi3.NewResponse()
		response.WithDescription("Generated image")
		response.WithContent(openapi3.NewContentWithSchema(nil, []string{"image/png"}))
		br.Operation.AddResponse(200, response)
	}

	s := NewServer()

	GetStd(s, "/image", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("PNG image"))
	}, optionReturnsPNG)

	openAPIResponse := s.OpenAPI.Description().Paths.Find("/image").Get.Responses.Value("200")
	require.Nil(t, openAPIResponse.Value.Content.Get("application/json"))
	require.NotNil(t, openAPIResponse.Value.Content.Get("image/png"))
	require.Equal(t, "Generated image", *openAPIResponse.Value.Description)
}

func TestPrivateFieldInStruct(t *testing.T) {
	type User struct {
		ID       int    `json:"id"`
		Name     string `json:"name" validate:"required,min=1,max=100" example:"Napoleon"`
		password string // example of private field
	}

	handler := slogassert.New(t, slog.LevelWarn, nil)

	s := NewServer(WithLogHandler(handler))
	Post(s, "/user", func(c ContextWithBody[User]) (User, error) { return c.Body() })

	handler.AssertEmpty() // No warning "Property not found in schema" for the 'password' field
}

type ComponentEnvelope[T any] struct {
	Value T `json:"value"`
}

type ComponentEnvelopeResponse struct {
	Envelope ComponentEnvelope[string] `json:"envelope"`
}

func TestOpenAPIGeneratorOptionsCanCustomizeComponentSchemas(t *testing.T) {
	typeNameGenerator := func(t reflect.Type) string {
		return transformTypeName(t.Name())
	}

	s := NewServer(WithEngineOptions(WithOpenAPIGeneratorSchemaCustomizer(nil,
		openapi3gen.CreateTypeNameGenerator(typeNameGenerator),
		openapi3gen.CreateComponentSchemas(openapi3gen.ExportComponentSchemasOptions{
			ExportComponentSchemas: true,
			ExportGenerics:         true,
		}),
	)))
	Get(s, "/envelope", func(ContextNoBody) (ComponentEnvelopeResponse, error) {
		return ComponentEnvelopeResponse{}, nil
	})

	document := s.OutputOpenAPISpec()
	require.NotNil(t, document)

	responseSchema := document.Components.Schemas["ComponentEnvelopeResponse"].Value
	require.NotNil(t, responseSchema)
	envelopeSchema := responseSchema.Properties["envelope"]
	require.NotNil(t, envelopeSchema)
	assert.Equal(t, "#/components/schemas/ComponentEnvelope_string", envelopeSchema.Ref)
	assert.Contains(t, document.Components.Schemas, "ComponentEnvelope_string")
}

func TestSetGeneratorSchemaCustomizer(t *testing.T) {
	// A custom function that looks for a custom tag and updates the description
	customTagParser := func(name string, t reflect.Type, tag reflect.StructTag, schema *openapi3.Schema) error {
		myTag, ok := tag.Lookup("my-tag")
		if !ok {
			return nil
		}

		if t.Kind() == reflect.Slice || t.Kind() == reflect.Struct {
			return nil
		}

		schema.Description = fmt.Sprintf("Custom tag for %s with tag value: %s", name, myTag)
		return nil
	}

	type Page struct {
		NumberWords int32 `json:"num_words" my-tag:"The number of words on my page" description:"This should be overwritten"`
	}
	type Cover struct {
		Hardback bool `json:"hardback"`
	}
	type Empty struct {
		Raw []byte `json:"-"`
	}
	type Book struct {
		Pages []Page `json:"pages" my-tag:"This should not appear in spec"`
		Cover Cover  `json:"cover"`
		Empty Empty  `json:"empty"`
	}

	s := NewServer(WithEngineOptions(WithOpenAPIGeneratorSchemaCustomizer(customTagParser)))
	Get(s, "/book", func(ContextNoBody) (Book, error) {
		return Book{}, nil
	})

	// Get openapi spec
	openApiSpec := s.OutputOpenAPISpec()
	require.NotNil(t, openApiSpec)
	bookValue := openApiSpec.Components.Schemas["Book"].Value

	// Make sure cover is a reference
	require.NotEmpty(t, bookValue.Properties["cover"])
	require.Equal(t, "#/components/schemas/Cover", bookValue.Properties["cover"].Ref)

	require.NotEmpty(t, bookValue.Properties["empty"])
	require.Empty(t, bookValue.Properties["empty"].Ref)

	// Make sure that the pages description is not set because it is a slice
	pagesValue := bookValue.Properties["pages"].Value
	s.OpenAPI.resolveSchemaRefs()
	require.Empty(t, pagesValue.Description)

	// Page should be a separate component schema referenced via $ref
	pageSchemaRef, ok := openApiSpec.Components.Schemas["Page"]
	require.True(t, ok, "Page should be a separate component schema")
	require.NotNil(t, pageSchemaRef.Value)

	pageValue := pageSchemaRef.Value
	// Now the num_words should have the custom tag
	num_wordsValue := pageValue.Properties["num_words"].Value
	require.NotEmpty(t, num_wordsValue.Description)
	require.Equal(t,
		"Custom tag for num_words with tag value: The number of words on my page",
		num_wordsValue.Description,
	)
}

func Test_transformTypeName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "simple generic type",
			input:    "Response[model.User]",
			expected: "Response_model.User",
		},
		{
			name:     "no generic brackets",
			input:    "PlainType",
			expected: "PlainType",
		},
		{
			name:     "generic with package path",
			input:    "Response[github.com/org/repo/model.User]",
			expected: "Response_model.User",
		},
		{
			name:     "slice type parameter",
			input:    "Response[[]model.QuotaData]",
			expected: "Response_Array-model.QuotaData",
		},
		{
			name:     "slice type parameter with package path",
			input:    "Response[[]github.com/org/repo/model.QuotaData]",
			expected: "Response_Array-model.QuotaData",
		},
		{
			name:     "pointer type parameter",
			input:    "Response[*model.User]",
			expected: "Response_model.User",
		},
		{
			name:     "pointer type parameter with package path",
			input:    "Response[*github.com/org/repo/model.User]",
			expected: "Response_model.User",
		},
		{
			name:     "map type parameter",
			input:    "Response[map[string]model.User]",
			expected: "Response_map-string-model.User",
		},
		{
			name:     "map type parameter with package path",
			input:    "Response[map[string]github.com/org/repo/model.User]",
			expected: "Response_map-string-model.User",
		},
		{
			name:     "nested generic",
			input:    "Outer[Inner[model.User]]",
			expected: "Outer_Inner-model.User",
		},
		{
			name:     "nested generic with package path",
			input:    "Outer[Inner[github.com/org/repo/model.User]]",
			expected: "Outer_Inner-model.User",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := transformTypeName(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestFixRawMessageSchema(t *testing.T) {
	type Holder struct {
		Bot   json.RawMessage `json:"bot"`
		Setup json.RawMessage `json:"setup,omitempty"`
		Name  string          `json:"name"`
		Tags  []string        `json:"tags"`
	}

	newServer := func(t *testing.T, fix bool) *Server {
		t.Helper()
		return NewServer(WithEngineOptions(
			WithOpenAPIConfig(OpenAPIConfig{
				DisableLocalSave:    true,
				DisableMessages:     true,
				FixRawMessageSchema: fix,
			}),
		))
	}

	t.Run("default: RawMessage fields emit type null", func(t *testing.T) {
		s := newServer(t, false)
		Get(s, "/holder", func(ContextNoBody) (Holder, error) {
			return Holder{}, nil
		})
		spec := s.OutputOpenAPISpec()
		schema := spec.Components.Schemas["Holder"].Value
		require.NotNil(t, schema)

		bot := schema.Properties["bot"].Value
		assert.Equal(t, &openapi3.Types{"null"}, bot.Type,
			"default preserves backward-compatible (incorrect) output")

		setup := schema.Properties["setup"].Value
		assert.Equal(t, &openapi3.Types{"null"}, setup.Type)
	})

	t.Run("FixRawMessageSchema: RawMessage fields emit no type constraint", func(t *testing.T) {
		s := newServer(t, true)
		Get(s, "/holder", func(ContextNoBody) (Holder, error) {
			return Holder{}, nil
		})
		spec := s.OutputOpenAPISpec()
		schema := spec.Components.Schemas["Holder"].Value
		require.NotNil(t, schema)

		bot := schema.Properties["bot"].Value
		assert.True(t, bot.Type.IsEmpty(),
			"RawMessage must accept any JSON value, not just null")

		setup := schema.Properties["setup"].Value
		assert.True(t, setup.Type.IsEmpty(),
			"RawMessage with omitempty must also accept any JSON value")
	})

	t.Run("FixRawMessageSchema: typed slices still get null added", func(t *testing.T) {
		s := newServer(t, true)
		Get(s, "/holder", func(ContextNoBody) (Holder, error) {
			return Holder{}, nil
		})
		spec := s.OutputOpenAPISpec()
		schema := spec.Components.Schemas["Holder"].Value
		require.NotNil(t, schema)

		tags := schema.Properties["tags"].Value
		assert.True(t, tags.Type.Includes(openapi3.TypeArray))
		assert.True(t, tags.Type.Includes("null"),
			"typed slices must still allow null for nil slice values")
	})

	t.Run("FixRawMessageSchema: string fields unaffected", func(t *testing.T) {
		s := newServer(t, true)
		Get(s, "/holder", func(ContextNoBody) (Holder, error) {
			return Holder{}, nil
		})
		spec := s.OutputOpenAPISpec()
		schema := spec.Components.Schemas["Holder"].Value
		require.NotNil(t, schema)

		name := schema.Properties["name"].Value
		assert.True(t, name.Type.Is(openapi3.TypeString))
		assert.False(t, name.Type.Includes("null"))
	})

	t.Run("FixRawMessageSchema: works with WithOpenAPIGeneratorSchemaCustomizer", func(t *testing.T) {
		customCalled := false
		customParser := func(name string, ty reflect.Type, tag reflect.StructTag, schema *openapi3.Schema) error {
			customCalled = true
			return nil
		}

		// Config before customizer
		s1 := NewServer(WithEngineOptions(
			WithOpenAPIConfig(OpenAPIConfig{
				DisableLocalSave:    true,
				DisableMessages:     true,
				FixRawMessageSchema: true,
			}),
			WithOpenAPIGeneratorSchemaCustomizer(customParser),
		))
		Get(s1, "/h", func(ContextNoBody) (Holder, error) { return Holder{}, nil })
		spec1 := s1.OutputOpenAPISpec()
		schema1 := spec1.Components.Schemas["Holder"].Value
		require.NotNil(t, schema1)
		assert.True(t, schema1.Properties["bot"].Value.Type.IsEmpty(),
			"FixRawMessageSchema must work when customizer is set after config")
		assert.True(t, customCalled, "custom customizer must still be called")

		// Customizer before config
		customCalled = false
		s2 := NewServer(WithEngineOptions(
			WithOpenAPIGeneratorSchemaCustomizer(customParser),
			WithOpenAPIConfig(OpenAPIConfig{
				DisableLocalSave:    true,
				DisableMessages:     true,
				FixRawMessageSchema: true,
			}),
		))
		Get(s2, "/h", func(ContextNoBody) (Holder, error) { return Holder{}, nil })
		spec2 := s2.OutputOpenAPISpec()
		schema2 := spec2.Components.Schemas["Holder"].Value
		require.NotNil(t, schema2)
		assert.True(t, schema2.Properties["bot"].Value.Type.IsEmpty(),
			"FixRawMessageSchema must work when customizer is set before config")
		assert.True(t, customCalled, "custom customizer must still be called")
	})
}

func TestSkipBodylessStatusContent(t *testing.T) {
	newServer := func(t *testing.T, skip bool) *Server {
		t.Helper()
		return NewServer(WithEngineOptions(
			WithOpenAPIConfig(OpenAPIConfig{
				DisableLocalSave:          true,
				DisableMessages:           true,
				SkipBodylessStatusContent: skip,
			}),
		))
	}

	getResponse := func(t *testing.T, s *Server, path, status string) *openapi3.Response {
		t.Helper()
		spec := s.OutputOpenAPISpec()
		pathItem := spec.Paths.Value(path)
		require.NotNil(t, pathItem, "path %s not found", path)
		op := pathItem.GetOperation(http.MethodGet)
		require.NotNil(t, op, "GET operation not found for %s", path)
		resp := op.Responses.Value(status)
		require.NotNil(t, resp, "response %s not found for %s", status, path)
		return resp.Value
	}

	t.Run("default: 204 response includes content", func(t *testing.T) {
		s := newServer(t, false)
		Get(s, "/thing", func(ContextNoBody) (any, error) {
			return nil, nil
		}, OptionDefaultStatusCode(http.StatusNoContent))

		resp := getResponse(t, s, "/thing", "204")
		assert.NotNil(t, resp.Content,
			"default preserves backward-compatible output with content")
		assert.Contains(t, resp.Content, "application/json")
	})

	t.Run("SkipBodylessStatusContent: 204 response omits content", func(t *testing.T) {
		s := newServer(t, true)
		Get(s, "/thing", func(ContextNoBody) (any, error) {
			return nil, nil
		}, OptionDefaultStatusCode(http.StatusNoContent))

		resp := getResponse(t, s, "/thing", "204")
		assert.Nil(t, resp.Content,
			"204 No Content must not have content per RFC 9110")
	})

	t.Run("SkipBodylessStatusContent: 304 response omits content", func(t *testing.T) {
		s := newServer(t, true)
		Get(s, "/cached", func(ContextNoBody) (string, error) {
			return "", nil
		}, OptionDefaultStatusCode(http.StatusNotModified))

		resp := getResponse(t, s, "/cached", "304")
		assert.Nil(t, resp.Content,
			"304 Not Modified must not have content per RFC 9110")
	})

	t.Run("SkipBodylessStatusContent: 200 response keeps content", func(t *testing.T) {
		s := newServer(t, true)
		Get(s, "/thing", func(ContextNoBody) (string, error) {
			return "ok", nil
		})

		resp := getResponse(t, s, "/thing", "200")
		assert.NotNil(t, resp.Content, "200 OK must keep its content")
		assert.Contains(t, resp.Content, "application/json")
	})

	t.Run("SkipBodylessStatusContent: 201 response keeps content", func(t *testing.T) {
		s := newServer(t, true)
		Post(s, "/thing", func(ContextNoBody) (string, error) {
			return "created", nil
		}, OptionDefaultStatusCode(http.StatusCreated))

		spec := s.OutputOpenAPISpec()
		pathItem := spec.Paths.Value("/thing")
		require.NotNil(t, pathItem)
		op := pathItem.GetOperation(http.MethodPost)
		require.NotNil(t, op)
		resp := op.Responses.Value("201")
		require.NotNil(t, resp)
		assert.NotNil(t, resp.Value.Content, "201 Created must keep its content")
	})

	t.Run("SkipBodylessStatusContent: 1xx response omits content", func(t *testing.T) {
		s := newServer(t, true)
		Get(s, "/early", func(ContextNoBody) (any, error) {
			return nil, nil
		}, OptionDefaultStatusCode(103))

		resp := getResponse(t, s, "/early", "103")
		assert.Nil(t, resp.Content,
			"1xx informational responses must not have content per RFC 9110")
	})

	t.Run("SkipBodylessStatusContent: default false does not change 200", func(t *testing.T) {
		s := newServer(t, false)
		Get(s, "/thing", func(ContextNoBody) (string, error) {
			return "ok", nil
		})

		resp := getResponse(t, s, "/thing", "200")
		assert.NotNil(t, resp.Content)
	})

	t.Run("SkipBodylessStatusContent: explicitly declared 204 keeps its content", func(t *testing.T) {
		s := newServer(t, true)
		Get(s, "/thing", func(ContextNoBody) (any, error) {
			return nil, nil
		},
			OptionDefaultStatusCode(http.StatusNoContent),
			OptionAddResponse(http.StatusNoContent, "No Content", Response{Type: struct{}{}}),
		)

		resp := getResponse(t, s, "/thing", "204")
		assert.NotNil(t, resp.Content,
			"explicitly declared responses must keep their content even with the flag on")
	})
}
