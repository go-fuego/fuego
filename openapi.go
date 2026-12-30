package fuego

import (
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3gen"
)

func NewOpenAPI() *OpenAPI {
	desc := NewOpenApiSpec()
	openAPI := &OpenAPI{
		description:            &desc,
		globalOpenAPIResponses: []openAPIResponse{},
		Config:                 defaultOpenAPIConfig,
	}
	openAPI.generator = openAPI.newGenerator(nil)
	return openAPI
}

// OpenAPI holds the OpenAPI OpenAPIDescription (OAD) and OpenAPI capabilities.
type OpenAPI struct {
	description            *openapi3.T
	generator              *openapi3gen.Generator
	globalOpenAPIResponses []openAPIResponse
	Config                 OpenAPIConfig
}

// newGenerator creates a schema generator whose customizer chain runs
// Fuego's default customizations (config-aware), then any user-provided
// customizer. The config is read at generation time, so engine options
// applied after NewOpenAPI are honored.
func (openAPI *OpenAPI) newGenerator(sc openapi3gen.SchemaCustomizerFn, options ...openapi3gen.Option) *openapi3gen.Generator {
	customizerFn := func(name string, t reflect.Type, tag reflect.StructTag, schema *openapi3.Schema) error {
		if err := schemaCustomizerWithConfig(name, t, tag, schema, openAPI.Config); err != nil {
			return err
		}
		if sc == nil {
			return nil
		}
		return sc(name, t, tag, schema)
	}
	generatorOptions := []openapi3gen.Option{
		openapi3gen.CreateComponentSchemas(openapi3gen.ExportComponentSchemasOptions{
			ExportComponentSchemas: true,
		}),
	}
	generatorOptions = append(generatorOptions, options...)
	generatorOptions = append(generatorOptions, openapi3gen.SchemaCustomizer(customizerFn))
	return openapi3gen.NewGenerator(generatorOptions...)
}

func (openAPI *OpenAPI) Description() *openapi3.T {
	return openAPI.description
}

func (openAPI *OpenAPI) Generator() *openapi3gen.Generator {
	return openAPI.generator
}

// Sets the openapi generator with a custom schema customizer function.
func (openAPI *OpenAPI) SetGeneratorSchemaCustomizer(sc openapi3gen.SchemaCustomizerFn, options ...openapi3gen.Option) {
	openAPI.generator = openAPI.newGenerator(sc, options...)
}

func (openAPI *OpenAPI) mergeInfo(info *openapi3.Info) {
	if info.Title == "" {
		info.Title = openAPI.description.Info.Title
	}
	if info.Description == "" {
		info.Description = openAPI.description.Info.Description
	}
	if info.Version == "" {
		info.Version = openAPI.description.Info.Version
	}
	openAPI.description.Info = info
}

// Compute the tags to declare at the root of the OpenAPI spec from the tags declared in the operations.
func (openAPI *OpenAPI) computeTags() {
	for _, pathItem := range openAPI.Description().Paths.Map() {
		for _, op := range pathItem.Operations() {
			for _, tag := range op.Tags {
				if openAPI.Description().Tags.Get(tag) == nil {
					openAPI.Description().Tags = append(openAPI.Description().Tags, &openapi3.Tag{
						Name: tag,
					})
				}
			}
		}
	}

	// Make sure tags are sorted
	slices.SortFunc(openAPI.Description().Tags, func(a, b *openapi3.Tag) int {
		return strings.Compare(a.Name, b.Name)
	})
}

func NewOpenApiSpec() openapi3.T {
	return openapi3.T{
		OpenAPI:  "3.1.0",
		Info:     defaultOpenAPIConfig.Info,
		Paths:    &openapi3.Paths{},
		Servers:  []*openapi3.Server{},
		Security: openapi3.SecurityRequirements{},
		Components: &openapi3.Components{
			Schemas:       make(map[string]*openapi3.SchemaRef),
			RequestBodies: make(map[string]*openapi3.RequestBodyRef),
			Responses:     make(map[string]*openapi3.ResponseRef),
		},
	}
}

type OpenAPIServable interface {
	SpecHandler(e *Engine)
	UIHandler(e *Engine)
}

func (e *Engine) RegisterOpenAPIRoutes(o OpenAPIServable) {
	if e.OpenAPI.Config.Disabled {
		return
	}
	o.SpecHandler(e)

	if e.OpenAPI.Config.DisableSwaggerUI {
		return
	}
	o.UIHandler(e)
}

// Hide prevents the routes in this server or group from being included in the OpenAPI spec.
//
// Deprecated: Please use [OptionHide] with [WithRouteOptions]
func (s *Server) Hide() *Server {
	WithRouteOptions(
		OptionHide(),
	)(s)
	return s
}

