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

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/auth"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/httpapi"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/platform/clock"
)

func createTenantAndAdminToken(t *testing.T, srv *httpapi.Server, saToken, tag string) (uuid.UUID, string) {
	t.Helper()
	suffix := strings.ToUpper(uuid.NewString()[:6])
	rfc := "KHO" + suffix + "AB1"
	adminEmail := "admin-" + tag + "-" + strings.ToLower(suffix) + "@tenant.test"
	adminPass := "OrgAdmin#2026!"

	rec := doJSON(t, srv.Handler(), http.MethodPost, "/v1/platform/employers", map[string]any{
		"legal_name": "Org " + tag + " " + suffix + " SA de CV",
		"rfc":        rfc,
		"size_band":  "MEDIUM",
		"initial_admin": map[string]any{
			"email":    adminEmail,
			"password": adminPass,
		},
	}, map[string]string{"Authorization": "Bearer " + saToken})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create tenant %s: %d %s", tag, rec.Code, rec.Body.String())
	}
	var out struct {
		Employer struct {
			ID uuid.UUID `json:"id"`
		} `json:"employer"`
	}
	decodeJSON(t, rec, &out)

	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/login", map[string]any{
		"email":       adminEmail,
		"password":    adminPass,
		"employer_id": out.Employer.ID,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login admin %s: %d %s", tag, rec.Code, rec.Body.String())
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	decodeJSON(t, rec, &tok)
	return out.Employer.ID, tok.AccessToken
}

