// Package fuegochi registers Fuego handlers on existing Chi routers.
package fuegochi

import (
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/go-fuego/fuego"
)

// OpenAPIHandler serves the spec and UI from the same Chi router as the API.
type OpenAPIHandler struct {
	Router chi.Router
}

// SpecHandler registers the JSON specification endpoint.
func (o *OpenAPIHandler) SpecHandler(e *fuego.Engine) {
	Get(e, o.Router, e.OpenAPI.Config.SpecURL, e.SpecHandler(), fuego.OptionHide(),
		fuego.OptionMiddleware(e.OpenAPI.Config.SwaggerMiddlewares...))
}

// UIHandler registers the interactive documentation endpoint.
func (o *OpenAPIHandler) UIHandler(e *fuego.Engine) {
	GetChi(e, o.Router, e.OpenAPI.Config.SwaggerURL,
		e.OpenAPI.Config.UIHandler(e.OpenAPI.Config.SpecURL).ServeHTTP, fuego.OptionHide(),
		fuego.OptionMiddleware(e.OpenAPI.Config.SwaggerMiddlewares...))
}

type mountedRouter struct {
	chi.Router
	mountPath string
}

// WithMountPath gives a Chi subrouter its full mount pattern for OpenAPI.
// It does not change how Chi matches routes.
func WithMountPath(router chi.Router, pattern string) chi.Router {
	return mountedRouter{Router: router, mountPath: strings.TrimRight(pattern, "/")}
}

func (m mountedRouter) With(middlewares ...func(http.Handler) http.Handler) chi.Router {
	return WithMountPath(m.Router.With(middlewares...), m.mountPath)
}

func (m mountedRouter) Group(fn func(chi.Router)) chi.Router {
	if fn == nil {
		return WithMountPath(m.Router.Group(nil), m.mountPath)
	}
	group := m.Router.Group(func(router chi.Router) {
		fn(WithMountPath(router, m.mountPath))
	})
	return WithMountPath(group, m.mountPath)
}

func (m mountedRouter) Route(pattern string, fn func(chi.Router)) chi.Router {
	mountPath := m.mountPath + pattern
	if fn == nil {
		return WithMountPath(m.Router.Route(pattern, nil), mountPath)
	}
	sub := m.Router.Route(pattern, func(router chi.Router) {
		fn(WithMountPath(router, mountPath))
	})
	return WithMountPath(sub, mountPath)
}

// Add registers a typed Fuego handler for the given HTTP method.
func Add[T, B, P any](engine *fuego.Engine, router chi.Router, method, pattern string, handler func(fuego.Context[B, P]) (T, error), options ...fuego.RouteOption) *fuego.Route[T, B, P] {
	route := fuego.NewRoute[T, B, P](method, documentedPath(router, pattern), handler, engine, options...)
	httpHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := fuego.NewNetHTTPContext[B, P](route.BaseRoute, w, r, fuego.ReadOptions)
		fuego.Flow(engine, ctx, handler)
	})
	return fuego.Registers(engine, registration[T, B, P]{router: router, pattern: pattern, route: route, handler: httpHandler})
}

// AddChi registers an existing Chi/net/http handler and documents it with the given options.
func AddChi(engine *fuego.Engine, router chi.Router, method, pattern string, handler http.HandlerFunc, options ...fuego.RouteOption) *fuego.Route[any, any, any] {
	route := fuego.NewRoute[any, any, any](method, documentedPath(router, pattern), handler, engine, options...)
	return fuego.Registers(engine, registration[any, any, any]{router: router, pattern: pattern, route: route, handler: handler})
}

// Get registers a GET route using a typed Fuego handler.
func Get[T, B, P any](engine *fuego.Engine, router chi.Router, pattern string, handler func(fuego.Context[B, P]) (T, error), options ...fuego.RouteOption) *fuego.Route[T, B, P] {
	return Add(engine, router, http.MethodGet, pattern, handler, options...)
}

// Post registers a POST route using a typed Fuego handler.
func Post[T, B, P any](engine *fuego.Engine, router chi.Router, pattern string, handler func(fuego.Context[B, P]) (T, error), options ...fuego.RouteOption) *fuego.Route[T, B, P] {
	return Add(engine, router, http.MethodPost, pattern, handler, options...)
}

