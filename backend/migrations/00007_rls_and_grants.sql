-- +goose Up
-- ============================================================================
-- Row-Level Security (RLS) en las 27 tablas (spec 01 §2, §2.1, §4.2, §4.6)
-- ============================================================================

-- 1. employers: lectura/edición del propio tenant; administración global en alcance platform
ALTER TABLE employers ENABLE ROW LEVEL SECURITY;
ALTER TABLE employers FORCE ROW LEVEL SECURITY;

CREATE POLICY employers_select ON employers
  FOR SELECT
  USING (
    id = khronos_current_employer_id()
    OR current_setting('app.current_scope', true) = 'platform'
  );

CREATE POLICY employers_insert ON employers
  FOR INSERT
  WITH CHECK (
    current_setting('app.current_scope', true) = 'platform'
  );

CREATE POLICY employers_update ON employers
  FOR UPDATE
  USING (
    id = khronos_current_employer_id()
    OR current_setting('app.current_scope', true) = 'platform'
  )
  WITH CHECK (
    id = khronos_current_employer_id()
    OR current_setting('app.current_scope', true) = 'platform'
  );

-- 2. platform_audit_log: solo alcance de plataforma
ALTER TABLE platform_audit_log ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_audit_log FORCE ROW LEVEL SECURITY;

CREATE POLICY platform_only ON platform_audit_log
  USING (current_setting('app.current_scope', true) = 'platform')
  WITH CHECK (current_setting('app.current_scope', true) = 'platform');

-- 3. users: aislamiento por tenant y gestión de super_admin / employer_admin en plataforma
ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE users FORCE ROW LEVEL SECURITY;

CREATE POLICY users_scope ON users
  USING (
    employer_id = khronos_current_employer_id()
    OR (
      current_setting('app.current_scope', true) = 'platform'
      AND (employer_id IS NULL OR role = 'employer_admin')
    )
  )
  WITH CHECK (
    employer_id = khronos_current_employer_id()
    OR (
      current_setting('app.current_scope', true) = 'platform'
      AND (role = 'super_admin' OR role = 'employer_admin')
    )
  );

-- 4. refresh_sessions: sesiones de tenant o de super_admin (employer_id IS NULL)
ALTER TABLE refresh_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE refresh_sessions FORCE ROW LEVEL SECURITY;

CREATE POLICY refresh_sessions_scope ON refresh_sessions
  USING (
    employer_id = khronos_current_employer_id()
    OR (current_setting('app.current_scope', true) = 'platform' AND employer_id IS NULL)
  )
  WITH CHECK (
    employer_id = khronos_current_employer_id()
    OR (current_setting('app.current_scope', true) = 'platform' AND employer_id IS NULL)
  );

-- 5. signing_keys: llaves del tenant y llaves públicas del sistema (employer_id IS NULL)
ALTER TABLE signing_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE signing_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY signing_keys_scope ON signing_keys
  USING (
    (khronos_current_employer_id() IS NOT NULL AND (employer_id = khronos_current_employer_id() OR employer_id IS NULL))
    OR current_setting('app.current_scope', true) = 'platform'
  )
  WITH CHECK (
    employer_id = khronos_current_employer_id()
    OR (current_setting('app.current_scope', true) = 'platform' AND employer_id IS NULL)
  );

-- 6. Las 22 tablas de datos de tenant: SIEMPRE exigen app.current_employer_id
-- +goose StatementBegin
DO $$
DECLARE
  tbl text;
  tenant_tables text[] := ARRAY[
    'workplaces',
    'shift_policies',
    'employees',
    'employee_agreements',
    'employer_dispute_policies',
    'holidays',
    'incident_types',
    'incidents',
    'user_scopes',
    'devices',
    'ledger_heads',
    'attendance_events',
    'disputes',
    'dispute_events',
    'attendance_adjustments',
    'workday_summaries',
    'export_batches',
    'export_files',
    'export_signatures',
    'timestamp_seals',
    'audit_log',
    'idempotency_keys'
  ];
BEGIN
  FOREACH tbl IN ARRAY tenant_tables LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', tbl);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', tbl);
    EXECUTE format(
      'CREATE POLICY tenant_isolation ON %I USING (employer_id = khronos_current_employer_id()) WITH CHECK (employer_id = khronos_current_employer_id())',
      tbl
    );
  END LOOP;
END
$$;
-- +goose StatementEnd

