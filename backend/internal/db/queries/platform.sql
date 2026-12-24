-- name: CountSuperAdmins :one
SELECT count(*)::bigint
FROM users
WHERE role = 'super_admin'
  AND employer_id IS NULL;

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
  status,
  created_by_user_id
) VALUES (
  $1,
  $2,
  $3,
  $4,
  $5,
  'ACTIVE',
  $6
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