// Show allows displaying the routes. Activated by default so useless in most cases,
// but this can be useful if you deactivated the parent group.
//
// Deprecated: Please use [OptionShow] with [WithRouteOptions]
func (s *Server) Show() *Server {
	WithRouteOptions(
		OptionShow(),
	)(s)
	return s
}

func validateSpecURL(specURL string) bool {
	specURLRegexp := regexp.MustCompile(`^\/[\/a-zA-Z0-9\-\_\.]+$`)
	return specURLRegexp.MatchString(specURL)
}

func validateSwaggerURL(swaggerURL string) bool {
	swaggerURLRegexp := regexp.MustCompile(`^\/[\/a-zA-Z0-9\-\_]+[a-zA-Z0-9\-\_]$`)
	return swaggerURLRegexp.MatchString(swaggerURL)
}

// RegisterOpenAPIOperation registers the route to the OpenAPI description.
// Modifies the route's Operation.
func (route *Route[ResponseBody, RequestBody, Params]) RegisterOpenAPIOperation(openapi *OpenAPI) error {
	if route.Hidden || route.Method == "" {
		return nil
	}
	route.MiddlewareConfig = &openapi.Config.MiddlewareConfig
	operation, err := RegisterOpenAPIOperation(openapi, *route)
	route.Operation = operation
	return err
}

// RegisterOpenAPIOperation registers an OpenAPI operation.
//
// Deprecated: Use `(*Route[ResponseBody, RequestBody]).RegisterOpenAPIOperation` instead.
func RegisterOpenAPIOperation[T, B, P any](openapi *OpenAPI, route Route[T, B, P]) (*openapi3.Operation, error) {
	if route.Operation == nil {
		route.Operation = openapi3.NewOperation()
	}

	if route.FullName == "" {
		route.FullName = route.Path
	}

	route.GenerateDefaultDescription()

	if route.Operation.Summary == "" {
		route.Operation.Summary = route.NameFromNamespace(camelToHuman)
	}

	if route.Operation.OperationID == "" {
		route.GenerateDefaultOperationID()
	}

	// Request Body
	if route.Operation.RequestBody == nil {
		body := any(*new(B))
		bodyTag := SchemaTagFromType(openapi, body)

		if body != nil {
			requestBody := newRequestBody[B](bodyTag, route.RequestContentTypes)

			// add request body to operation
			route.Operation.RequestBody = &openapi3.RequestBodyRef{
				Value: requestBody,
			}
		}
	}

	// Response - globals
	for _, openAPIGlobalResponse := range openapi.globalOpenAPIResponses {
		addResponseIfNotSet(
			openapi,
			route.Operation,
			openAPIGlobalResponse.Code,
			openAPIGlobalResponse.Description,
			openAPIGlobalResponse.Response,
		)
	}

	// Automatically add non-declared 200 (or other) Response
	if route.DefaultStatusCode == 0 {
		route.DefaultStatusCode = 200
	}
	defaultStatusCode := strconv.Itoa(route.DefaultStatusCode)
	responseDefault := route.Operation.Responses.Value(defaultStatusCode)
	if responseDefault == nil {
		response := openapi3.NewResponse().WithDescription(http.StatusText(route.DefaultStatusCode))
		route.Operation.AddResponse(route.DefaultStatusCode, response)
		responseDefault = route.Operation.Responses.Value(defaultStatusCode)
	}

	// Automatically add non-declared Content for 200 (or other) Response.
	// When SkipBodylessStatusContent is set, statuses that cannot carry a
	// body (1xx, 204, 304) are skipped, matching runtime behavior.
	if responseDefault.Value.Content == nil &&
		(!openapi.Config.SkipBodylessStatusContent || bodyAllowedForStatus(route.DefaultStatusCode)) {
		responseSchema := SchemaTagFromType(openapi, *new(T))
		content := openapi3.NewContentWithSchemaRef(&responseSchema.SchemaRef, route.ResponseContentTypes)
		responseDefault.Value.WithContent(content)
	}

	// Automatically add non-declared Path parameters
	for _, pathParam := range parsePathParams(route.Path) {
		if exists := route.Operation.Parameters.GetByInAndName("path", pathParam); exists != nil {
			continue
		}
		parameter := openapi3.NewPathParameter(pathParam)
		parameter.Schema = openapi3.NewStringSchema().NewRef()
		if strings.HasSuffix(pathParam, "...") {
			parameter.Description += " (might contain slashes)"
		}

		route.Operation.AddParameter(parameter)
	}
	for _, params := range route.Operation.Parameters {
		if params.Value.In == "path" {
			if !strings.Contains(route.Path, "{"+params.Value.Name) {
				panic(fmt.Errorf("path parameter '%s' is declared in OpenAPI but not on the route", params.Value.Name))
			}
		}
	}

	err := route.RegisterParams()
	if err != nil {
		return nil, err
	}

	openapi.Description().AddOperation(route.Path, route.Method, route.Operation)

	return route.Operation, nil
}

