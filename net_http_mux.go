package fuego

import (
	"log/slog"
	"net/http"
	"reflect"
	"runtime"
	"slices"
	"strings"
)

// Group allows grouping routes under a common path.
// Middlewares are scoped to the group.
// For example:
//
//	s := fuego.NewServer()
//	viewsRoutes := fuego.Group(s, "")
//	apiRoutes := fuego.Group(s, "/api")
//	// Registering a middlewares scoped to /api only
//	fuego.Use(apiRoutes, myMiddleware)
//	// Registering a route under /api/users
//	fuego.Get(apiRoutes, "/users", func(c fuego.ContextNoBody) (ans, error) {
//		return ans{Ans: "users"}, nil
//	})
//	s.Run()
func Group(s *Server, path string, routeOptions ...func(*BaseRoute)) *Server {
	switch cleaned, found := strings.CutSuffix(path, "/"); {
	case path == "/":
		path = ""
	case found:
		slog.Warn("Group path should not end with a slash.", "path", path, "new", cleaned)
	}

	newServer := *s
	// Copy slices so that the group never shares a backing array with its
	// parent or siblings. Otherwise appending to one group (via Use, route
	// registration or options) could overwrite another group's middlewares.
	newServer.middlewares = slices.Clone(s.middlewares)
	newServer.routeOptions = slices.Clone(s.routeOptions)
	newServer.basePath += path

	if autoTag := strings.TrimLeft(path, "/"); !s.disableAutoGroupTags && autoTag != "" {
		newServer.routeOptions = append(newServer.routeOptions, OptionTags(autoTag))
	}
	newServer.routeOptions = append(newServer.routeOptions, routeOptions...)

	return &newServer
}

// All captures all methods (GET, POST, PUT, PATCH, DELETE) and register a controller.
func All[T, B, P any](s *Server, path string, controller func(Context[B, P]) (T, error), options ...RouteOption) *Route[T, B, P] {
	return registerFuegoController(s, "", path, controller, options...)
}

func Get[T, B, P any](s *Server, path string, controller func(Context[B, P]) (T, error), options ...RouteOption) *Route[T, B, P] {
	return registerFuegoController(s, http.MethodGet, path, controller, options...)
}

func Post[T, B, P any](s *Server, path string, controller func(Context[B, P]) (T, error), options ...RouteOption) *Route[T, B, P] {
	return registerFuegoController(s, http.MethodPost, path, controller, options...)
}

func Delete[T, B, P any](s *Server, path string, controller func(Context[B, P]) (T, error), options ...RouteOption) *Route[T, B, P] {
	return registerFuegoController(s, http.MethodDelete, path, controller, options...)
}

func Put[T, B, P any](s *Server, path string, controller func(Context[B, P]) (T, error), options ...RouteOption) *Route[T, B, P] {
	return registerFuegoController(s, http.MethodPut, path, controller, options...)
}

func Patch[T, B, P any](s *Server, path string, controller func(Context[B, P]) (T, error), options ...RouteOption) *Route[T, B, P] {
	return registerFuegoController(s, http.MethodPatch, path, controller, options...)
}

func Options[T, B, P any](s *Server, path string, controller func(Context[B, P]) (T, error), options ...RouteOption) *Route[T, B, P] {
	return registerFuegoController(s, http.MethodOptions, path, controller, options...)
}

// Register registers a controller into the default net/http mux.
//
// Deprecated: Used internally. Please satisfy the [Registerer] interface instead and pass to [Registers].
func Register[T, B, P any](s *Server, route Route[T, B, P], controller http.Handler, options ...RouteOption) *Route[T, B, P] {
	for _, o := range options {
		o(&route.BaseRoute)
	}

	route.Path = s.basePath + route.Path

	fullPath := route.Path
	if route.Method != "" {
		fullPath = route.Method + " " + fullPath
	}
	slog.Debug("registering controller " + fullPath)

	route.Middlewares = slices.Concat(s.middlewares, route.Middlewares)
	s.Mux.Handle(fullPath, withMiddlewares(controller, route.Middlewares...))

	return &route
}

func UseStd(s *Server, middlewares ...func(http.Handler) http.Handler) {
	Use(s, middlewares...)
}

func Use(s *Server, middlewares ...func(http.Handler) http.Handler) {
	s.middlewares = append(s.middlewares, middlewares...)
}

// Handle registers a standard HTTP handler into the default mux.
// Use this function if you want to use a standard HTTP handler instead of a Fuego controller.
func Handle(s *Server, path string, controller http.Handler, options ...RouteOption) *Route[any, any, any] {
	route := NewRoute[any, any, any]("", path, controller, s.Engine, slices.Concat(s.routeOptions, options)...)

	// A path that ends in a slash serves everything below it, so WithStripTrailingSlash must not change it.
	if strings.HasSuffix(path, "/") && !strings.HasSuffix(route.Path, "/") {
		route.Path += "/"
	}

	return Registers(s.Engine, netHttpRouteRegisterer[any, any, any]{
		s:          s,
		route:      route,
		controller: controller,
	})
}

func AllStd(s *Server, path string, controller func(http.ResponseWriter, *http.Request), options ...RouteOption) *Route[any, any, any] {
	return registerStdController(s, "", path, controller, options...)
}

