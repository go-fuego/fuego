package fuego

import (
	"fmt"
	"log/slog"
	"math"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3gen"
)

// parseValidate parses the values of the validate tag
// It adds the following struct tags (tag => OpenAPI schema field):
// - validate:
//   - min=1 or gte=1 => minimum=1 (for numbers)
//   - min=1 or gte=1 => minLength=1 (for strings)
//   - min=1 or gte=1 => minItems=1 (for slices)
//   - min=1 or gte=1 => minProperties=1 (for maps)
//   - max=100 or lte=100 => maximum=100 (for numbers)
//   - max=100 or lte=100 => maxLength=100 (for strings)
//   - max=100 or lte=100 => maxItems=100 (for slices)
//   - max=100 or lte=100 => maxProperties=100 (for maps)
//   - oneof=a b c => enum=[a,b,c] (matches go-playground/validator)
//   - dive => the next rules are for the items of the slice or map
func parseValidate(t reflect.Type, tag reflect.StructTag, schema *openapi3.Schema) {
	validateTag, ok := tag.Lookup("validate")
	if !ok {
		return
	}
	applyValidateRules(t, strings.Split(validateTag, ","), schema)
}

// applyValidateRules adds the rules for a value of type t to its schema.
func applyValidateRules(t reflect.Type, rules []string, schema *openapi3.Schema) {
	ownRules, itemRules := splitDive(rules)
	// The generator passes the type a pointer points to and marks the schema as nullable.
	applyOwnRules(ownRules, schema.Nullable, schema)
	// The generator visits the items first and passes them the same tag,
	// so they have the rules of the slice or map instead of their own.
	if elem, items := itemsOf(t, schema); items != nil {
		replaceValidateRules(elem, rules, itemRules, items)
	}
}

// replaceValidateRules replaces the effect of the old rules on the schema of
// a value of type t with the effect of the new ones. A value that the old rules
// did not set, for example one from a custom schema customizer, stays.
func replaceValidateRules(t reflect.Type, oldRules, newRules []string, schema *openapi3.Schema) {
	if len(oldRules) == 0 && len(newRules) == 0 {
		return
	}
	oldOwnRules, oldItemRules := splitDive(oldRules)
	newOwnRules, newItemRules := splitDive(newRules)

	before, after := schemaWithRules(t, oldOwnRules), schemaWithRules(t, newOwnRules)
	replaceValue(&schema.Min, before.Min, after.Min)
	replaceValue(&schema.Max, before.Max, after.Max)
	replaceValue(&schema.MinLength, before.MinLength, after.MinLength)
	replaceValue(&schema.MaxLength, before.MaxLength, after.MaxLength)
	replaceValue(&schema.MinItems, before.MinItems, after.MinItems)
	replaceValue(&schema.MaxItems, before.MaxItems, after.MaxItems)
	replaceValue(&schema.MinProps, before.MinProps, after.MinProps)
	replaceValue(&schema.MaxProps, before.MaxProps, after.MaxProps)
	replaceValue(&schema.Enum, before.Enum, after.Enum)

	if elem, items := itemsOf(t, schema); items != nil {
		replaceValidateRules(elem, oldItemRules, newItemRules, items)
	}
}

func replaceValue[T any](value *T, before, after T) {
	if reflect.DeepEqual(*value, before) {
		*value = after
	}
}

// schemaWithRules returns the schema of the type t with only these rules.
func schemaWithRules(t reflect.Type, rules []string) *openapi3.Schema {
	schema := &openapi3.Schema{}
	if ref, err := openapi3gen.NewSchemaRefForValue(reflect.New(t).Interface(), nil); err == nil && ref.Value != nil {
		schema = ref.Value
	}
	applyOwnRules(rules, t.Kind() == reflect.Pointer, schema)
	return schema
}

// applyOwnRules adds the rules of a value, without the rules of its items.
// After omitempty the validator accepts the zero value, except behind a pointer,
// so a limit that the zero value would fail is left out.
func applyOwnRules(rules []string, isPointer bool, schema *openapi3.Schema) {
	acceptsZero := false
	for _, rule := range rules {
		if rule == "omitempty" || rule == "omitzero" {
			acceptsZero = !isPointer
		}
		if acceptsZero && zeroFailsLimit(rule, schema) {
			continue
		}
		applyValidateRule(rule, schema)
	}
}

// zeroFailsLimit reports whether 0 or "" is outside the limit of the rule.
func zeroFailsLimit(rule string, schema *openapi3.Schema) bool {
	if !isNumber(schema) && !isText(schema) {
		return false
	}
	name, param, _ := strings.Cut(rule, "=")
	limit, err := parseLimit(param, schema)
	if err != nil {
		return false
	}
	switch name {
	case "min", "gte":
		return limit > 0
	case "max", "lte":
		return limit < 0
	default:
		return false
	}
}

// rejectsNil reports whether the limits of a slice or map reject nil,
// which has no items.
func rejectsNil(validateTag string) bool {
	rules, _ := splitDive(strings.Split(validateTag, ","))
	for _, rule := range rules {
		name, param, _ := strings.Cut(rule, "=")
		switch name {
		case "omitempty", "omitnil", "omitzero":
			return false
		case "min", "gte":
			if limit, err := strconv.ParseUint(param, 10, 32); err == nil && limit > 0 {
				return true
			}
		}
	}
	return false
}

