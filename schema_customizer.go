package fuego

import (
	"log/slog"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/getkin/kin-openapi/openapi3"
)

// parseValidate parses the values of the validate tag
// It adds the following struct tags (tag => OpenAPI schema field):
// - validate:
//   - min=1 => min=1 (for integers)
//   - min=1 => minLength=1 (for strings)
//   - max=100 => max=100 (for integers)
//   - max=100 => maxLength=100 (for strings)
//   - oneof=a b c => enum=[a,b,c] (matches go-playground/validator)
func parseValidate(tag reflect.StructTag, schema *openapi3.Schema) {
	validateTag, ok := tag.Lookup("validate")
	if !ok {
		return
	}

	validateTags := strings.SplitSeq(validateTag, ",")
	for validateTag := range validateTags {
		if strings.HasPrefix(validateTag, "min=") {
			minValue, err := strconv.Atoi(strings.Split(validateTag, "=")[1])
			if err != nil {
				slog.Warn("Min might be incorrect (should be integer)", "error", err)
			}

			if schema.Type.Is(openapi3.TypeInteger) {
				minPtr := float64(minValue)
				schema.Min = &minPtr
			} else if schema.Type.Is(openapi3.TypeString) {
				//nolint:gosec // disable G115
				schema.MinLength = uint64(minValue)
			}
		}
		if strings.HasPrefix(validateTag, "max=") {
			maxValue, err := strconv.Atoi(strings.Split(validateTag, "=")[1])
			if err != nil {
				slog.Warn("Max might be incorrect (should be integer)", "error", err)
			}
			if schema.Type.Is(openapi3.TypeInteger) {
				maxPtr := float64(maxValue)
				schema.Max = &maxPtr
			} else if schema.Type.Is(openapi3.TypeString) {
				//nolint:gosec // disable G115
				maxPtr := uint64(maxValue)
				schema.MaxLength = &maxPtr
			}
		}
		if rest, ok := strings.CutPrefix(validateTag, "oneof="); ok {
			values := strings.Fields(rest)
			if len(values) == 0 {
				continue
			}
			schema.Enum = make([]any, 0, len(values))
			for _, v := range values {
				switch {
				case schema.Type.Is(openapi3.TypeInteger):
					n, err := strconv.Atoi(v)
					if err != nil {
						slog.Warn("oneof value might be incorrect (should be integer)", "value", v, "error", err)
						continue
					}
					schema.Enum = append(schema.Enum, n)
				case schema.Type.Is(openapi3.TypeNumber):
					n, err := strconv.ParseFloat(v, 64)
					if err != nil {
						slog.Warn("oneof value might be incorrect (should be number)", "value", v, "error", err)
						continue
					}
					schema.Enum = append(schema.Enum, n)
				default:
					schema.Enum = append(schema.Enum, v)
				}
			}
		}
	}
}

// determineFieldConstraints takes a reflect.Type and a schema,
// and determines which fields should be marked as required and nullable.
// It checks for fields that:
// - Don't have the `omitempty` or `omitzero` JSON tag option marking it as optional
// - Are slices, maps, or pointers setting nullable to true
// - Have the `required` validation tag setting nullable to true and required
func determineFieldConstraints(t reflect.Type, schema *openapi3.Schema) {
	determineFieldConstraintsWithOptions(t, schema, false)
}

