package main

import (
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/go-fuego/fuego"
	"github.com/go-fuego/fuego/extra/fuegochi"
)

type item struct {
	Name string `json:"name" validate:"required"`
}

func main() {
	log.Println("OpenAPI UI: http://localhost:8980/swagger")
	server := &http.Server{Addr: "localhost:8980", Handler: routes(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}

func routes() http.Handler {
	router := chi.NewRouter()
	engine := fuego.NewEngine()

	router.Route("/api", func(api chi.Router) {
		documented := fuegochi.WithMountPath(api, "/api")

		// Keep the existing Chi handler and document it.
		documented.Route("/legacy", func(legacy chi.Router) {
			fuegochi.PostChi(engine, legacy, "/{id}", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Item", chi.URLParam(r, "id"))
				w.WriteHeader(http.StatusNoContent)
			}, fuego.OptionDefaultStatusCode(http.StatusNoContent))
		})

		// Use a typed Fuego handler for the migrated route.
		fuegochi.Post(engine, documented, "/items", func(c fuego.ContextWithBody[item]) (item, error) {
			return c.Body()
		}, fuego.OptionDefaultStatusCode(http.StatusCreated))
	})

	engine.RegisterOpenAPIRoutes(&fuegochi.OpenAPIHandler{Router: router})
	return router
}
