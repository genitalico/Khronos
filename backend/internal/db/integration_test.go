//go:build integration

package db_test

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/auth"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/internal/db/sqlc"
	"gitlab.80bits.com/grokbot/registro-jornada-laboral/backend/migrations"
)

var (
	ownerURL    string
	appURL      string
	platformURL string
	readonlyURL string

	ownerPool    *pgxpool.Pool
	appPool      *pgxpool.Pool
	platformPool *pgxpool.Pool
	readonlyPool *pgxpool.Pool
)

func TestMain(m *testing.M) {
	ownerURL = envOrDefault("KHRONOS_TEST_OWNER_DATABASE_URL", "postgres://khronos_owner:khronos_owner_dev@127.0.0.1:5432/khronos_test?sslmode=disable")
	appURL = envOrDefault("KHRONOS_TEST_APP_DATABASE_URL", "postgres://khronos_app:khronos_app_dev@127.0.0.1:5432/khronos_test?sslmode=disable")
	platformURL = envOrDefault("KHRONOS_TEST_PLATFORM_DATABASE_URL", "postgres://khronos_platform:khronos_platform_dev@127.0.0.1:5432/khronos_test?sslmode=disable")
	readonlyURL = envOrDefault("KHRONOS_TEST_READONLY_DATABASE_URL", "postgres://khronos_readonly:khronos_readonly_dev@127.0.0.1:5432/khronos_test?sslmode=disable")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := resetAndMigrate(ctx, ownerURL); err != nil {
		fmt.Fprintf(os.Stderr, "error preparando khronos_test: %v\n", err)
		os.Exit(1)
	}

	var err error
	if ownerPool, err = db.NewPool(ctx, ownerURL); err != nil {
		fmt.Fprintf(os.Stderr, "error conectando ownerPool: %v\n", err)
		os.Exit(1)
	}
	if appPool, err = db.NewPool(ctx, appURL); err != nil {
		fmt.Fprintf(os.Stderr, "error conectando appPool: %v\n", err)
		os.Exit(1)
	}
	if platformPool, err = db.NewPool(ctx, platformURL); err != nil {
		fmt.Fprintf(os.Stderr, "error conectando platformPool: %v\n", err)
		os.Exit(1)
	}
	if readonlyPool, err = db.NewPool(ctx, readonlyURL); err != nil {
		fmt.Fprintf(os.Stderr, "error conectando readonlyPool: %v\n", err)
		os.Exit(1)
	}

	code := m.Run()

	readonlyPool.Close()
	platformPool.Close()
	appPool.Close()
	ownerPool.Close()

	os.Exit(code)
}

func resetAndMigrate(ctx context.Context, dbURL string) error {
	sqlDB, err := sql.Open("pgx", dbURL)
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		return err
	}
	if _, err := provider.DownTo(ctx, 0); err != nil {
		return fmt.Errorf("goose down-to 0: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("goose up: %w", err)
	}
	return nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func mustUUIDv7(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid.NewV7() falló: %v", err)
	}
	return id
}

