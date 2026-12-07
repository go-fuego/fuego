# Use Fuego with Chi

Register typed Fuego handlers on an existing Chi router, while Chi keeps
serving requests and running its middleware.

```go
app := fuego.NewServer()
router := chi.NewRouter()
routes := fuegochi.New(app, router, "")

fuegochi.Get(routes, "/items/{id}", func(c fuego.ContextNoBody) (string, error) {
    return c.PathParam("id"), nil
})

spec := app.OutputOpenAPISpec()
```

Import the adapter from `github.com/go-fuego/fuego/extra/fuegochi`.
Pass the full prefix as the last argument to `New` from inside a mounted
subrouter, for example `"/api"` inside `router.Route("/api", ...)`.
Register routes relative to that subrouter as usual. The prefix is used for
OpenAPI only. A Chi constraint such as `{id:[0-9]+}` is still enforced by the
router and appears as `{id}` in the spec.

Use `Add` for other HTTP methods or `AddStd` to register an existing
`http.HandlerFunc`. Start Chi as usual; the Fuego server supplies handler
configuration and OpenAPI generation, not the listener.
