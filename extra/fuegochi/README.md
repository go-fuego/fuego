# Use Fuego with Chi

Keep your Chi router and middleware. Start by documenting a native
`http.HandlerFunc`, then migrate individual routes to typed Fuego handlers.

```go
router := chi.NewRouter()
engine := fuego.NewEngine()

fuegochi.PostChi(engine, router, "/legacy", func(w http.ResponseWriter, r *http.Request) {
    w.WriteHeader(http.StatusNoContent)
})
fuegochi.Post(engine, router, "/items/{id}", func(c fuego.ContextNoBody) (string, error) {
    return c.PathParam("id"), nil
})
engine.RegisterOpenAPIRoutes(&fuegochi.OpenAPIHandler{Router: router})
```

Use `WithMountPath(subrouter, "/api")` inside `router.Route("/api", ...)` to
include the full mount pattern in OpenAPI. `Group` and `With` keep that prefix,
and nested `Route` calls extend it. For a subrouter mounted separately with
Chi's `Mount`, pass its full prefix to `WithMountPath` before registering the
Fuego routes. Chi still enforces constraints such as `{id:[0-9]+}`; the spec
shows `{id}`.

See the [Chi example](../../examples/chi-compat) to run both types of handler
and view the generated spec and UI.
