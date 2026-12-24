package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthzAndRequestID(t *testing.T) {
	srv := NewServer(Options{})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("código HTTP esperado 200, obtenido %d", rec.Code)
	}
	if rec.Header().Get(RequestIDHeader) == "" {
		t.Fatal("se esperaba encabezado X-Request-Id en la respuesta")
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("status esperado ok, obtenido %q", body["status"])
	}
}

func TestReadyzOKAndFailure(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		srv := NewServer(Options{
			ReadinessCheck: func(context.Context) error { return nil },
		})
		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("código esperado 200, obtenido %d", rec.Code)
		}
	})

	t.Run("failure returns RFC 9457 problem+json", func(t *testing.T) {
		srv := NewServer(Options{
			ReadinessCheck: func(context.Context) error { return errors.New("db down") },
		})
		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("código esperado 503, obtenido %d", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
			t.Fatalf("Content-Type esperado application/problem+json, obtenido %q", ct)
		}
	})
}

func TestOpenAPIJSON(t *testing.T) {
	srv := NewServer(Options{})
	raw, err := srv.OpenAPIJSON()
	if err != nil {
		t.Fatalf("OpenAPIJSON() falló: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("OpenAPIJSON() no devolvió JSON válido: %v", err)
	}
	if doc["openapi"] == nil {
		t.Fatal("el documento OpenAPI no contiene el campo 'openapi'")
	}
}
