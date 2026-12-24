//go:build integration

package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/httpapi"
)

func TestHTTPHealthReadyAndOpenAPIWithPostgres(t *testing.T) {
	appURL := strings.TrimSpace(os.Getenv("KHRONOS_TEST_APP_DATABASE_URL"))
	if appURL == "" {
		appURL = "postgres://khronos_app:khronos_app_dev@127.0.0.1:5432/khronos_test?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, appURL)
	if err != nil {
		t.Fatalf("error conectando a PostgreSQL para prueba HTTP: %v", err)
	}
	defer pool.Close()

	srv := httpapi.NewServer(httpapi.Options{
		ReadinessCheck: func(ctx context.Context) error {
			return db.HealthCheck(ctx, pool)
		},
	})

	t.Run("GET /healthz", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("código esperado 200, obtenido %d", rec.Code)
		}
		if rec.Header().Get(httpapi.RequestIDHeader) == "" {
			t.Fatal("falta encabezado X-Request-Id")
		}
	})

	t.Run("GET /readyz contra PostgreSQL real", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("código esperado 200, obtenido %d (body=%s)", rec.Code, rec.Body.String())
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("JSON inválido: %v", err)
		}
		if body["status"] != "ok" || body["database"] != "ok" {
			t.Fatalf("respuesta inesperada de /readyz: %v", body)
		}
	})

	t.Run("GET /openapi.json", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("código esperado 200, obtenido %d", rec.Code)
		}
		var doc map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("OpenAPI JSON inválido: %v", err)
		}
		paths, ok := doc["paths"].(map[string]any)
		if !ok || paths["/healthz"] == nil || paths["/readyz"] == nil {
			t.Fatalf("OpenAPI no contiene /healthz y /readyz: %v", doc["paths"])
		}
	})
}