func GetStd(s *Server, path string, controller func(http.ResponseWriter, *http.Request), options ...RouteOption) *Route[any, any, any] {
	return registerStdController(s, http.MethodGet, path, controller, options...)
}

func PostStd(s *Server, path string, controller func(http.ResponseWriter, *http.Request), options ...RouteOption) *Route[any, any, any] {
	return registerStdController(s, http.MethodPost, path, controller, options...)
}

func DeleteStd(s *Server, path string, controller func(http.ResponseWriter, *http.Request), options ...RouteOption) *Route[any, any, any] {
	return registerStdController(s, http.MethodDelete, path, controller, options...)
}

func PutStd(s *Server, path string, controller func(http.ResponseWriter, *http.Request), options ...RouteOption) *Route[any, any, any] {
	return registerStdController(s, http.MethodPut, path, controller, options...)
}

func PatchStd(s *Server, path string, controller func(http.ResponseWriter, *http.Request), options ...RouteOption) *Route[any, any, any] {
	return registerStdController(s, http.MethodPatch, path, controller, options...)
}

func OptionsStd(s *Server, path string, controller func(http.ResponseWriter, *http.Request), options ...RouteOption) *Route[any, any, any] {
	return registerStdController(s, http.MethodOptions, path, controller, options...)
}

func registerFuegoController[T, B, P any](s *Server, method, path string, controller func(Context[B, P]) (T, error), options ...RouteOption) *Route[T, B, P] {
	route := NewRoute[T, B, P](method, path, controller, s.Engine, slices.Concat(s.routeOptions, options, []RouteOption{OptionHeader("Accept", "")})...)

	return Registers(s.Engine, netHttpRouteRegisterer[T, B, P]{
		s:          s,
		route:      route,
		controller: HTTPHandler(s, controller, route.BaseRoute),
	})
}

func registerStdController(s *Server, method, path string, controller func(http.ResponseWriter, *http.Request), options ...RouteOption) *Route[any, any, any] {
	route := NewRoute[any, any, any](method, path, controller, s.Engine, slices.Concat(s.routeOptions, options)...)

	return Registers(s.Engine, netHttpRouteRegisterer[any, any, any]{
		s:          s,
		route:      route,
		controller: http.HandlerFunc(controller),
	})
}

func withMiddlewares(controller http.Handler, middlewares ...func(http.Handler) http.Handler) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		controller = middlewares[i](controller)
	}
	return controller
}

// FuncName returns the name of a function and the name with package path
func FuncName(f any) string {
	return strings.TrimSuffix(runtime.FuncForPC(reflect.ValueOf(f).Pointer()).Name(), "-fm")
}

// NameFromNamespace returns the Route's FullName final string
// delimited by `.`. Essentially getting the name of the function
// and leaving the package path
//
// The output can be further modified with a list of optional
// string manipulation funcs (i.e func(string) string)
func (route Route[T, B, P]) NameFromNamespace(opts ...func(string) string) string {
	ss := strings.Split(route.FullName, ".")
	name := ss[len(ss)-1]
	for _, o := range opts {
		name = o(name)
	}
	return name
}

// transform camelCase to human-readable string
func camelToHuman(s string) string {
	result := strings.Builder{}
	for i, r := range s {
		if 'A' <= r && r <= 'Z' {
			if i > 0 {
				result.WriteRune(' ')
			}
			result.WriteRune(r + 'a' - 'A') // 'A' -> 'a
		} else {
			result.WriteRune(r)
		}
	}
	return result.String()
}

// DefaultDescription returns a default .md description for a controller
func DefaultDescription[T any](handler string, middlewares []T, middlewareConfig *MiddlewareConfig) string {
	middlewaresDisabled := middlewareConfig.DisableMiddlewareSection || len(middlewares) == 0

	// If both sections are disabled, emit nothing so the route's own
	// description flows through without a leading separator.
	if middlewareConfig.DisableControllerSection && middlewaresDisabled {
		return ""
	}

	// Start with the controller info (unless disabled)
	var description string
	if !middlewareConfig.DisableControllerSection {
		description = "#### Controller: \n\n`" + handler + "`"
	}

	// If middlewares are disabled, or there aren't any, skip the block entirely
	if middlewaresDisabled {
		return description + "\n\n---\n\n"
	}

	// Add the middlewares section
	if description != "" {
		description += "\n\n"
	}
	description += "#### Middlewares:\n"

	for i, fn := range middlewares {
		// If we've reached the maximum configured to display, show a summary and stop
		if i == middlewareConfig.MaxNumberOfMiddlewares {
			description += "\n- more middleware…"
			break
		}

		funcName := FuncName(fn)

		// If ShortMiddlewaresPaths is true, remove everything before the last slash
		if middlewareConfig.ShortMiddlewaresPaths {
			if idx := strings.LastIndex(funcName, "/"); idx != -1 {
				funcName = funcName[idx+1:]
			}
		}

		description += "\n- `" + funcName + "`"
	}

	return description + "\n\n---\n\n"
}

type netHttpRouteRegisterer[T, B, P any] struct {
	s          *Server
	controller http.Handler
	route      Route[T, B, P]
}

var _ Registerer[string, any, any] = netHttpRouteRegisterer[string, any, any]{}

func (a netHttpRouteRegisterer[T, B, P]) Register() Route[T, B, P] {
	return *Register(a.s, a.route, a.controller)
}