// RegisterParams registers the parameters of a given type to an OpenAPI operation.
// It inspects the fields of the provided struct, looking for "header" tags, and creates
// OpenAPI parameters for each tagged field.
func (route *Route[ResponseBody, RequestBody, Params]) RegisterParams() error {
	if route.Operation == nil {
		route.Operation = openapi3.NewOperation()
	}
	params := *new(Params)
	typeOfParams := reflect.TypeOf(params)
	if typeOfParams == nil {
		return nil
	}
	if typeOfParams.Kind() == reflect.Pointer {
		typeOfParams = typeOfParams.Elem()
	}

	if typeOfParams.Kind() == reflect.Struct {
		for field := range typeOfParams.Fields() {
			var params []ParamOption
			example, _ := field.Tag.Lookup("example")
			if example != "" {
				var parsedExample any
				var err error

				if field.Type.Kind() == reflect.Slice || field.Type.Kind() == reflect.Array {
					parsedExample, err = parseDefaultValueArray(example, field.Type.Elem().Kind())
				} else {
					parsedExample, err = parseDefaultValue(example, field.Type.Kind())
				}

				if err != nil {
					return fmt.Errorf("invalid example value for field %s: %w", field.Name, err)
				}

				params = append(params, ParamExample("example", parsedExample))
			}

			// Parse default tag
			if defaultValue, ok := field.Tag.Lookup("default"); ok && defaultValue != "" {
				var parsedDefault any
				var err error

				// Handle array/slice types
				if field.Type.Kind() == reflect.Slice || field.Type.Kind() == reflect.Array {
					parsedDefault, err = parseDefaultValueArray(defaultValue, field.Type.Elem().Kind())
				} else {
					parsedDefault, err = parseDefaultValue(defaultValue, field.Type.Kind())
				}

				if err != nil {
					return fmt.Errorf("invalid default value for field %s: %w", field.Name, err)
				}

				params = append(params, ParamDefault(parsedDefault))
			}

			description, _ := field.Tag.Lookup("description")
			if headerKey, ok := field.Tag.Lookup("header"); ok {
				OptionHeader(headerKey, description, params...)(&route.BaseRoute)
			}
			if queryKey, ok := field.Tag.Lookup("query"); ok {
				switch field.Type.Kind() {
				case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
					reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
					reflect.Float32, reflect.Float64:
					OptionQueryInt(queryKey, description, params...)(&route.BaseRoute)

				case reflect.Bool:
					OptionQueryBool(queryKey, description, params...)(&route.BaseRoute)
				case reflect.String:
					OptionQuery(queryKey, description, params...)(&route.BaseRoute)
				case reflect.Slice, reflect.Array:
					OptionQueryArray(queryKey, description, field.Type.Elem().Kind(), params...)(&route.BaseRoute)
				}
			}
			if cookieKey, ok := field.Tag.Lookup("cookie"); ok {
				OptionCookie(cookieKey, description, params...)(&route.BaseRoute)
			}
		}
	}

	return nil
}

// parseDefaultValue converts a string default value to the appropriate Go type
// based on the field's kind. Returns an error if conversion fails.
// For OpenAPI parameters, all integer types are normalized to int for validation.
func parseDefaultValue(defaultStr string, kind reflect.Kind) (any, error) {
	switch kind {
	case reflect.String:
		return defaultStr, nil

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		intValue, err := strconv.ParseInt(defaultStr, 10, bitSize(kind))
		if err != nil {
			return nil, fmt.Errorf("cannot convert %s to %s: %w", defaultStr, kind, err)
		}
		// OpenAPI validation expects int type for all integer parameters
		return int(intValue), nil

	case reflect.Float32, reflect.Float64:
		floatValue, err := strconv.ParseFloat(defaultStr, bitSize(kind))
		if err != nil {
			return nil, fmt.Errorf("cannot convert %s to %s: %w", defaultStr, kind, err)
		}
		// Return as float64 for OpenAPI
		return floatValue, nil

	case reflect.Bool:
		boolValue, err := strconv.ParseBool(defaultStr)
		if err != nil {
			return nil, fmt.Errorf("cannot convert %s to bool: %w", defaultStr, err)
		}
		return boolValue, nil

	default:
		return nil, fmt.Errorf("unsupported type %s for default value", kind)
	}
}

