-- name: GetUserByID :one
SELECT id, employer_id, employee_id, email, password_hash, role, invited_by_user_id, auth_mechanism, active, created_at
FROM users
WHERE id = $1
LIMIT 1;

-- name: GetTenantUserByEmail :one
SELECT id, employer_id, employee_id, email, password_hash, role, invited_by_user_id, auth_mechanism, active, created_at
FROM users
WHERE employer_id = $1
  AND lower(email) = lower($2)
LIMIT 1;

-- name: ListEmployerAdminsByEmail :many
SELECT id, employer_id, employee_id, email, password_hash, role, invited_by_user_id, auth_mechanism, active, created_at
FROM users
WHERE role = 'employer_admin'
  AND lower(email) = lower($1)
LIMIT 2;

-- name: GetEmployerByRFC :one
SELECT id, legal_name, rfc, employer_registration, size_band,
       retention_active_months, retention_after_termination_months,
       geolocation_enabled, status, status_reason, status_changed_at_utc,
       created_by_user_id, created_at, updated_at
FROM employers
WHERE upper(rfc) = upper($1)
LIMIT 1;

-- name: InsertRefreshSession :one
INSERT INTO refresh_sessions (
  id,
  employer_id,
  user_id,
  device_id,
  token_sha256,
  expires_at
) VALUES (
  $1,
  $2,
  $3,
  $4,
  $5,
  $6
)
RETURNING id, employer_id, user_id, device_id, token_sha256, expires_at, revoked_at, created_at;

-- name: GetRefreshSessionByHash :one
SELECT id, employer_id, user_id, device_id, token_sha256, expires_at, revoked_at, created_at
FROM refresh_sessions
WHERE token_sha256 = $1
LIMIT 1;

-- name: RevokeRefreshSession :exec
UPDATE refresh_sessions
SET revoked_at = $2
WHERE id = $1
  AND revoked_at IS NULL;

-- name: RevokeAllUserRefreshSessions :exec
UPDATE refresh_sessions
SET revoked_at = $2
WHERE user_id = $1
  AND revoked_at IS NULL;

-- name: ListUserScopeWorkplaceIDs :many
SELECT workplace_id
FROM user_scopes
WHERE employer_id = $1
  AND user_id = $2
ORDER BY workplace_id;
