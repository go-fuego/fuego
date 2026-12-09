package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	router := routes()
	for _, tc := range []struct {
		method, path, body string
		code               int
		want               string
	}{
		{http.MethodPost, "/api/legacy/one", "", http.StatusNoContent, ""},
		{http.MethodPost, "/api/items", `{"name":"one"}`, http.StatusCreated, `"name":"one"`},
		{http.MethodGet, "/swagger/openapi.json", "", http.StatusOK, "/api/legacy/{id}"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(w, r)
			if w.Code != tc.code || !strings.Contains(w.Body.String(), tc.want) {
				t.Fatalf("got %d: %s", w.Code, w.Body)
			}
			if tc.path == "/api/legacy/one" && w.Header().Get("X-Item") != "one" {
				t.Errorf("legacy header missing: %v", w.Header())
			}
		})
	}
}