func TestSchemaAll27TablesAndRLSRoleAttributes(t *testing.T) {
	ctx := context.Background()

	expectedTables := []string{
		"attendance_adjustments",
		"attendance_events",
		"audit_log",
		"devices",
		"dispute_events",
		"disputes",
		"employee_agreements",
		"employees",
		"employer_dispute_policies",
		"employers",
		"export_batches",
		"export_files",
		"export_signatures",
		"holidays",
		"idempotency_keys",
		"incident_types",
		"incidents",
		"ledger_heads",
		"platform_audit_log",
		"refresh_sessions",
		"shift_policies",
		"signing_keys",
		"timestamp_seals",
		"user_scopes",
		"users",
		"workday_summaries",
		"workplaces",
	}

	rows, err := ownerPool.Query(ctx, `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = 'public'
		  AND table_type = 'BASE TABLE'
		  AND table_name <> 'goose_db_version'
		ORDER BY table_name
	`)
	if err != nil {
		t.Fatalf("error listando tablas: %v", err)
	}
	defer rows.Close()

	var gotTables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("error leyendo nombre de tabla: %v", err)
		}
		gotTables = append(gotTables, name)
	}
	if len(gotTables) != 27 {
		t.Fatalf("se esperaban 27 tablas, encontradas %d: %v", len(gotTables), gotTables)
	}
	for i, exp := range expectedTables {
		if gotTables[i] != exp {
			t.Fatalf("tabla en posición %d: esperada %q, obtenida %q", i, exp, gotTables[i])
		}
	}

	var colCount int
	if err := ownerPool.QueryRow(ctx, `
		SELECT count(*)
		FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND table_name <> 'goose_db_version'
	`).Scan(&colCount); err != nil {
		t.Fatalf("error contando columnas: %v", err)
	}
	if colCount != 286 {
		t.Fatalf("se esperaban 286 columnas según docs/base-de-datos.md, obtenidas %d", colCount)
	}

	// Verificar ENABLE + FORCE ROW LEVEL SECURITY en las 27 tablas
	var rlsMissing int
	if err := ownerPool.QueryRow(ctx, `
		SELECT count(*)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public'
		  AND c.relkind = 'r'
		  AND c.relname <> 'goose_db_version'
		  AND (NOT c.relrowsecurity OR NOT c.relforcerowsecurity)
	`).Scan(&rlsMissing); err != nil {
		t.Fatalf("error verificando RLS en pg_class: %v", err)
	}
	if rlsMissing != 0 {
		t.Fatalf("hay %d tablas sin ENABLE + FORCE ROW LEVEL SECURITY", rlsMissing)
	}

	// RLS-06: verificar que khronos_app no es superusuario, no tiene BYPASSRLS y no posee tablas
	var isSuper, bypassRLS bool
	if err := ownerPool.QueryRow(ctx, `
		SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = 'khronos_app'
	`).Scan(&isSuper, &bypassRLS); err != nil {
		t.Fatalf("error consultando pg_roles para khronos_app: %v", err)
	}
	if isSuper || bypassRLS {
		t.Fatalf("khronos_app no debe tener SUPERUSER ni BYPASSRLS (super=%v bypassrls=%v)", isSuper, bypassRLS)
	}

	var ownedByApp int
	if err := ownerPool.QueryRow(ctx, `
		SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tableowner = 'khronos_app'
	`).Scan(&ownedByApp); err != nil {
		t.Fatalf("error consultando pg_tables: %v", err)
	}
	if ownedByApp != 0 {
		t.Fatalf("khronos_app no debe ser dueño de ninguna tabla, posee %d", ownedByApp)
	}
}