// Put registers a PUT route using a typed Fuego handler.
func Put[T, B, P any](engine *fuego.Engine, router chi.Router, pattern string, handler func(fuego.Context[B, P]) (T, error), options ...fuego.RouteOption) *fuego.Route[T, B, P] {
	return Add(engine, router, http.MethodPut, pattern, handler, options...)
}

// Patch registers a PATCH route using a typed Fuego handler.
func Patch[T, B, P any](engine *fuego.Engine, router chi.Router, pattern string, handler func(fuego.Context[B, P]) (T, error), options ...fuego.RouteOption) *fuego.Route[T, B, P] {
	return Add(engine, router, http.MethodPatch, pattern, handler, options...)
}

// Delete registers a DELETE route using a typed Fuego handler.
func Delete[T, B, P any](engine *fuego.Engine, router chi.Router, pattern string, handler func(fuego.Context[B, P]) (T, error), options ...fuego.RouteOption) *fuego.Route[T, B, P] {
	return Add(engine, router, http.MethodDelete, pattern, handler, options...)
}

// Options registers a OPTIONS route using a typed Fuego handler.
func Options[T, B, P any](engine *fuego.Engine, router chi.Router, pattern string, handler func(fuego.Context[B, P]) (T, error), options ...fuego.RouteOption) *fuego.Route[T, B, P] {
	return Add(engine, router, http.MethodOptions, pattern, handler, options...)
}

// Head registers a HEAD route using a typed Fuego handler.
func Head[T, B, P any](engine *fuego.Engine, router chi.Router, pattern string, handler func(fuego.Context[B, P]) (T, error), options ...fuego.RouteOption) *fuego.Route[T, B, P] {
	return Add(engine, router, http.MethodHead, pattern, handler, options...)
}

// GetChi registers a GET route using a native Chi handler.
func GetChi(engine *fuego.Engine, router chi.Router, pattern string, handler http.HandlerFunc, options ...fuego.RouteOption) *fuego.Route[any, any, any] {
	return AddChi(engine, router, http.MethodGet, pattern, handler, options...)
}

// PostChi registers a POST route using a native Chi handler.
func PostChi(engine *fuego.Engine, router chi.Router, pattern string, handler http.HandlerFunc, options ...fuego.RouteOption) *fuego.Route[any, any, any] {
	return AddChi(engine, router, http.MethodPost, pattern, handler, options...)
}

// PutChi registers a PUT route using a native Chi handler.
func PutChi(engine *fuego.Engine, router chi.Router, pattern string, handler http.HandlerFunc, options ...fuego.RouteOption) *fuego.Route[any, any, any] {
	return AddChi(engine, router, http.MethodPut, pattern, handler, options...)
}

// PatchChi registers a PATCH route using a native Chi handler.
func PatchChi(engine *fuego.Engine, router chi.Router, pattern string, handler http.HandlerFunc, options ...fuego.RouteOption) *fuego.Route[any, any, any] {
	return AddChi(engine, router, http.MethodPatch, pattern, handler, options...)
}

// DeleteChi registers a DELETE route using a native Chi handler.
func DeleteChi(engine *fuego.Engine, router chi.Router, pattern string, handler http.HandlerFunc, options ...fuego.RouteOption) *fuego.Route[any, any, any] {
	return AddChi(engine, router, http.MethodDelete, pattern, handler, options...)
}

// OptionsChi registers a OPTIONS route using a native Chi handler.
func OptionsChi(engine *fuego.Engine, router chi.Router, pattern string, handler http.HandlerFunc, options ...fuego.RouteOption) *fuego.Route[any, any, any] {
	return AddChi(engine, router, http.MethodOptions, pattern, handler, options...)
}

// HeadChi registers a HEAD route using a native Chi handler.
func HeadChi(engine *fuego.Engine, router chi.Router, pattern string, handler http.HandlerFunc, options ...fuego.RouteOption) *fuego.Route[any, any, any] {
	return AddChi(engine, router, http.MethodHead, pattern, handler, options...)
}

func documentedPath(router chi.Router, pattern string) string {
	if mounted, ok := router.(mountedRouter); ok {
		pattern = mounted.mountPath + pattern
	}
	return openAPIPath(pattern)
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