// parseDefaultValueArray validates and returns an array default for array parameters.
// For OpenAPI compliance, array defaults must be actual arrays, not comma-separated strings.
func parseDefaultValueArray(defaultStr string, elemKind reflect.Kind) (any, error) {
	if defaultStr == "" {
		return []any{}, nil
	}

	// Parse each element and build an array
	parts := strings.Split(defaultStr, ",")
	result := make([]any, 0, len(parts))

	for i, part := range parts {
		trimmed := strings.TrimSpace(part)
		parsed, err := parseDefaultValue(trimmed, elemKind)
		if err != nil {
			return nil, fmt.Errorf("invalid array element at index %d: %w", i, err)
		}
		result = append(result, parsed)
	}

	return result, nil
}

func newRequestBody[RequestBody any](tag SchemaTag, consumes []string) *openapi3.RequestBody {
	content := openapi3.NewContentWithSchemaRef(&tag.SchemaRef, consumes)
	return openapi3.NewRequestBody().
		WithRequired(true).
		WithDescription("Request body for " + reflect.TypeOf(*new(RequestBody)).String()).
		WithContent(content)
}

// SchemaTag is a struct that holds the name of the struct and the associated openapi3.SchemaRef
type SchemaTag struct {
	openapi3.SchemaRef
	Name string
}

func SchemaTagFromType(openapi *OpenAPI, v any) SchemaTag {
	if v == nil {
		return unknownInterfaceTag(openapi)
	}

	return dive(openapi, reflect.TypeOf(v), SchemaTag{}, 5)
}

func unknownInterfaceTag(openapi *OpenAPI) SchemaTag {
	return SchemaTag{
		Name: "unknown-interface",
		SchemaRef: openapi3.SchemaRef{
			Ref:   "#/components/schemas/unknown-interface",
			Value: openapi.getOrCreateSchema("unknown-interface", struct{}{}),
		},
	}
}

// dive returns a schemaTag which includes the generated openapi3.SchemaRef and
// the name of the struct being passed in.
// If the type is a pointer, map, channel, function, or unsafe pointer,
// it will dive into the type and return the name of the type it points to.
// If the type is a slice or array type it will dive into the type as well as
// build and openapi3.Schema where Type is array and Ref is set to the proper
// components Schema
func dive(openapi *OpenAPI, t reflect.Type, tag SchemaTag, maxDepth int) SchemaTag {
	if maxDepth == 0 {
		return SchemaTag{
			Name: "default",
			SchemaRef: openapi3.SchemaRef{
				Ref: "#/components/schemas/default",
			},
		}
	}

	// An unnamed interface (any, interface{}, or an anonymous interface literal)
	// has no type name to use as a schema key, so it maps to unknown-interface.
	if t.Kind() == reflect.Interface && t.Name() == "" {
		return unknownInterfaceTag(openapi)
	}

	switch t.Kind() {
	case reflect.Ptr, reflect.Map, reflect.Chan, reflect.Func, reflect.UnsafePointer:
		return dive(openapi, t.Elem(), tag, maxDepth-1)

	case reflect.Slice, reflect.Array:
		item := dive(openapi, t.Elem(), tag, maxDepth-1)
		tag.Name = item.Name
		tag.Value = openapi3.NewArraySchema()
		tag.Value.Items = &item.SchemaRef
		return tag

	default:
		tag.Name = transformTypeName(t.Name())
		if t.Kind() == reflect.Struct && strings.HasPrefix(tag.Name, "DataOrTemplate") {
			return dive(openapi, t.Field(0).Type, tag, maxDepth-1)
		}
		tag.Ref = "#/components/schemas/" + tag.Name
		tag.Value = openapi.getOrCreateSchema(tag.Name, reflect.New(t).Interface())

		return tag
	}
}

// getOrCreateSchema is used to get a schema from the OpenAPI spec.
// If the schema does not exist, it will create a new schema and add it to the OpenAPI spec.
func (openAPI *OpenAPI) getOrCreateSchema(key string, v any) *openapi3.Schema {
	schemaRef, ok := openAPI.Description().Components.Schemas[key]
	if !ok {
		schemaRef = openAPI.createSchema(key, v)
	}
	return schemaRef.Value
}