func TestBootstrapSuperAdminIdempotent(t *testing.T) {
	ctx := context.Background()

	// Limpiar estado antes de probar bootstrap (solo es el primer test que inserta super_admin)
	email := "bootstrap-admin@khronos.invalid"
	password := "Bootstrap-Clave-Segura-2026!"

	res1, err := db.BootstrapSuperAdmin(ctx, platformPool, email, password)
	if err != nil {
		t.Fatalf("primer BootstrapSuperAdmin() falló: %v", err)
	}
	if !res1.Created {
		t.Fatal("primer BootstrapSuperAdmin() debía crear el super_admin")
	}
	if res1.UserID == uuid.Nil {
		t.Fatal("UserID devuelto es Nil")
	}

	// Verificar usuario y hash Argon2id en platform scope
	err = db.WithPlatformTx(ctx, platformPool, func(ctx context.Context, tx pgx.Tx) error {
		q := sqlc.New(tx)
		u, err := q.GetSuperAdminByEmail(ctx, email)
		if err != nil {
			return fmt.Errorf("GetSuperAdminByEmail: %w", err)
		}
		if u.Role != "super_admin" || u.EmployerID.Valid {
			return fmt.Errorf("usuario inesperado: role=%s employer_id.Valid=%v", u.Role, u.EmployerID.Valid)
		}
		ok, err := auth.VerifyPassword(password, u.PasswordHash.String)
		if err != nil || !ok {
			return fmt.Errorf("VerifyPassword falló: ok=%v err=%v", ok, err)
		}

		logs, err := q.ListPlatformAuditLogs(ctx, 10)
		if err != nil {
			return fmt.Errorf("ListPlatformAuditLogs: %w", err)
		}
		found := false
		for _, l := range logs {
			if l.Action == "super_admin.bootstrap" && l.ActorType == "SYSTEM" && l.TargetUserID.UUID == u.ID {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("no se encontró entrada super_admin.bootstrap en platform_audit_log")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("verificación post-bootstrap falló: %v", err)
	}

	// Segunda ejecución: debe ser idempotente (Created = false)
	res2, err := db.BootstrapSuperAdmin(ctx, platformPool, "otro@khronos.invalid", password)
	if err != nil {
		t.Fatalf("segundo BootstrapSuperAdmin() devolvió error: %v", err)
	}
	if res2.Created {
		t.Fatal("segundo BootstrapSuperAdmin() no debía crear otro super_admin")
	}
}

func TestAppendOnlyAll7TablesAndEmployersNoDelete(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	empID := mustUUIDv7(t)
	wpID := mustUUIDv7(t)
	employeeID := mustUUIDv7(t)
	eventID := mustUUIDv7(t)
	disputeID := mustUUIDv7(t)
	disputeEventID := mustUUIDv7(t)
	adjustmentID := mustUUIDv7(t)
	exportBatchID := mustUUIDv7(t)
	exportSigID := mustUUIDv7(t)
	sealID := mustUUIDv7(t)
	auditID := mustUUIDv7(t)
	platformAuditID := mustUUIDv7(t)

	genesis := bytes.Repeat([]byte{0x00}, 32)
	hash1 := bytes.Repeat([]byte{0x11}, 32)
	hash2 := bytes.Repeat([]byte{0x22}, 32)

	// 1. Crear employer y registro en platform_audit_log en alcance platform
	err := db.WithPlatformTx(ctx, platformPool, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO employers (id, legal_name, rfc, status)
			VALUES ($1, 'Empresa Inmutable SA', 'EIM260101AAA', 'ACTIVE')
		`, empID); err != nil {
			return fmt.Errorf("insert employer: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO platform_audit_log (id, actor_type, action, target_employer_id, created_at_utc)
			VALUES ($1, 'SYSTEM', 'tenant.create', $2, $3)
		`, platformAuditID, empID, now); err != nil {
			return fmt.Errorf("insert platform_audit_log: %w", err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed platform falló: %v", err)
	}

	// 2. Poblar las 6 tablas append-only de tenant
	err = db.WithTenantTx(ctx, appPool, empID, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO workplaces (id, employer_id, name, timezone)
			VALUES ($1, $2, 'Matriz', 'America/Mexico_City')
		`, wpID, empID); err != nil {
			return fmt.Errorf("insert workplace: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO employees (id, employer_id, workplace_id, full_name, curp, position)
			VALUES ($1, $2, $3, 'Persona Prueba', 'ABCD900101HDFRRL01', 'Analista')
		`, employeeID, empID, wpID); err != nil {
			return fmt.Errorf("insert employee: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO attendance_events (
				id, employer_id, seq_no, employee_id, workplace_id,
				event_type, modality, source, occurred_at_utc, recorded_at_utc,
				idempotency_key, actor_type, actor_id, prev_hash, event_hash
			) VALUES (
				$1, $2, 1, $3, $4,
				'CLOCK_IN', 'ONSITE', 'ONLINE', $5, $5,
				'idem-inv-01', 'EMPLOYEE', $3, $6, $7
			)
		`, eventID, empID, employeeID, wpID, now, genesis, hash1); err != nil {
			return fmt.Errorf("insert attendance_events: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO disputes (
				id, employer_id, employee_id, attendance_event_id, reason,
				submitted_at_utc, deadline_date
			) VALUES ($1, $2, $3, $4, 'Aclaración de prueba', $5, '2026-12-31')
		`, disputeID, empID, employeeID, eventID, now); err != nil {
			return fmt.Errorf("insert disputes: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO dispute_events (
				id, employer_id, dispute_id, from_status, to_status,
				actor_type, actor_id, occurred_at_utc
			) VALUES ($1, $2, $3, NULL, 'OPEN', 'EMPLOYEE', $4, $5)
		`, disputeEventID, empID, disputeID, employeeID, now); err != nil {
			return fmt.Errorf("insert dispute_events: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO attendance_adjustments (
				id, employer_id, employee_id, target_event_id, adjustment_kind,
				work_date, reason, dispute_id, actor_type, actor_id,
				recorded_at_utc, seq_no, prev_hash, adjustment_hash
			) VALUES (
				$1, $2, $3, $4, 'MODIFY_TIME',
				'2026-12-23', 'Ajuste de prueba', $5, 'USER', $3,
				$6, 2, $7, $8
			)
		`, adjustmentID, empID, employeeID, eventID, disputeID, now, hash1, hash2); err != nil {
			return fmt.Errorf("insert attendance_adjustments: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO export_batches (
				id, employer_id, date_from, date_to, formats, status,
				requested_by, requested_at_utc
			) VALUES ($1, $2, '2026-12-01', '2026-12-23', '{pdf,json}', 'READY', $3, $4)
		`, exportBatchID, empID, employeeID, now); err != nil {
			return fmt.Errorf("insert export_batches: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO export_signatures (
				id, employer_id, export_batch_id, key_id, signature, signed_at_utc
			) VALUES ($1, $2, $3, 'key-1', $4, $5)
		`, exportSigID, empID, exportBatchID, hash1, now); err != nil {
			return fmt.Errorf("insert export_signatures: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO timestamp_seals (
				id, employer_id, seq_from, seq_to, head_hash, sealed_at_utc, method
			) VALUES ($1, $2, 1, 2, $3, $4, 'LOCAL_ED25519')
		`, sealID, empID, hash2, now); err != nil {
			return fmt.Errorf("insert timestamp_seals: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_log (
				id, employer_id, actor_type, actor_id, action, occurred_at_utc
			) VALUES ($1, $2, 'SYSTEM', $3, 'test.event', $4)
		`, auditID, empID, employeeID, now); err != nil {
			return fmt.Errorf("insert audit_log: %w", err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed tenant falló: %v", err)
	}

	// 3. INV-01, INV-02, INV-04: UPDATE y DELETE deben fallar en las 7 tablas append-only
	// tanto con khronos_app (permisos + trigger) como con khronos_owner (trigger khronos_forbid_mutation)
	type mutationCase struct {
		table     string
		updateSQL string
		deleteSQL string
		id        uuid.UUID
		platform  bool
	}
	cases := []mutationCase{
		{"attendance_events", "UPDATE attendance_events SET source = 'KIOSK' WHERE id = $1", "DELETE FROM attendance_events WHERE id = $1", eventID, false},
		{"attendance_adjustments", "UPDATE attendance_adjustments SET reason = 'alterado' WHERE id = $1", "DELETE FROM attendance_adjustments WHERE id = $1", adjustmentID, false},
		{"dispute_events", "UPDATE dispute_events SET comment = 'alterado' WHERE id = $1", "DELETE FROM dispute_events WHERE id = $1", disputeEventID, false},
		{"export_signatures", "UPDATE export_signatures SET key_id = 'otro' WHERE id = $1", "DELETE FROM export_signatures WHERE id = $1", exportSigID, false},
		{"timestamp_seals", "UPDATE timestamp_seals SET tsa_url = 'https://bad' WHERE id = $1", "DELETE FROM timestamp_seals WHERE id = $1", sealID, false},
		{"audit_log", "UPDATE audit_log SET action = 'alterado' WHERE id = $1", "DELETE FROM audit_log WHERE id = $1", auditID, false},
		{"platform_audit_log", "UPDATE platform_audit_log SET action = 'alterado' WHERE id = $1", "DELETE FROM platform_audit_log WHERE id = $1", platformAuditID, true},
	}

	for _, tc := range cases {
		for _, role := range []struct {
			name string
			pool *pgxpool.Pool
		}{
			{"khronos_app", appPool},
			{"khronos_owner", ownerPool},
		} {
			runTx := func(sqlStmt string) error {
				if tc.platform {
					return db.WithPlatformTx(ctx, role.pool, func(ctx context.Context, tx pgx.Tx) error {
						_, err := tx.Exec(ctx, sqlStmt, tc.id)
						return err
					})
				}
				return db.WithTenantTx(ctx, role.pool, empID, func(ctx context.Context, tx pgx.Tx) error {
					_, err := tx.Exec(ctx, sqlStmt, tc.id)
					return err
				})
			}

			if err := runTx(tc.updateSQL); err == nil {
				t.Fatalf("%s con %s: UPDATE debía fallar en tabla append-only", tc.table, role.name)
			}
			if err := runTx(tc.deleteSQL); err == nil {
				t.Fatalf("%s con %s: DELETE debía fallar en tabla append-only", tc.table, role.name)
			}
		}
	}

	// INV-03: TRUNCATE attendance_events debe fallar incluso para khronos_owner
	if _, err := ownerPool.Exec(ctx, "TRUNCATE attendance_events"); err == nil {
		t.Fatal("TRUNCATE attendance_events debía fallar")
	}

	// INV-05: DELETE de employers y employees debe fallar
	if err := db.WithPlatformTx(ctx, ownerPool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "DELETE FROM employers WHERE id = $1", empID)
		return err
	}); err == nil {
		t.Fatal("DELETE FROM employers debía fallar incluso con khronos_owner")
	}
	if err := db.WithTenantTx(ctx, appPool, empID, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "DELETE FROM employees WHERE id = $1", employeeID)
		return err
	}); err == nil {
		t.Fatal("DELETE FROM employees debía fallar para khronos_app")
	}

	// INV-06: tras intentos fallidos, la fila original y su event_hash siguen intactos
	var gotHash []byte
	if err := db.WithTenantTx(ctx, appPool, empID, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT event_hash FROM attendance_events WHERE id = $1", eventID).Scan(&gotHash)
	}); err != nil {
		t.Fatalf("error leyendo attendance_events tras intentos fallidos: %v", err)
	}
	if !bytes.Equal(gotHash, hash1) {
		t.Fatal("event_hash cambió tras intentos de mutación fallidos")
	}
}

