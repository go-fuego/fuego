// Package fuegochi registers Fuego handlers on existing Chi routers.
package fuegochi

import (
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/go-fuego/fuego"
)

// Router registers handlers on Chi and documents them with a Fuego server's engine.
type Router struct {
	server    *fuego.Server
	router    chi.Router
	mountPath string
}

// New wraps a Chi router. mountPath is empty for a top-level router; for a
// mounted router it is the full mount pattern, used only in the OpenAPI paths.
func New(server *fuego.Server, router chi.Router, mountPath string) *Router {
	return &Router{server: server, router: router, mountPath: strings.TrimRight(mountPath, "/")}
}

// Get registers a typed GET handler and adds its operation to the OpenAPI spec.
func Get[T, B, P any](r *Router, pattern string, handler func(fuego.Context[B, P]) (T, error), options ...fuego.RouteOption) *fuego.Route[T, B, P] {
	return Add(r, http.MethodGet, pattern, handler, options...)
}

// Post registers a typed POST handler and adds its operation to the OpenAPI spec.
func Post[T, B, P any](r *Router, pattern string, handler func(fuego.Context[B, P]) (T, error), options ...fuego.RouteOption) *fuego.Route[T, B, P] {
	return Add(r, http.MethodPost, pattern, handler, options...)
}

// Add registers a typed Fuego handler for the given HTTP method.
func Add[T, B, P any](r *Router, method, pattern string, handler func(fuego.Context[B, P]) (T, error), options ...fuego.RouteOption) *fuego.Route[T, B, P] {
	route := fuego.NewRoute[T, B, P](method, openAPIPath(r.mountPath+pattern), handler, r.server.Engine, options...)
	return fuego.Registers(r.server.Engine, registration[T, B, P]{
		router: r.router, pattern: pattern, route: route, handler: fuego.HTTPHandler(r.server, handler, route.BaseRoute),
	})
}

// AddStd registers a net/http handler on Chi and documents it with the given options.
func AddStd(r *Router, method, pattern string, handler http.HandlerFunc, options ...fuego.RouteOption) *fuego.Route[any, any, any] {
	route := fuego.NewRoute[any, any, any](method, openAPIPath(r.mountPath+pattern), handler, r.server.Engine, options...)
	return fuego.Registers(r.server.Engine, registration[any, any, any]{
		router: r.router, pattern: pattern, route: route, handler: handler,
	})
}

type registration[T, B, P any] struct {
	router  chi.Router
	pattern string
	route   fuego.Route[T, B, P]
	handler http.Handler
}

func (r registration[T, B, P]) Register() fuego.Route[T, B, P] {
	handler := r.handler
	for _, middleware := range slices.Backward(r.route.Middlewares) {
		handler = middleware(handler)
	}
	r.router.Method(r.route.Method, r.pattern, handler)
	return r.route
}

// openAPIPath removes regex constraints from named Chi parameters. Matching
// remains entirely Chi's job. Count nested braces the same way Chi does, so
// a quantifier such as {2,4} does not end the parameter early.
func openAPIPath(pattern string) string {
	var b strings.Builder
	for {
		literal, param, found := strings.Cut(pattern, "{")
		b.WriteString(literal)
		if !found {
			return b.String()
		}

		depth, end := 1, 0
		for end < len(param) && depth > 0 {
			switch param[end] {
			case '{':
				depth++
			case '}':
				depth--
			}
			end++
		}
		if depth != 0 {
			b.WriteByte('{')
			b.WriteString(param)
			return b.String()
		}
		name, _, _ := strings.Cut(param[:end-1], ":")
		b.WriteByte('{')
		b.WriteString(name)
		b.WriteByte('}')
		pattern = param[end:]
	}
}
