package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestOpenAPIDocumentsEveryRoute(t *testing.T) {
	srv := &Server{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/openapi.json", nil)
	srv.openapi(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("openapi status = %d", rec.Code)
	}
	var spec struct {
		Paths      map[string]map[string]any `json:"paths"`
		Components struct {
			Schemas map[string]any `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &spec); err != nil {
		t.Fatalf("invalid openapi json: %v", err)
	}
	if len(spec.Components.Schemas) == 0 {
		t.Fatal("openapi has no component schemas")
	}
	router, ok := srv.Router().(chi.Routes)
	if !ok {
		t.Fatal("router does not implement chi.Routes")
	}
	walkErr := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		path := route
		if strings.HasPrefix(path, "/api/v1") {
			path = strings.TrimPrefix(path, "/api/v1")
			if path == "" {
				path = "/"
			}
		}
		if path == "/ws" || path == "/api/v1/openapi.json" || path == "/openapi.json" {
			// /ws is documented at root; openapi is documented as /openapi.json.
		}
		if spec.Paths[path] == nil {
			t.Errorf("route %s %s is missing from OpenAPI paths", method, route)
			return nil
		}
		if spec.Paths[path][strings.ToLower(method)] == nil {
			t.Errorf("method %s %s is missing from OpenAPI path %s", method, route, path)
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk routes: %v", walkErr)
	}
}

func TestOpenAPIPathSyntax(t *testing.T) {
	paths := openAPIPaths()
	for path, methods := range paths {
		if !strings.HasPrefix(path, "/") {
			t.Errorf("invalid path %q", path)
		}
		if len(methods) == 0 {
			t.Errorf("path %q has no methods", path)
		}
		for method, raw := range methods {
			op, ok := raw.(map[string]any)
			if !ok {
				t.Errorf("%s %s is not an operation object", method, path)
				continue
			}
			if op["responses"] == nil {
				t.Errorf("%s %s has no responses", method, path)
			}
		}
	}
}