// createSchema is used to create a new schema and add it to the OpenAPI spec.
// Relies on the openapi3gen package to generate the schema, and adds custom struct tags.
func (openAPI *OpenAPI) createSchema(key string, v any) *openapi3.SchemaRef {
	schemaRef, err := openAPI.Generator().NewSchemaRefForValue(v, openAPI.Description().Components.Schemas)
	if err != nil {
		slog.Error("Error generating schema", "key", key, "error", err)
	}
	schemaRef.Value.Description = key + " schema"

	descriptionable, ok := v.(OpenAPIDescriptioner)
	if ok {
		schemaRef.Value.Description = descriptionable.Description()
	}

	openAPI.Description().Components.Schemas[key] = schemaRef

	return schemaRef
}

type OpenAPIDescriptioner interface {
	Description() string
}

// resolveSchemaRefs walks through all component schemas and path operation schemas,
// resolving any $ref that points to a component schema by setting the Value field.
// This is needed because openapi3gen.NewSchemaRefForValue sets Value to nil for
// component refs, which causes validation errors.
func (openAPI *OpenAPI) resolveSchemaRefs() {
	schemas := openAPI.Description().Components.Schemas
	prefix := "#/components/schemas/"

	for _, schemaRef := range schemas {
		if schemaRef == nil || schemaRef.Value == nil {
			continue
		}
		resolveRefsInSchema(schemaRef.Value, schemas, prefix)
	}

	// Also resolve refs in path operation schemas (request/response bodies)
	if openAPI.Description().Paths != nil {
		for _, pathItem := range openAPI.Description().Paths.Map() {
			for _, op := range pathItem.Operations() {
				// RequestBody
				if op.RequestBody != nil && op.RequestBody.Value != nil {
					for _, t := range op.RequestBody.Value.Content {
						if t.Schema != nil {
							resolveRef(t.Schema, schemas, prefix)
						}
					}
				}

				// Response
				for _, resp := range op.Responses.Map() {
					if resp.Value == nil {
						continue
					}
					for _, t := range resp.Value.Content {
						if t.Schema != nil {
							resolveRef(t.Schema, schemas, prefix)
						}
					}
				}
			}
		}
	}
}

func resolveRefsInSchema(schema *openapi3.Schema, schemas openapi3.Schemas, prefix string) {
	for _, propRef := range schema.Properties {
		resolveRef(propRef, schemas, prefix)
	}

	if schema.Items != nil {
		resolveRef(schema.Items, schemas, prefix)
	}
	if schema.AdditionalProperties.Schema != nil {
		resolveRef(schema.AdditionalProperties.Schema, schemas, prefix)
	}
}

func resolveRef(ref *openapi3.SchemaRef, schemas openapi3.Schemas, prefix string) {
	if ref == nil {
		return
	}
	if strings.HasPrefix(ref.Ref, prefix) && ref.Value == nil {
		name := strings.TrimPrefix(ref.Ref, prefix)
		if s, ok := schemas[name]; ok {
			ref.Value = s.Value
		} else {
			// When a schema reference cannot be resolved,
			// create an empty schema. This occurs in when a nested struct
			// contains no properties such a nested struct with one field of
			// `json:"-"`. In this case kin-openapi will still create reference
			// #/components/schemas/mySchema. We simply 0 it out as nothing
			// will marshal anyways.
			ref.Ref = ""
			ref.Value = &openapi3.Schema{}
		}
	}
	if ref.Value != nil {
		resolveRefsInSchema(ref.Value, schemas, prefix)
	}
}

// Transform the type name to a more readable & valid OpenAPI 3 format.
// Useful for generics.
// Example: "BareSuccessResponse[github.com/go-fuego/fuego/examples/petstore/models.Pets]" -> "BareSuccessResponse_models.Pets"
// Example: "BareSuccessResponse[[]github.com/go-fuego/fuego/examples/petstore/models.Pets]" -> "BareSuccessResponse_Array-models.Pets"
func transformTypeName(s string) string {
	start := strings.Index(s, "[")
	if start == -1 {
		return s
	}
	end := strings.LastIndex(s, "]")
	if end == -1 {
		return s
	}

	prefix := s[:start]
	inside := s[start+1 : end]

	// Strip Go import path prefixes (e.g. "github.com/org/repo/" -> "").
	// Import paths match: word(.word)* followed by one or more /word/ segments.
	inside = importPathRe.ReplaceAllString(inside, "")

	// Sanitize Go type syntax into valid OpenAPI 3 identifiers (a-zA-Z0-9._-).
	// Order matters: "[]" must be replaced before "[" so slices become "Array-" not "-".
	inside = strings.NewReplacer("[]", "Array-", "[", "-", "]", "-", "*", "").Replace(inside)
	inside = strings.TrimRight(inside, "-")

	return prefix + "_" + inside
}

var importPathRe = regexp.MustCompile(`\w+(?:\.\w+)*/(?:\w[\w.-]*/)*`)