func TestRLSIsolationAndPlatformScope(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	empA := mustUUIDv7(t)
	empB := mustUUIDv7(t)
	wpA := mustUUIDv7(t)
	wpB := mustUUIDv7(t)
	eeA := mustUUIDv7(t)
	eeB := mustUUIDv7(t)
	evA := mustUUIDv7(t)
	evB := mustUUIDv7(t)

	genesis := bytes.Repeat([]byte{0x00}, 32)
	hashA := bytes.Repeat([]byte{0xAA}, 32)
	hashB := bytes.Repeat([]byte{0xBB}, 32)

	// Crear Tenant A y Tenant B con khronos_app en alcance platform
	err := db.WithPlatformTx(ctx, appPool, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO employers (id, legal_name, rfc, status)
			VALUES ($1, 'Tenant A SA', 'TNA260101AAA', 'ACTIVE'),
			       ($2, 'Tenant B SA', 'TNB260101BBB', 'ACTIVE')
		`, empA, empB); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("error creando tenants A y B: %v", err)
	}

	seedTenant := func(empID, wpID, eeID, evID uuid.UUID, curp string, h []byte) {
		t.Helper()
		err := db.WithTenantTx(ctx, appPool, empID, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `
				INSERT INTO workplaces (id, employer_id, name, timezone)
				VALUES ($1, $2, 'Sede', 'America/Cancun')
			`, wpID, empID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO employees (id, employer_id, workplace_id, full_name, curp, position)
				VALUES ($1, $2, $3, 'Trabajador', $4, 'Operador')
			`, eeID, empID, wpID, curp); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO attendance_events (
					id, employer_id, seq_no, employee_id, workplace_id,
					event_type, modality, source, occurred_at_utc, recorded_at_utc,
					idempotency_key, actor_type, actor_id, prev_hash, event_hash
				) VALUES (
					$1, $2, 1, $3, $4,
					'CLOCK_IN', 'ONSITE', 'ONLINE', $5, $5,
					'idem-rls', 'EMPLOYEE', $3, $6, $7
				)
			`, evID, empID, eeID, wpID, now, genesis, h); err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			t.Fatalf("seedTenant(%s) falló: %v", empID, err)
		}
	}

	seedTenant(empA, wpA, eeA, evA, "AAAA900101HDFRRL01", hashA)
	seedTenant(empB, wpB, eeB, evB, "BBBB900101HDFRRL02", hashB)

	// RLS-01 y RLS-02: en A sin WHERE solo se ven filas de A
	err = db.WithTenantTx(ctx, appPool, empA, func(ctx context.Context, tx pgx.Tx) error {
		var countEv, countEe, countWp int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM attendance_events").Scan(&countEv); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM employees").Scan(&countEe); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM workplaces").Scan(&countWp); err != nil {
			return err
		}
		if countEv != 1 || countEe != 1 || countWp != 1 {
			return fmt.Errorf("conteos inesperados en tenant A: ev=%d ee=%d wp=%d", countEv, countEe, countWp)
		}

		// RLS-04: UPDATE a empleado de B desde A afecta 0 filas
		tag, err := tx.Exec(ctx, "UPDATE employees SET position = 'Hackeado' WHERE id = $1", eeB)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			return fmt.Errorf("RLS-04 violado: UPDATE a tenant B afectó %d filas", tag.RowsAffected())
		}

		// RLS-12: rol de tenant ve 0 filas en platform_audit_log y 0 super_admin en users
		var pAuditCount, saCount int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM platform_audit_log").Scan(&pAuditCount); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM users WHERE role = 'super_admin'").Scan(&saCount); err != nil {
			return err
		}
		if pAuditCount != 0 || saCount != 0 {
			return fmt.Errorf("RLS-12 violado: platform_audit_log=%d super_admin=%d", pAuditCount, saCount)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RLS-01/02/04/12 falló: %v", err)
	}

	// RLS-03: insertar con employer_id = B estando en A debe fallar por WITH CHECK
	err = db.WithTenantTx(ctx, appPool, empA, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO workplaces (id, employer_id, name, timezone)
			VALUES ($1, $2, 'Intruso', 'America/Cancun')
		`, mustUUIDv7(t), empB)
		return err
	})
	if err == nil {
		t.Fatal("RLS-03 violado: se permitió insertar fila de tenant B desde contexto de tenant A")
	}

	// RLS-05: sin fijar app.current_scope ni app.current_employer_id -> 0 filas visibles e inserción rechazada
	txNoScope, err := appPool.Begin(ctx)
	if err != nil {
		t.Fatalf("error iniciando transacción sin scope: %v", err)
	}
	for _, tbl := range []string{"attendance_events", "employees", "employers", "platform_audit_log", "users"} {
		var c int
		if err := txNoScope.QueryRow(ctx, "SELECT count(*) FROM "+tbl).Scan(&c); err != nil {
			_ = txNoScope.Rollback(ctx)
			t.Fatalf("error consultando %s sin scope: %v", tbl, err)
		}
		if c != 0 {
			_ = txNoScope.Rollback(ctx)
			t.Fatalf("RLS-05 violado: %s devolvió %d filas sin scope", tbl, c)
		}
	}
	_ = txNoScope.Rollback(ctx)

	// RLS-07: reutilizar la misma conexión física (MaxConns=1) de A a B no filtra datos de A
	singleCfg, err := pgxpool.ParseConfig(appURL)
	if err != nil {
		t.Fatalf("ParseConfig falló: %v", err)
	}
	singleCfg.MaxConns = 1
	singlePool, err := pgxpool.NewWithConfig(ctx, singleCfg)
	if err != nil {
		t.Fatalf("singlePool falló: %v", err)
	}
	defer singlePool.Close()

	_ = db.WithTenantTx(ctx, singlePool, empA, func(ctx context.Context, tx pgx.Tx) error {
		var id uuid.UUID
		return tx.QueryRow(ctx, "SELECT id FROM attendance_events LIMIT 1").Scan(&id)
	})
	err = db.WithTenantTx(ctx, singlePool, empB, func(ctx context.Context, tx pgx.Tx) error {
		var id uuid.UUID
		if err := tx.QueryRow(ctx, "SELECT id FROM attendance_events LIMIT 1").Scan(&id); err != nil {
			return err
		}
		if id != evB {
			return fmt.Errorf("RLS-07 violado: se obtuvo evento %s en vez de %s", id, evB)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RLS-07 falló: %v", err)
	}

	// RLS-09: scope = 'platform' sin employer_id ve 0 filas de tablas de tenant
	err = db.WithPlatformTx(ctx, appPool, func(ctx context.Context, tx pgx.Tx) error {
		for _, tbl := range []string{"attendance_events", "workday_summaries", "disputes", "employees"} {
			var c int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+tbl).Scan(&c); err != nil {
				return err
			}
			if c != 0 {
				return fmt.Errorf("RLS-09 violado: %s devolvió %d filas en scope platform sin employer_id", tbl, c)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RLS-09 falló: %v", err)
	}

	// RLS-10: vista de soporte de A ve solo filas de A y es READ ONLY
	err = db.WithSupportReadOnlyTx(ctx, appPool, empA, func(ctx context.Context, tx pgx.Tx) error {
		var id uuid.UUID
		if err := tx.QueryRow(ctx, "SELECT id FROM attendance_events").Scan(&id); err != nil {
			return err
		}
		if id != evA {
			return fmt.Errorf("RLS-10 violado: esperado %s, obtenido %s", evA, id)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RLS-10 lectura falló: %v", err)
	}
	err = db.WithSupportReadOnlyTx(ctx, appPool, empA, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE employers SET geolocation_enabled = true WHERE id = $1", empA)
		return err
	})
	if err == nil {
		t.Fatal("RLS-10 violado: vista de soporte permitió escritura en transacción READ ONLY")
	}

	// RLS-13: tenant no puede cambiar status de employers, pero sí geolocation_enabled; platform sí puede cambiar status
	err = db.WithTenantTx(ctx, appPool, empA, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE employers SET status = 'SUSPENDED', status_reason = 'no permitido' WHERE id = $1", empA)
		return err
	})
	if err == nil {
		t.Fatal("RLS-13 violado: tenant pudo modificar employers.status")
	}
	err = db.WithTenantTx(ctx, appPool, empA, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE employers SET geolocation_enabled = true WHERE id = $1", empA)
		return err
	})
	if err != nil {
		t.Fatalf("tenant debía poder actualizar campos no protegidos de employers: %v", err)
	}
	err = db.WithPlatformTx(ctx, appPool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE employers SET status = 'SUSPENDED', status_reason = 'revisión', status_changed_at_utc = $2 WHERE id = $1", empA, now)
		return err
	})
	if err != nil {
		t.Fatalf("platform debía poder cambiar employers.status: %v", err)
	}

	// RLS-14: users_scope_chk rechaza combinaciones inválidas de (role, employer_id)
	err = db.WithPlatformTx(ctx, appPool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO users (id, employer_id, email, role, auth_mechanism)
			VALUES ($1, $2, 'bad-sa@khronos.invalid', 'super_admin', 'PASSWORD')
		`, mustUUIDv7(t), empA)
		return err
	})
	if err == nil {
		t.Fatal("RLS-14 violado: se permitió super_admin con employer_id no nulo")
	}
	err = db.WithPlatformTx(ctx, appPool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO users (id, employer_id, email, role, auth_mechanism)
			VALUES ($1, NULL, 'bad-ea@khronos.invalid', 'employer_admin', 'PASSWORD')
		`, mustUUIDv7(t))
		return err
	})
	if err == nil {
		t.Fatal("RLS-14 violado: se permitió employer_admin con employer_id nulo")
	}

	// RLS-15: dos super_admin con el mismo correo en distinta capitalización fallan por users_platform_email_uq
	err = db.WithPlatformTx(ctx, appPool, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, employer_id, email, role, auth_mechanism)
			VALUES ($1, NULL, 'Duplicado@Khronos.Invalid', 'super_admin', 'PASSWORD')
		`, mustUUIDv7(t)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO users (id, employer_id, email, role, auth_mechanism)
			VALUES ($1, NULL, 'duplicado@khronos.invalid', 'super_admin', 'PASSWORD')
		`, mustUUIDv7(t))
		return err
	})
	if err == nil {
		t.Fatal("RLS-15 violado: se permitieron dos super_admin con el mismo correo en distinta capitalización")
	}
}