func TestOrgCRUDRBACSuspendedAndCrossTenantIsolation(t *testing.T) {
	pool := testAppPool(t)
	clk := &clock.FixedClock{Current: time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC)}
	tokens, err := auth.NewTokenManager(nil, clk, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}
	srv := httpapi.NewServer(httpapi.Options{
		Pool:   pool,
		Tokens: tokens,
		Clock:  clk,
	})

	_, saToken := seedSuperAdminAndLogin(t, srv, pool)
	saHdr := map[string]string{"Authorization": "Bearer " + saToken}

	// SA-03: super_admin llama ruta operativa de tenant (/v1/employees) -> 403 FORBIDDEN
	rec := doJSON(t, srv.Handler(), http.MethodGet, "/v1/employees", nil, saHdr)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("SA-03 esperado 403, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	empA, tokA := createTenantAndAdminToken(t, srv, saToken, "A")
	_, tokB := createTenantAndAdminToken(t, srv, saToken, "B")
	hdrA := map[string]string{"Authorization": "Bearer " + tokA}
	hdrB := map[string]string{"Authorization": "Bearer " + tokB}

	// 1. Employer GET & PATCH (retención < 12 -> 422 RETENTION_BELOW_MINIMUM; válido -> 200)
	rec = doJSON(t, srv.Handler(), http.MethodPatch, "/v1/employer", map[string]any{
		"retention_active_months": 6,
	}, hdrA)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("retención < 12 esperado 422, obtenido %d", rec.Code)
	}
	rec = doJSON(t, srv.Handler(), http.MethodPatch, "/v1/employer", map[string]any{
		"geolocation_enabled":     true,
		"retention_active_months": 24,
	}, hdrA)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /v1/employer esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Workplaces CRUD (2 centros en tenant A)
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/workplaces", map[string]any{
		"name":     "Matriz Cancún",
		"timezone": "America/Cancun",
	}, hdrA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/workplaces 1 esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var wp1 struct{ ID uuid.UUID `json:"id"` }
	decodeJSON(t, rec, &wp1)

	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/workplaces", map[string]any{
		"name":     "Sucursal Mérida",
		"timezone": "America/Merida",
	}, hdrA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/workplaces 2 esperado 201, obtenido %d", rec.Code)
	}
	var wp2 struct{ ID uuid.UUID `json:"id"` }
	decodeJSON(t, rec, &wp2)

	rec = doJSON(t, srv.Handler(), http.MethodPatch, "/v1/workplaces/"+wp1.ID.String(), map[string]any{
		"offline_enabled": false,
	}, hdrA)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /v1/workplaces esperado 200, obtenido %d", rec.Code)
	}

	// 3. Shift policies CRUD + validación LFT art. 61
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/shift-policies", map[string]any{
		"name":                   "Nocturna inválida",
		"shift_kind":             "NIGHT",
		"daily_ordinary_minutes": 480,
	}, hdrA)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("nocturna 480 min esperado 422, obtenido %d", rec.Code)
	}
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/shift-policies", map[string]any{
		"name":                   "Diurna estándar",
		"shift_kind":             "DAY",
		"daily_ordinary_minutes": 480,
	}, hdrA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/shift-policies esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var sp struct{ ID uuid.UUID `json:"id"` }
	decodeJSON(t, rec, &sp)

	// 4. Employees CRUD + baja lógica (terminated_on) + agreements
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/employees", map[string]any{
		"workplace_id":    wp1.ID,
		"employee_number": "A-001",
		"full_name":       "Ana Prueba Sintética",
		"curp":            "PRUA900101MDFRRA01",
		"position":        "Analista",
		"shift_policy_id": sp.ID,
		"work_modality":   "HYBRID",
	}, hdrA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/employees 1 esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var e1 struct{ ID uuid.UUID `json:"id"` }
	decodeJSON(t, rec, &e1)

	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/employees", map[string]any{
		"workplace_id": wp2.ID,
		"full_name":    "Luis Prueba Sintética",
		"curp":         "PRUL910202HDFRRL02",
		"position":     "Operador",
	}, hdrA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/employees 2 esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var e2 struct{ ID uuid.UUID `json:"id"` }
	decodeJSON(t, rec, &e2)

	// Baja lógica con terminated_on -> calcula retention_eligible_at
	rec = doJSON(t, srv.Handler(), http.MethodPatch, "/v1/employees/"+e2.ID.String(), map[string]any{
		"terminated_on": "2026-12-20",
	}, hdrA)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /v1/employees terminate esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var e2Updated struct {
		TerminatedOn        *string `json:"terminated_on"`
		RetentionEligibleAt *string `json:"retention_eligible_at"`
	}
	decodeJSON(t, rec, &e2Updated)
	if e2Updated.TerminatedOn == nil || *e2Updated.TerminatedOn != "2026-12-20" || e2Updated.RetentionEligibleAt == nil {
		t.Fatalf("baja lógica esperada con retention_eligible_at: %+v", e2Updated)
	}

	// Agreement
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/employees/"+e1.ID.String()+"/agreements", map[string]any{
		"kind":            "INDIVIDUAL_CONTRACT",
		"version":         "v1.0",
		"signed_on":       "2026-12-01",
		"document_sha256": strings.Repeat("a", 64),
		"storage_ref":     "s3://khronos/agreements/e1.pdf",
	}, hdrA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST agreement esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Devices, Incident Types, Holidays, Dispute Policy
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/devices", map[string]any{
		"kind":         "KIOSK",
		"workplace_id": wp1.ID,
		"platform":     "ANDROID",
	}, hdrA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/devices esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var dev struct{ ID uuid.UUID `json:"id"` }
	decodeJSON(t, rec, &dev)

	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/devices/"+dev.ID.String()+"/revoke", nil, hdrA)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /v1/devices/{id}/revoke esperado 200, obtenido %d", rec.Code)
	}

	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/incident-types", map[string]any{
		"code": "MATERNITY_LEAVE",
		"name": "Licencia de maternidad",
	}, hdrA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/incident-types esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/employer/holidays", map[string]any{
		"holiday_date": "2027-01-01",
		"name":         "Año Nuevo",
	}, hdrA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/employer/holidays esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var hol struct{ ID uuid.UUID `json:"id"` }
	decodeJSON(t, rec, &hol)
	rec = doJSON(t, srv.Handler(), http.MethodDelete, "/v1/employer/holidays/"+hol.ID.String(), nil, hdrA)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /v1/employer/holidays esperado 200, obtenido %d", rec.Code)
	}

	rec = doJSON(t, srv.Handler(), http.MethodPut, "/v1/employer/dispute-policy", map[string]any{
		"window_days":    15,
		"day_count":      "BUSINESS",
		"approver_roles": []string{"hr_reviewer", "employer_admin"},
		"late_policy":    "REQUIRE_ADMIN_OVERRIDE",
	}, hdrA)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /v1/employer/dispute-policy esperado 200, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	// 6. RBAC: crear supervisor acotado solo a wp1 y un employee
	supEmail := "sup-" + uuid.NewString()[:6] + "@tenant.test"
	supPass := "SupPass#2026!"
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/users", map[string]any{
		"email":         supEmail,
		"password":      supPass,
		"role":          "supervisor",
		"workplace_ids": []uuid.UUID{wp1.ID},
	}, hdrA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/users supervisor esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	empEmail := "emp-" + uuid.NewString()[:6] + "@tenant.test"
	empPass := "EmpPass#2026!"
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/users", map[string]any{
		"email":       empEmail,
		"password":    empPass,
		"role":        "employee",
		"employee_id": e1.ID,
	}, hdrA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/users employee esperado 201, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	// Login supervisor -> solo debe ver wp1 y e1 (no wp2 ni e2)
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/login", map[string]any{
		"email":       supEmail,
		"password":    supPass,
		"employer_id": empA,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login supervisor: %d", rec.Code)
	}
	var supTok struct{ AccessToken string `json:"access_token"` }
	decodeJSON(t, rec, &supTok)
	supHdr := map[string]string{"Authorization": "Bearer " + supTok.AccessToken}

	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/employees", nil, supHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("supervisor GET /v1/employees esperado 200, obtenido %d", rec.Code)
	}
	var supEmps struct{ Items []struct{ ID uuid.UUID `json:"id"` } `json:"items"` }
	decodeJSON(t, rec, &supEmps)
	if len(supEmps.Items) != 1 || supEmps.Items[0].ID != e1.ID {
		t.Fatalf("supervisor solo debe ver empleados de wp1: %+v", supEmps.Items)
	}
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/employees/"+e2.ID.String(), nil, supHdr)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("supervisor accediendo empleado de wp2 esperado 403, obtenido %d", rec.Code)
	}

	// Login employee -> puede leer /v1/incident-types, NO puede crear workplaces ni leer /v1/employees
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/auth/login", map[string]any{
		"email":       empEmail,
		"password":    empPass,
		"employer_id": empA,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login employee: %d", rec.Code)
	}
	var empTok struct{ AccessToken string `json:"access_token"` }
	decodeJSON(t, rec, &empTok)
	empHdr := map[string]string{"Authorization": "Bearer " + empTok.AccessToken}

	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/incident-types", nil, empHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("employee GET /v1/incident-types esperado 200, obtenido %d", rec.Code)
	}
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/workplaces", map[string]any{
		"name":     "No permitido",
		"timezone": "America/Cancun",
	}, empHdr)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("employee POST /v1/workplaces esperado 403, obtenido %d", rec.Code)
	}

	// 7. Aislamiento RLS entre tenants: Tenant B no ve recursos de Tenant A
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/workplaces/"+wp1.ID.String(), nil, hdrB)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("Tenant B leyendo workplace de Tenant A esperado 404, obtenido %d", rec.Code)
	}
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/employees/"+e1.ID.String(), nil, hdrB)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("Tenant B leyendo employee de Tenant A esperado 404, obtenido %d", rec.Code)
	}

	// 8. SUS-02: Tenant A suspendido -> lecturas 200, escrituras operativas 403 TENANT_SUSPENDED
	rec = doJSON(t, srv.Handler(), http.MethodPatch, "/v1/platform/employers/"+empA.String(), map[string]any{
		"status": "SUSPENDED",
		"reason": "Prueba de solo lectura en suspensión",
	}, saHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("suspend tenant A: %d", rec.Code)
	}

	rec = doJSON(t, srv.Handler(), http.MethodGet, "/v1/employees", nil, hdrA)
	if rec.Code != http.StatusOK {
		t.Fatalf("SUSPENDED GET /v1/employees esperado 200, obtenido %d", rec.Code)
	}
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/v1/workplaces", map[string]any{
		"name":     "Bloqueado",
		"timezone": "America/Cancun",
	}, hdrA)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("SUS-02 POST /v1/workplaces esperado 403, obtenido %d", rec.Code)
	}
	var prob map[string]any
	decodeJSON(t, rec, &prob)
	if prob["code"] != httpapi.CodeTenantSuspended {
		t.Fatalf("SUS-02 code esperado TENANT_SUSPENDED, obtenido %v", prob["code"])
	}

	// 9. Verificar que todas las mutaciones quedaron registradas en audit_log del tenant A
	var auditCount int
	err = db.WithTenantTx(context.Background(), pool, empA, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM audit_log WHERE employer_id = $1 AND actor_type = 'USER'", empA).Scan(&auditCount)
	})
	if err != nil {
		t.Fatalf("contando audit_log: %v", err)
	}
	if auditCount < 10 {
		t.Fatalf("se esperaban al menos 10 entradas en audit_log del tenant A, obtenidas %d", auditCount)
	}
}
