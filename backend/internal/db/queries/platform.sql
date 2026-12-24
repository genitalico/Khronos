-- name: CountSuperAdmins :one
SELECT count(*)::bigint
FROM users
WHERE employer_id IS NULL
  AND role = 'super_admin';

-- name: GetSuperAdminByEmail :one
SELECT id, employer_id, employee_id, email, password_hash, role, invited_by_user_id, auth_mechanism, active, created_at
FROM users
WHERE employer_id IS NULL
  AND lower(email) = lower($1)
LIMIT 1;

-- name: CreateSuperAdmin :one
INSERT INTO users (
  id,
  employer_id,
  email,
  password_hash,
  role,
  auth_mechanism,
  active
) VALUES (
  $1,
  NULL,
  $2,
  $3,
  'super_admin',
  'PASSWORD',
  true
)
RETURNING id, employer_id, employee_id, email, password_hash, role, invited_by_user_id, auth_mechanism, active, created_at;

-- name: CreateEmployer :one
INSERT INTO employers (
  id,
  legal_name,
  rfc,
  employer_registration,
  size_band,
  retention_active_months,
  retention_after_termination_months,
  geolocation_enabled,
  status,
  created_by_user_id
) VALUES (
  $1,
  $2,
  $3,
  $4,
  $5,
  $6,
  $7,
  $8,
  'ACTIVE',
  $9
)
RETURNING id, legal_name, rfc, employer_registration, size_band,
          retention_active_months, retention_after_termination_months,
          geolocation_enabled, status, status_reason, status_changed_at_utc,
          created_by_user_id, created_at, updated_at;

-- name: GetEmployerByID :one
SELECT id, legal_name, rfc, employer_registration, size_band,
       retention_active_months, retention_after_termination_months,
       geolocation_enabled, status, status_reason, status_changed_at_utc,
       created_by_user_id, created_at, updated_at
FROM employers
WHERE id = $1
LIMIT 1;

-- name: UpdateEmployerPlatform :one
UPDATE employers
SET legal_name = $2,
    rfc = $3,
    employer_registration = $4,
    size_band = $5,
    retention_active_months = $6,
    retention_after_termination_months = $7,
    geolocation_enabled = $8,
    status = $9,
    status_reason = $10,
    status_changed_at_utc = $11,
    updated_at = $12
WHERE id = $1
RETURNING id, legal_name, rfc, employer_registration, size_band,
          retention_active_months, retention_after_termination_months,
          geolocation_enabled, status, status_reason, status_changed_at_utc,
          created_by_user_id, created_at, updated_at;

-- name: ListEmployersPlatform :many
SELECT id, legal_name, rfc, employer_registration, size_band,
       retention_active_months, retention_after_termination_months,
       geolocation_enabled, status, status_reason, status_changed_at_utc,
       created_by_user_id, created_at, updated_at
