//go:build integration

package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/auth"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/httpapi"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/platform/clock"
)

func testAppPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	appURL := strings.TrimSpace(os.Getenv("KHRONOS_TEST_APP_DATABASE_URL"))
	if appURL == "" {
		appURL = "postgres://khronos_app:khronos_app_dev@127.0.0.1:5432/khronos_test?sslmode=disable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := db.NewPool(ctx, appURL)
	if err != nil {
		t.Fatalf("error conectando pool khronos_app: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("error codificando JSON: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatalf("error decodificando JSON (%s): %v", rec.Body.String(), err)
	}
}

func TestAuthLoginRefreshRotationLogoutAndTenantStatus(t *testing.T) {
	pool := testAppPool(t)
	clk := &clock.FixedClock{Current: time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)}
	tokens, err := auth.NewTokenManager(nil, clk, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}

	srv := httpapi.NewServer(httpapi.Options{
		Pool:   pool,
		Tokens: tokens,
		Clock:  clk,
	})

	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	superEmail := "sa-" + suffix + "@khronos.test"
	superPass := "SuperSecret#2026!"

	superHash, err := auth.HashPassword(superPass)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	err = db.WithPlatformTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO users (id, employer_id, email, password_hash, role, auth_mechanism, active) VALUES ($1, NULL, $2, $3, 'super_admin', 'PASSWORD', true)`,
			uuid.New(), superEmail, superHash,
		)
		return err
	})
	if err != nil {
		t.Fatalf("error sembrando super_admin: %v", err)
	}

	// 1. Login super_admin
	rec := doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/login", map[string]any{
		"email":    superEmail,
		"password": superPass,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login super_admin esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var saTokens struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		User         struct {
			ID    uuid.UUID `json:"id"`
			Role  string    `json:"role"`
			Scope string    `json:"scope"`
		} `json:"user"`
	}
	decodeJSON(t, rec, &saTokens)
	if saTokens.User.Role != auth.RoleSuperAdmin || saTokens.User.Scope != auth.ScopePlatform {
		t.Fatalf("usuario super_admin inesperado: %+v", saTokens.User)
	}

	// 2. GET /v1/auth/me y GET /v1/time
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/auth/me", nil, map[string]string{
		"Authorization": "Bearer " + saTokens.AccessToken,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/auth/me esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/time", nil, map[string]string{
		"Authorization": "Bearer " + saTokens.AccessToken,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/time esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Sin token -> 401 UNAUTHENTICATED
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/auth/me", nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("sin token esperado 401, obtenido %d", rec.Code)
	}
	var prob map[string]any
	decodeJSON(t, rec, &prob)
	if prob["code"] != httpapi.CodeUnauthenticated {
		t.Fatalf("code esperado UNAUTHENTICATED, obtenido %v", prob["code"])
	}

	// 4. Refresh rotation
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/refresh", map[string]any{
		"refresh_token": saTokens.RefreshToken,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var rotated struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	decodeJSON(t, rec, &rotated)
	if rotated.RefreshToken == saTokens.RefreshToken {
		t.Fatal("el refresh token debe rotar")
	}

	// 5. Reuso del refresh token viejo -> 401 y revoca la familia (el rotado también falla)
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/refresh", map[string]any{
		"refresh_token": saTokens.RefreshToken,
	}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("reuso de refresh token esperado 401, obtenido %d", rec.Code)
	}
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/refresh", map[string]any{
		"refresh_token": rotated.RefreshToken,
	}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("tras reuso, el token rotado también debe quedar revocado (401), obtenido %d", rec.Code)
	}

	// 6. Crear tenant + employer_admin para probar login, SUSPENDED, ARCHIVED y logout
	empID := uuid.New()
	empRFC := "KHA" + strings.ToUpper(suffix[:6]) + "AB1"
	adminID := uuid.New()
	adminEmail := "admin-" + suffix + "@tenant.test"
	adminPass := "TenantPass#2026!"
	adminHash, err := auth.HashPassword(adminPass)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	err = db.WithPlatformTenantTx(ctx, pool, empID, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`INSERT INTO employers (id, legal_name, rfc, size_band, status, created_by_user_id) VALUES ($1, $2, $3, 'MEDIUM', 'ACTIVE', $4)`,
			empID, "Tenant Auth SA de CV "+suffix, empRFC, saTokens.User.ID,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO users (id, employer_id, email, password_hash, role, auth_mechanism, active) VALUES ($1, $2, $3, $4, 'employer_admin', 'PASSWORD', true)`,
			adminID, empID, adminEmail, adminHash,
		); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("error sembrando tenant: %v", err)
	}

	// Login por RFC
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/login", map[string]any{
		"email":        adminEmail,
		"password":     adminPass,
		"employer_rfc": empRFC,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login tenant esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var tTokens struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	decodeJSON(t, rec, &tTokens)

	// Logout revoca el refresh token
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/logout", map[string]any{
		"refresh_token": tTokens.RefreshToken,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout esperado 200, obtenido %d", rec.Code)
	}
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/refresh", map[string]any{
		"refresh_token": tTokens.RefreshToken,
	}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh tras logout esperado 401, obtenido %d", rec.Code)
	}

	// Suspender tenant -> login y /v1/auth/me siguen permitidos (lectura/exportación)
	err = db.WithPlatformTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`UPDATE employers SET status = 'SUSPENDED', status_reason = 'prueba suspensión', status_changed_at_utc = now() WHERE id = $1`,
			empID,
		)
		return err
	})
	if err != nil {
		t.Fatalf("error suspendiendo tenant: %v", err)
	}

	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/login", map[string]any{
		"email":       adminEmail,
		"password":    adminPass,
		"employer_id": empID,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login en tenant SUSPENDED esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &tTokens)

	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/auth/me", nil, map[string]string{
		"Authorization": "Bearer " + tTokens.AccessToken,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/auth/me en SUSPENDED esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	// Archivar tenant -> login, refresh y /v1/auth/me deben responder 403 TENANT_ARCHIVED (SUS-06)
	err = db.WithPlatformTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`UPDATE employers SET status = 'ARCHIVED', status_reason = 'cierre definitivo', status_changed_at_utc = now() WHERE id = $1`,
			empID,
		)
		return err
	})
	if err != nil {
		t.Fatalf("error archivando tenant: %v", err)
	}

	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/login", map[string]any{
		"email":       adminEmail,
		"password":    adminPass,
		"employer_id": empID,
	}, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("login en ARCHIVED esperado 403, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &prob)
	if prob["code"] != httpapi.CodeTenantArchived {
		t.Fatalf("code esperado TENANT_ARCHIVED, obtenido %v", prob["code"])
	}

	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/refresh", map[string]any{
		"refresh_token": tTokens.RefreshToken,
	}, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("refresh en ARCHIVED esperado 403, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/auth/me", nil, map[string]string{
		"Authorization": "Bearer " + tTokens.AccessToken,
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("GET /v1/auth/me en ARCHIVED esperado 403, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	// Token expirado -> 401
	clk.Advance(20 * time.Minute)
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/auth/me", nil, map[string]string{
		"Authorization": "Bearer " + saTokens.AccessToken,
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("token expirado esperado 401, obtenido %d", rec.Code)
	}
}