// itemsOf returns the type and the schema of the items of a slice or map.
func itemsOf(t reflect.Type, schema *openapi3.Schema) (reflect.Type, *openapi3.Schema) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch {
	case t.Kind() == reflect.Slice && schema.Items != nil:
		return t.Elem(), schema.Items.Value
	case t.Kind() == reflect.Map && schema.AdditionalProperties.Schema != nil:
		return t.Elem(), schema.AdditionalProperties.Schema.Value
	default:
		return nil, nil
	}
}

// splitDive separates the rules of a slice or map from the rules of its items.
func splitDive(rules []string) (ownRules, itemRules []string) {
	dive := slices.Index(rules, "dive")
	if dive < 0 {
		return rules, nil
	}
	ownRules, itemRules = rules[:dive], rules[dive+1:]
	if len(itemRules) > 0 && itemRules[0] == "keys" {
		// The rules between keys and endkeys are for the keys of a map.
		itemRules = itemRules[slices.Index(itemRules, "endkeys")+1:]
	}
	return ownRules, itemRules
}

func applyValidateRule(rule string, schema *openapi3.Schema) {
	name, param, _ := strings.Cut(rule, "=")
	if param == "" {
		// For example, gte without a parameter compares a time with now.
		return
	}
	switch name {
	case "min", "gte":
		applyMin(param, schema)
	case "max", "lte":
		applyMax(param, schema)
	case "oneof":
		applyOneof(param, schema)
	}
}

func applyMin(param string, schema *openapi3.Schema) {
	limit, err := parseLimit(param, schema)
	if err != nil {
		slog.Warn("min might be incorrect", "param", param, "error", err)
		return
	}
	switch {
	case isNumber(schema):
		schema.Min = &limit
	case isText(schema):
		schema.MinLength = uint64(limit)
	case schema.Type.Is(openapi3.TypeArray):
		schema.MinItems = uint64(limit)
	case schema.AdditionalProperties.Schema != nil:
		schema.MinProps = uint64(limit)
	}
}

func applyMax(param string, schema *openapi3.Schema) {
	limit, err := parseLimit(param, schema)
	if err != nil {
		slog.Warn("max might be incorrect", "param", param, "error", err)
		return
	}
	switch {
	case isNumber(schema):
		schema.Max = &limit
	case isText(schema):
		schema.MaxLength = new(uint64(limit))
	case schema.Type.Is(openapi3.TypeArray):
		schema.MaxItems = new(uint64(limit))
	case schema.AdditionalProperties.Schema != nil:
		schema.MaxProps = new(uint64(limit))
	}
}

// parseLimit parses the parameter of a min or max rule.
// Only a schema of type number can have a limit with decimals.
func parseLimit(param string, schema *openapi3.Schema) (float64, error) {
	switch {
	case schema.Type.Is(openapi3.TypeNumber):
		limit, err := strconv.ParseFloat(param, 64)
		if err == nil && (math.IsInf(limit, 0) || math.IsNaN(limit)) {
			err = fmt.Errorf("JSON has no number for %q", param)
		}
		return limit, err
	case schema.Type.Is(openapi3.TypeInteger):
		limit, err := strconv.ParseInt(param, 10, 64)
		return float64(limit), err
	default:
		length, err := strconv.ParseUint(param, 10, 32)
		return float64(length), err
	}
}

func isNumber(schema *openapi3.Schema) bool {
	return schema.Type.Is(openapi3.TypeInteger) || schema.Type.Is(openapi3.TypeNumber)
}

// isText reports whether the length of the value is the length of the string.
// The validator counts the bytes of a []byte, but its string is longer.
func isText(schema *openapi3.Schema) bool {
	return schema.Type.Is(openapi3.TypeString) && schema.Format != "byte"
}

func applyOneof(param string, schema *openapi3.Schema) {
	values := strings.Fields(param)
	if len(values) == 0 {
		return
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

// determineFieldConstraints takes a reflect.Type and a schema,
// and determines which fields should be marked as required and nullable.
// It checks for fields that:
// - Don't have the `omitempty` or `omitzero` JSON tag option marking it as optional
// - Are slices, maps, or pointers setting nullable to true,
// unless a rule such as `min=1` rejects a nil slice or map
// - Have the `required` validation tag setting nullable to true and required
func determineFieldConstraints(t reflect.Type, schema *openapi3.Schema) {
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
				determineFieldConstraints(ft, schema)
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
		if isReferenceType(f.Type.Kind()) && !hasRequired && !rejectsNil(f.Tag.Get("validate")) {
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
//   - min, gte => minimum (numbers), minLength (strings), minItems (slices) or minProperties (maps)
//   - max, lte => maximum (numbers), maxLength (strings), maxItems (slices) or maxProperties (maps)
//   - oneof => enum
//   - dive => the next rules are for the items of the slice or map
func SchemaCustomizer(name string, t reflect.Type, tag reflect.StructTag, schema *openapi3.Schema) error {
	// Example
	parseExample(tag, schema)

	// Validation
	parseValidate(t, tag, schema)

	// Description
	parseDescription(tag, schema)

	// After we are done parsing tags, get the required tags
	determineFieldConstraints(t, schema)

	return nil
}