FROM employers
WHERE (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('rfc')::text IS NULL OR upper(rfc) = upper(sqlc.narg('rfc')::text))
  AND (sqlc.narg('legal_name')::text IS NULL OR legal_name ILIKE '%' || sqlc.narg('legal_name')::text || '%')
  AND (sqlc.narg('q')::text IS NULL OR legal_name ILIKE '%' || sqlc.narg('q')::text || '%' OR COALESCE(rfc, '') ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (sqlc.narg('cursor_id')::uuid IS NULL OR id > sqlc.narg('cursor_id')::uuid)
ORDER BY id ASC
LIMIT $1;

-- name: InitLedgerHead :exec
INSERT INTO ledger_heads (employer_id, last_seq_no, last_hash)
VALUES ($1, 0, $2);

-- name: InitEmployerDisputePolicy :exec
INSERT INTO employer_dispute_policies (
  employer_id,
  window_days,
  day_count,
  approver_roles,
  late_policy
) VALUES (
  $1,
  15,
  'CALENDAR',
  ARRAY['hr_reviewer', 'employer_admin']::text[],
  'ALLOW_FLAGGED'
);

-- name: InsertSystemIncidentType :exec
INSERT INTO incident_types (id, employer_id, code, name, is_system, active)
VALUES ($1, $2, $3, $4, true, true);

-- name: CreateEmployerAdminUser :one
INSERT INTO users (
  id,
  employer_id,
  email,
  password_hash,
  role,
  invited_by_user_id,
  auth_mechanism,
  active
) VALUES (
  $1,
  $2,
  $3,
  $4,
  'employer_admin',
  $5,
  'PASSWORD',
  $6
)
RETURNING id, employer_id, employee_id, email, password_hash, role, invited_by_user_id, auth_mechanism, active, created_at;

-- name: ListEmployerAdmins :many
SELECT id, employer_id, employee_id, email, password_hash, role, invited_by_user_id, auth_mechanism, active, created_at
FROM users
WHERE employer_id = $1
  AND role = 'employer_admin'
ORDER BY created_at ASC, id ASC;

-- name: GetEmployerAdminByID :one
SELECT id, employer_id, employee_id, email, password_hash, role, invited_by_user_id, auth_mechanism, active, created_at
FROM users
WHERE employer_id = $1
  AND id = $2
  AND role = 'employer_admin'
LIMIT 1;

-- name: UpdateEmployerAdminActive :one
UPDATE users
SET active = $3
WHERE employer_id = $1
  AND id = $2
  AND role = 'employer_admin'
RETURNING id, employer_id, employee_id, email, password_hash, role, invited_by_user_id, auth_mechanism, active, created_at;

-- name: GetEmployerMetrics :one
SELECT
  (SELECT count(*)::bigint FROM workplaces w WHERE w.employer_id = $1) AS workplaces_count,
  (SELECT count(*)::bigint FROM employees e WHERE e.employer_id = $1 AND e.terminated_on IS NULL) AS employees_active_count,
  (SELECT count(*)::bigint FROM employees e WHERE e.employer_id = $1) AS employees_total_count,
  (SELECT count(*)::bigint FROM users u WHERE u.employer_id = $1 AND u.role = 'employer_admin' AND u.active = true) AS employer_admins_active_count,
  (SELECT max(ae.recorded_at_utc) FROM attendance_events ae WHERE ae.employer_id = $1) AS last_event_recorded_at_utc,
  (SELECT count(*)::bigint FROM employees e WHERE e.employer_id = $1 AND e.retention_eligible_at IS NOT NULL AND e.retention_eligible_at <= CURRENT_DATE) AS retention_eligible_employees_count;

-- name: InsertPlatformAuditLog :one
INSERT INTO platform_audit_log (
  id,
  actor_user_id,
  actor_type,
  action,
  target_employer_id,
  target_user_id,
  reason,
  metadata,
  request_id,
  created_at_utc
) VALUES (
  $1,
  $2,
  $3,
  $4,
  $5,
  $6,
  $7,
  $8,
  $9,
  $10
)
RETURNING id, actor_user_id, actor_type, action, target_employer_id, target_user_id,
          reason, metadata, request_id, ip, created_at_utc;

-- name: ListPlatformAuditLogs :many
SELECT id, actor_user_id, actor_type, action, target_employer_id, target_user_id,
       reason, metadata, request_id, ip, created_at_utc
FROM platform_audit_log
ORDER BY created_at_utc DESC
LIMIT $1;

-- name: FilterPlatformAuditLogs :many
SELECT id, actor_user_id, actor_type, action, target_employer_id, target_user_id,
       reason, metadata, request_id, ip, created_at_utc
FROM platform_audit_log
WHERE (sqlc.narg('actor_user_id')::uuid IS NULL OR actor_user_id = sqlc.narg('actor_user_id')::uuid)
  AND (sqlc.narg('action')::text IS NULL OR action = sqlc.narg('action')::text)
  AND (sqlc.narg('target_employer_id')::uuid IS NULL OR target_employer_id = sqlc.narg('target_employer_id')::uuid)
  AND (sqlc.narg('date_from')::timestamptz IS NULL OR created_at_utc >= sqlc.narg('date_from')::timestamptz)
  AND (sqlc.narg('date_to')::timestamptz IS NULL OR created_at_utc <= sqlc.narg('date_to')::timestamptz)
ORDER BY created_at_utc DESC, id DESC
LIMIT $1
OFFSET $2;

-- name: InsertTenantAuditLog :one
INSERT INTO audit_log (
  id,
  employer_id,
  actor_type,
  actor_id,
  action,
  entity_type,
  entity_id,
  before_value,
  after_value,
  request_id,
  occurred_at_utc
) VALUES (
  $1,
  $2,
  $3,
  $4,
  $5,
  $6,
  $7,
  $8,
  $9,
  $10,
  $11
)
RETURNING id, employer_id, actor_type, actor_id, action, entity_type, entity_id,
          before_value, after_value, request_id, ip, occurred_at_utc;

-- name: ListTenantAuditLogs :many
SELECT id, employer_id, actor_type, actor_id, action, entity_type, entity_id,
       before_value, after_value, request_id, ip, occurred_at_utc
FROM audit_log
WHERE employer_id = $1
ORDER BY occurred_at_utc DESC, id DESC
LIMIT $2
OFFSET $3;

-- name: ListSupportAttendanceEvents :many
SELECT id, employer_id, seq_no, employee_id, workplace_id, event_type, modality, source,
       occurred_at_utc, recorded_at_utc, requires_review, review_reasons, actor_type, actor_id
FROM attendance_events
WHERE employer_id = $1
ORDER BY occurred_at_utc ASC, id ASC
LIMIT $2
OFFSET $3;

-- name: RevokeAllEmployerRefreshSessions :exec
UPDATE refresh_sessions
SET revoked_at = $2
WHERE employer_id = $1
  AND revoked_at IS NULL;
