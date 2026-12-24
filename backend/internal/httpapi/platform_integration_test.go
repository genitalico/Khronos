//go:build integration

package httpapi_test

import (
	"context"
	"net/http"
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

func seedSuperAdminAndLogin(t *testing.T, srv *httpapi.Server, pool *pgxpool.Pool) (uuid.UUID, string) {
	t.Helper()
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	email := "platform-sa-" + suffix + "@khronos.test"
	pass := "PlatformPass#2026!"
	hash, err := auth.HashPassword(pass)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	saID := uuid.New()
	err = db.WithPlatformTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO users (id, employer_id, email, password_hash, role, auth_mechanism, active) VALUES ($1, NULL, $2, $3, 'super_admin', 'PASSWORD', true)`,
			saID, email, hash,
		)
		return err
	})
	if err != nil {
		t.Fatalf("seed super_admin: %v", err)
	}
	rec := doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/login", map[string]any{
		"email":    email,
		"password": pass,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login super_admin: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	decodeJSON(t, rec, &out)
	return saID, out.AccessToken
}

func TestPlatformSuperAdminLifecycleAuditAndSupport(t *testing.T) {
	pool := testAppPool(t)
	clk := &clock.FixedClock{Current: time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC)}
	tokens, err := auth.NewTokenManager(nil, clk, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}
	srv := httpapi.NewServer(httpapi.Options{
		Pool:   pool,
		Tokens: tokens,
		Clock:  clk,
	})

	// SA-02: sin sesión -> 401 UNAUTHENTICATED
	rec := doJSON(t, srv.Handler(), http.MethodGet, "/v1/platform/employers", nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("SA-02 esperado 401, obtenido %d", rec.Code)
	}

	_, saToken := seedSuperAdminAndLogin(t, srv, pool)
	saHdr := map[string]string{"Authorization": "Bearer " + saToken}

	// SA-05: sin legal_name o sin rfc ni employer_registration -> 422 VALIDATION_ERROR
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/platform/employers", map[string]any{
		"legal_name": "Sin Identificador Fiscal SA",
	}, saHdr)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("SA-05 esperado 422, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	// SA-04: crear tenant con initial_admin -> 201 + semillas + audit
	suffix := strings.ToUpper(uuid.NewString()[:6])
	rfc := "KHP" + suffix + "AB1"
	adminEmail := "rh-" + strings.ToLower(suffix) + "@empresa.test"
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/platform/employers", map[string]any{
		"legal_name": "Empresa Plataforma " + suffix + " SA de CV",
		"rfc":        rfc,
		"size_band":  "LARGE",
		"initial_admin": map[string]any{
			"email": adminEmail,
		},
	}, saHdr)
	if rec.Code != http.StatusCreated {
		t.Fatalf("SA-04 esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Employer struct {
			ID     uuid.UUID `json:"id"`
			Status string    `json:"status"`
		} `json:"employer"`
		InitialAdmin struct {
			ID               uuid.UUID `json:"id"`
			Active           bool      `json:"active"`
			InvitationStatus string    `json:"invitation_status"`
		} `json:"initial_admin"`
	}
	decodeJSON(t, rec, &created)
	empID := created.Employer.ID
	if created.Employer.Status != "ACTIVE" || created.InitialAdmin.Active || created.InitialAdmin.InvitationStatus != "PENDING_INVITATION" {
		t.Fatalf("SA-04 respuesta inesperada: %+v", created)
	}

	// Verificar semillas en BD (ledger_heads, employer_dispute_policies, 7 incident_types)
	err = db.WithTenantTx(context.Background(), pool, empID, func(ctx context.Context, tx pgx.Tx) error {
		var lhCount, dpCount, itCount int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM ledger_heads WHERE employer_id = $1 AND last_seq_no = 0", empID).Scan(&lhCount); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM employer_dispute_policies WHERE employer_id = $1 AND window_days = 15", empID).Scan(&dpCount); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM incident_types WHERE employer_id = $1 AND is_system = true", empID).Scan(&itCount); err != nil {
			return err
		}
		if lhCount != 1 || dpCount != 1 || itCount != 7 {
			t.Fatalf("semillas incompletas: ledger_heads=%d dispute_policy=%d incident_types=%d", lhCount, dpCount, itCount)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("verificando semillas: %v", err)
	}

	// SA-06: RFC duplicado -> 409
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/platform/employers", map[string]any{
		"legal_name": "Otra Empresa",
		"rfc":        rfc,
	}, saHdr)
	if rec.Code != http.StatusConflict {
		t.Fatalf("SA-06 esperado 409, obtenido %d", rec.Code)
	}

	// SA-07: listado con filtro RFC
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/platform/employers?rfc="+rfc+"&limit=10", nil, saHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("SA-07 esperado 200, obtenido %d", rec.Code)
	}
	var listOut struct {
		Items []struct {
			ID uuid.UUID `json:"id"`
		} `json:"items"`
	}
	decodeJSON(t, rec, &listOut)
	if len(listOut.Items) != 1 || listOut.Items[0].ID != empID {
		t.Fatalf("SA-07 filtro RFC inesperado: %+v", listOut.Items)
	}

	// SA-08: detalle + métricas agregadas
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/platform/employers/"+empID.String(), nil, saHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("SA-08 esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	// SA-10: cambio de estado sin reason -> 422 REASON_REQUIRED
	rec = doJSON(t, srv.Handler(), http.MethodPatch, "/v1/platform/employers/"+empID.String(), map[string]any{
		"status": "SUSPENDED",
	}, saHdr)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("SA-10 esperado 422, obtenido %d", rec.Code)
	}
	var prob map[string]any
	decodeJSON(t, rec, &prob)
	if prob["code"] != httpapi.CodeReasonRequired {
		t.Fatalf("SA-10 code esperado REASON_REQUIRED, obtenido %v", prob["code"])
	}

	// SA-09: suspender con reason y reactivar
	rec = doJSON(t, srv.Handler(), http.MethodPatch, "/v1/platform/employers/"+empID.String(), map[string]any{
		"status": "SUSPENDED",
		"reason": "Ticket SUP-101 falta de pago",
	}, saHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("SA-09 suspend esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, srv.Handler(), http.MethodPatch, "/v1/platform/employers/"+empID.String(), map[string]any{
		"status": "ACTIVE",
		"reason": "Pago confirmado",
	}, saHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("SA-09 reactivate esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	// SA-11: ARCHIVED -> SUSPENDED debe responder 409 INVALID_TENANT_STATUS_TRANSITION
	rec = doJSON(t, srv.Handler(), http.MethodPatch, "/v1/platform/employers/"+empID.String(), map[string]any{
		"status": "ARCHIVED",
		"reason": "Cierre de cuenta",
	}, saHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("archive esperado 200, obtenido %d", rec.Code)
	}
	rec = doJSON(t, srv.Handler(), http.MethodPatch, "/v1/platform/employers/"+empID.String(), map[string]any{
		"status": "SUSPENDED",
		"reason": "Intento inválido",
	}, saHdr)
	if rec.Code != http.StatusConflict {
		t.Fatalf("SA-11 esperado 409, obtenido %d", rec.Code)
	}
	decodeJSON(t, rec, &prob)
	if prob["code"] != httpapi.CodeInvalidTenantStatusTransition {
		t.Fatalf("SA-11 code esperado INVALID_TENANT_STATUS_TRANSITION, obtenido %v", prob["code"])
	}
	// Reactivar para probar admin y soporte
	rec = doJSON(t, srv.Handler(), http.MethodPatch, "/v1/platform/employers/"+empID.String(), map[string]any{
		"status": "ACTIVE",
		"reason": "Reactivación aprobada",
	}, saHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("reactivate desde ARCHIVED esperado 200, obtenido %d", rec.Code)
	}

	// SA-12: crear employer_admin activo, probar login, SA-01 (tenant admin no puede llamar /v1/platform/*), desactivar y verificar que no puede iniciar sesión
	activeAdminEmail := "admin-active-" + strings.ToLower(suffix) + "@empresa.test"
	activeAdminPass := "AdminTenant#2026!"
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/platform/employers/"+empID.String()+"/admins", map[string]any{
		"email":    activeAdminEmail,
		"password": activeAdminPass,
		"reason":   "Alta de administrador operativo",
	}, saHdr)
	if rec.Code != http.StatusCreated {
		t.Fatalf("SA-12 create admin esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var adminOut struct {
		ID uuid.UUID `json:"id"`
	}
	decodeJSON(t, rec, &adminOut)

	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/login", map[string]any{
		"email":       activeAdminEmail,
		"password":    activeAdminPass,
		"employer_id": empID,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login admin activo esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var adminTokens struct {
		AccessToken string `json:"access_token"`
	}
	decodeJSON(t, rec, &adminTokens)

	// SA-01: employer_admin llama /v1/platform/employers -> 403 FORBIDDEN
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/platform/employers", nil, map[string]string{
		"Authorization": "Bearer " + adminTokens.AccessToken,
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("SA-01 esperado 403, obtenido %d", rec.Code)
	}

	// Desactivar employer_admin -> ya no puede iniciar sesión
	rec = doJSON(t, srv.Handler(), http.MethodPatch, "/v1/platform/employers/"+empID.String()+"/admins/"+adminOut.ID.String(), map[string]any{
		"active": false,
		"reason": "Baja de administrador",
	}, saHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("SA-12 deactivate esperado 200, obtenido %d", rec.Code)
	}
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/login", map[string]any{
		"email":       activeAdminEmail,
		"password":    activeAdminPass,
		"employer_id": empID,
	}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("SA-12 admin desactivado no debe poder iniciar sesión (401), obtenido %d", rec.Code)
	}

	// SA-15: vista de soporte sin reason -> 422 REASON_REQUIRED
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/platform/employers/"+empID.String()+"/support-sessions", map[string]any{
		"reason": "   ",
	}, saHdr)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("SA-15 esperado 422, obtenido %d", rec.Code)
	}

	// SA-16: vista de soporte con reason -> devuelve support_token y audita en platform_audit_log y audit_log del tenant
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/platform/employers/"+empID.String()+"/support-sessions", map[string]any{
		"reason": "Diagnóstico de auditoría ticket SUP-555",
	}, saHdr)
	if rec.Code != http.StatusCreated {
		t.Fatalf("SA-16 esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var supOut struct {
		SupportToken string `json:"support_token"`
		ReadOnly     bool   `json:"read_only"`
	}
	decodeJSON(t, rec, &supOut)
	if !supOut.ReadOnly || supOut.SupportToken == "" {
		t.Fatalf("SA-16 respuesta inesperada: %+v", supOut)
	}

	// Leer audit_log del tenant usando la sesión de soporte (debe ver la entrada support.view con actor_type=PLATFORM)
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/platform/employers/"+empID.String()+"/support/audit/log", nil, map[string]string{
		"Authorization":            "Bearer " + saToken,
		httpapi.SupportTokenHeader: supOut.SupportToken,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("SA-16 support audit log esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var supAudit struct {
		Items []struct {
			ActorType string `json:"actor_type"`
			Action    string `json:"action"`
		} `json:"items"`
	}
	decodeJSON(t, rec, &supAudit)
	if len(supAudit.Items) == 0 || supAudit.Items[0].ActorType != "PLATFORM" || supAudit.Items[0].Action != "support.view" {
		t.Fatalf("SA-16 se esperaba support.view PLATFORM en audit_log del tenant: %+v", supAudit.Items)
	}

	// SA-17: escritura en vista de soporte -> 403 SUPPORT_READ_ONLY
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/platform/employers/"+empID.String()+"/support/employees", map[string]any{}, saHdr)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("SA-17 esperado 403, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &prob)
	if prob["code"] != httpapi.CodeSupportReadOnly {
		t.Fatalf("SA-17 code esperado SUPPORT_READ_ONLY, obtenido %v", prob["code"])
	}

	// Consultar platform_audit_log filtrado por target_employer_id
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/platform/audit-log?target_employer_id="+empID.String(), nil, saHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/platform/audit-log esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var palOut struct {
		Items []struct {
			Action string `json:"action"`
		} `json:"items"`
	}
	decodeJSON(t, rec, &palOut)
	if len(palOut.Items) < 6 {
		t.Fatalf("se esperaban al menos 6 entradas en platform_audit_log, obtenidas %d", len(palOut.Items))
	}
}
