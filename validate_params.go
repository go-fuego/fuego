package fuego

import (
	"fmt"

	"github.com/getkin/kin-openapi/openapi3"
)

type ValidableCtx interface {
	ParamReader
	GetOpenAPIParams() map[string]OpenAPIParam
}

// ValidateParams checks that required parameters are present and that values
// match declared enum constraints. For an array query parameter, every item
// must match.
func ValidateParams(c ValidableCtx) error {
	for k, param := range c.GetOpenAPIParams() {
		value, present := paramValue(c, k, param.Type)
		if !present {
			if checkRequired(param) {
				return requiredParamError(k, param.Type)
			}
			continue
		}

		if len(param.Enum) == 0 {
			continue
		}

		values := []string{value}
		if param.Type == QueryParamType && param.GoType == openapi3.TypeArray {
			values = c.QueryParamArr(k)
		}
		for _, v := range values {
			if !enumContains(param.Enum, v) {
				return enumError(k, v, param.Enum)
			}
		}
	}

	return nil
}

func paramValue(c ValidableCtx, name string, typ ParamType) (string, bool) {
	switch typ {
	case QueryParamType:
		if !c.HasQueryParam(name) {
			return "", false
		}
		return c.QueryParam(name), true
	case HeaderParamType:
		if !c.HasHeader(name) {
			return "", false
		}
		return c.Header(name), true
	case CookieParamType:
		cookie, err := c.Cookie(name)
		if err != nil {
			return "", false
		}
		return cookie.Value, true
	}
	return "", false
}

func enumContains(enum []any, value string) bool {
	for _, v := range enum {
		if fmt.Sprint(v) == value {
			return true
		}
	}
	return false
}

func checkRequired(param OpenAPIParam) bool {
	return param.Required && param.Default == nil
}

func enumError(name, value string, allowed []any) error {
	err := fmt.Errorf("%s has an invalid value %q, must be one of %v", name, value, allowed)
	return BadRequestError{
		Title:  "Invalid Parameter Value",
		Err:    err,
		Detail: "cannot parse request parameter: " + err.Error(),
	}
}

func requiredParamError(name string, typ ParamType) error {
	switch typ {
	case QueryParamType:
		err := fmt.Errorf("%s is a required query param", name)
		return BadRequestError{
			Title:  "Query Param Not Found",
			Err:    err,
			Detail: "cannot parse request parameter: " + err.Error(),
		}
	case HeaderParamType:
		err := fmt.Errorf("%s is a required header", name)
		return BadRequestError{
			Title:  "Header Not Found",
			Err:    err,
			Detail: "cannot parse request parameter: " + err.Error(),
		}
	case CookieParamType:
		err := fmt.Errorf("%s is a required cookie", name)
		return BadRequestError{
			Title:  "Cookie Not Found",
			Err:    err,
			Detail: "cannot parse request parameter: " + err.Error(),
		}
	}
	return nil
}