// determineFieldConstraintsWithOptions is determineFieldConstraints with
// opt-in corrections. When fixRawMessage is true, fields whose generated
// schema has no type constraint (e.g. json.RawMessage, which kin-openapi
// intentionally leaves untyped to mean "any JSON value") are not narrowed
// to ["null"] by the nullability pass.
func determineFieldConstraintsWithOptions(t reflect.Type, schema *openapi3.Schema, fixRawMessage bool) {
	if t.Kind() != reflect.Struct {
		return
	}
	for f := range t.Fields() {
		// Recurse into embedded struct fields
		if f.Anonymous {
			ft := f.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				determineFieldConstraintsWithOptions(ft, schema, fixRawMessage)
				continue
			}
		}

		name := f.Name
		// skip if it's a private field
		firstRune, _ := utf8.DecodeRuneInString(name)
		if unicode.IsLower(firstRune) {
			continue
		}

		jsonTag := f.Tag.Get("json")
		parts := strings.Split(jsonTag, ",")
		if parts[0] != "" {
			name = parts[0]
		}
		if name == "-" {
			continue
		}

		hasRequired := slices.Contains(strings.Split(f.Tag.Get("validate"), ","), "required")
		jsonOptions := parts[1:]
		isOptional := slices.Contains(jsonOptions, "omitempty") || slices.Contains(jsonOptions, "omitzero")
		if !isOptional || hasRequired {
			schema.Required = append(schema.Required, name)
		}

		prop, ok := schema.Properties[name]
		if !ok {
			// skip if properties is nil or
			// no property for field. Common in xml parsing
			continue
		}
		if isReferenceType(f.Type.Kind()) && !hasRequired {
			// An empty type means "any value" (e.g. json.RawMessage); it
			// already includes null, so appending "null" would incorrectly
			// narrow it to only null.
			if fixRawMessage && prop.Value.Type.IsEmpty() {
				continue
			}
			if !prop.Value.Type.Includes("null") {
				types := openapi3.Types(append(prop.Value.Type.Slice(), "null"))
				prop.Value.Type = &types
			}
		}
	}
	sort.Strings(schema.Required)
}

func isReferenceType(t reflect.Kind) bool {
	return t == reflect.Slice || t == reflect.Map
}

// parseExample parses the "example" tag and sets the schema example.
// If the example type does not match the type of the property, it will log a warning.
func parseExample(tag reflect.StructTag, schema *openapi3.Schema) {
	example, ok := tag.Lookup("example")
	if !ok {
		return
	}

	switch {
	case schema.Type.Is(openapi3.TypeInteger):
		exNum, err := strconv.Atoi(example)
		if err != nil {
			slog.Warn("Example might be incorrect (should be integer)", "error", err)
		}
		schema.Example = exNum
	case schema.Type.Is(openapi3.TypeNumber):
		exNum, err := strconv.ParseFloat(example, 64)
		if err != nil {
			slog.Warn("Example might be incorrect (should be floating point number)", "error", err)
		}
		schema.Example = exNum
	case schema.Type.Is(openapi3.TypeBoolean):
		exBool, err := strconv.ParseBool(example)
		if err != nil {
			slog.Warn("Example might be incorrect (should be boolean)", "error", err)
		}
		schema.Example = exBool
	default:
		schema.Example = example
	}
}

// parseDescriptions parses the "description" tag and adds it to the schema description.
func parseDescription(tag reflect.StructTag, schema *openapi3.Schema) {
	description, ok := tag.Lookup("description")
	if ok {
		schema.Description = description
	}
}

// SchemaCustomizer parses struct tags and modifies the schema using kin-openapi3gen's
// schema customization functionality.
// It adds the following struct tags (tag => OpenAPI schema field):
// - description => description
// - example => example
// - json => property name; `omitempty` and `omitzero` make the field optional
// - validate:
//   - required => required
//   - min=1 => min=1 (for integers)
//   - min=1 => minLength=1 (for strings)
//   - max=100 => max=100 (for integers)
//   - max=100 => maxLength=100 (for strings)
func SchemaCustomizer(name string, t reflect.Type, tag reflect.StructTag, schema *openapi3.Schema) error {
	return schemaCustomizerWithConfig(name, t, tag, schema, defaultOpenAPIConfig)
}

// schemaCustomizerWithConfig is SchemaCustomizer with access to the OpenAPI
// configuration, enabling opt-in corrections such as FixRawMessageSchema.
func schemaCustomizerWithConfig(name string, t reflect.Type, tag reflect.StructTag, schema *openapi3.Schema, config OpenAPIConfig) error {
	// Example
	parseExample(tag, schema)

	// Validation
	parseValidate(tag, schema)

	// Description
	parseDescription(tag, schema)

	// After we are done parsing tags, get the required tags
	determineFieldConstraintsWithOptions(t, schema, config.FixRawMessageSchema)

	return nil
}