-- ============================================================================
-- Permisos de roles de base de datos (spec 01 §2, §3, §4.6)
-- ============================================================================
-- +goose StatementBegin
DO $$
BEGIN
  REVOKE ALL ON ALL TABLES IN SCHEMA public FROM PUBLIC;

  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'khronos_readonly') THEN
    GRANT SELECT ON ALL TABLES IN SCHEMA public TO khronos_readonly;
  END IF;

  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'khronos_app') THEN
    -- Tablas con ciclo de vida sin borrado físico
    GRANT SELECT, INSERT, UPDATE ON
      employers,
      workplaces,
      shift_policies,
      employees,
      employee_agreements,
      employer_dispute_policies,
      incident_types,
      incidents,
      users,
      devices,
      ledger_heads,
      disputes,
      export_batches,
      export_files,
      signing_keys
    TO khronos_app;

    -- Tablas de configuración/proyección/sesión que admiten DELETE
    GRANT SELECT, INSERT, UPDATE, DELETE ON
      holidays,
      user_scopes,
      refresh_sessions,
      workday_summaries,
      idempotency_keys
    TO khronos_app;

    -- Tablas append-only: estrictamente SELECT e INSERT
    GRANT SELECT, INSERT ON
      attendance_events,
      attendance_adjustments,
      dispute_events,
      export_signatures,
      timestamp_seals,
      audit_log,
      platform_audit_log
    TO khronos_app;

    REVOKE UPDATE, DELETE, TRUNCATE ON
      attendance_events,
      attendance_adjustments,
      dispute_events,
      export_signatures,
      timestamp_seals,
      audit_log,
      platform_audit_log
    FROM khronos_app;

    REVOKE DELETE, TRUNCATE ON employers, employees FROM khronos_app;
  END IF;

  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'khronos_platform') THEN
    GRANT SELECT ON ALL TABLES IN SCHEMA public TO khronos_platform;
    GRANT INSERT, UPDATE ON
      employers,
      users,
      refresh_sessions,
      signing_keys,
      employer_dispute_policies,
      incident_types,
      ledger_heads,
      export_batches,
      export_files
    TO khronos_platform;

    GRANT INSERT ON
      platform_audit_log,
      audit_log,
      export_signatures,
      timestamp_seals
    TO khronos_platform;

    REVOKE UPDATE, DELETE, TRUNCATE ON
      attendance_events,
      attendance_adjustments,
      dispute_events,
      export_signatures,
      timestamp_seals,
      audit_log,
      platform_audit_log
    FROM khronos_platform;

    REVOKE DELETE, TRUNCATE ON employers, employees FROM khronos_platform;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE
  tbl text;
  tenant_tables text[] := ARRAY[
    'workplaces',
    'shift_policies',
    'employees',
    'employee_agreements',
    'employer_dispute_policies',
    'holidays',
    'incident_types',
    'incidents',
    'user_scopes',
    'devices',
    'ledger_heads',
    'attendance_events',
    'disputes',
    'dispute_events',
    'attendance_adjustments',
    'workday_summaries',
    'export_batches',
    'export_files',
    'export_signatures',
    'timestamp_seals',
    'audit_log',
    'idempotency_keys'
  ];
BEGIN
  FOREACH tbl IN ARRAY tenant_tables LOOP
    EXECUTE format('DROP POLICY IF EXISTS tenant_isolation ON %I', tbl);
    EXECUTE format('ALTER TABLE %I NO FORCE ROW LEVEL SECURITY', tbl);
    EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', tbl);
  END LOOP;
END
$$;
-- +goose StatementEnd

DROP POLICY IF EXISTS signing_keys_scope ON signing_keys;
ALTER TABLE signing_keys NO FORCE ROW LEVEL SECURITY;
ALTER TABLE signing_keys DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS refresh_sessions_scope ON refresh_sessions;
ALTER TABLE refresh_sessions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE refresh_sessions DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS users_scope ON users;
ALTER TABLE users NO FORCE ROW LEVEL SECURITY;
ALTER TABLE users DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS platform_only ON platform_audit_log;
ALTER TABLE platform_audit_log NO FORCE ROW LEVEL SECURITY;
ALTER TABLE platform_audit_log DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS employers_update ON employers;
DROP POLICY IF EXISTS employers_insert ON employers;
DROP POLICY IF EXISTS employers_select ON employers;
ALTER TABLE employers NO FORCE ROW LEVEL SECURITY;
ALTER TABLE employers DISABLE ROW LEVEL SECURITY;
