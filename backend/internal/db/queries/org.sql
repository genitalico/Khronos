-- name: UpdateEmployerTenant :one
UPDATE employers
SET legal_name = $2,
    employer_registration = $3,
    size_band = $4,
    retention_active_months = $5,
    retention_after_termination_months = $6,
    geolocation_enabled = $7,
    updated_at = $8
WHERE id = $1
RETURNING id, legal_name, rfc, employer_registration, size_band,
          retention_active_months, retention_after_termination_months,
          geolocation_enabled, status, status_reason, status_changed_at_utc,
          created_by_user_id, created_at, updated_at;

-- name: CreateWorkplace :one
INSERT INTO workplaces (
  id,
  employer_id,
  name,
  timezone,
  size_band,
  offline_enabled,
  clock_skew_tolerance_seconds,
  business_day_cutoff
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING id, employer_id, name, timezone, size_band, offline_enabled,
          clock_skew_tolerance_seconds, business_day_cutoff, created_at;

-- name: ListWorkplaces :many
SELECT id, employer_id, name, timezone, size_band, offline_enabled,
       clock_skew_tolerance_seconds, business_day_cutoff, created_at
FROM workplaces
WHERE employer_id = $1
ORDER BY name ASC, id ASC;

-- name: ListWorkplacesByIDs :many
SELECT id, employer_id, name, timezone, size_band, offline_enabled,
       clock_skew_tolerance_seconds, business_day_cutoff, created_at
FROM workplaces
WHERE employer_id = $1
  AND id = ANY($2::uuid[])
ORDER BY name ASC, id ASC;

-- name: GetWorkplaceByID :one
SELECT id, employer_id, name, timezone, size_band, offline_enabled,
       clock_skew_tolerance_seconds, business_day_cutoff, created_at
FROM workplaces
WHERE employer_id = $1
  AND id = $2
LIMIT 1;

-- name: UpdateWorkplace :one
UPDATE workplaces
SET name = $3,
    timezone = $4,
    size_band = $5,
    offline_enabled = $6,
    clock_skew_tolerance_seconds = $7,
    business_day_cutoff = $8
WHERE employer_id = $1
  AND id = $2
RETURNING id, employer_id, name, timezone, size_band, offline_enabled,
          clock_skew_tolerance_seconds, business_day_cutoff, created_at;

-- name: CreateShiftPolicy :one
INSERT INTO shift_policies (
  id,
  employer_id,
  name,
  shift_kind,
  daily_ordinary_minutes,
  weekly_distribution,
  working_days
) VALUES (
  $1, $2, $3, $4, $5, $6, $7
)
RETURNING id, employer_id, name, shift_kind, daily_ordinary_minutes,
          weekly_distribution, working_days, created_at;

-- name: ListShiftPolicies :many
SELECT id, employer_id, name, shift_kind, daily_ordinary_minutes,
       weekly_distribution, working_days, created_at
FROM shift_policies
WHERE employer_id = $1
ORDER BY name ASC, id ASC;

-- name: GetShiftPolicyByID :one
SELECT id, employer_id, name, shift_kind, daily_ordinary_minutes,
       weekly_distribution, working_days, created_at
FROM shift_policies
WHERE employer_id = $1
  AND id = $2
LIMIT 1;

-- name: UpdateShiftPolicy :one
UPDATE shift_policies
SET name = $3,
    shift_kind = $4,
    daily_ordinary_minutes = $5,
    weekly_distribution = $6,
    working_days = $7
WHERE employer_id = $1
  AND id = $2
RETURNING id, employer_id, name, shift_kind, daily_ordinary_minutes,
          weekly_distribution, working_days, created_at;

-- name: CreateEmployee :one
INSERT INTO employees (
  id,
  employer_id,
  workplace_id,
  employee_number,
  full_name,
  curp,
  position,
  shift_policy_id,
  work_modality,
  exemption_code,
  registration_mode,
  hired_on,
  trained_on
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
)
RETURNING id, employer_id, workplace_id, employee_number, full_name, curp, position,
          shift_policy_id, work_modality, exemption_code, registration_mode,
          hired_on, terminated_on, trained_on, retention_eligible_at, created_at;

-- name: ListEmployees :many
SELECT id, employer_id, workplace_id, employee_number, full_name, curp, position,
       shift_policy_id, work_modality, exemption_code, registration_mode,
       hired_on, terminated_on, trained_on, retention_eligible_at, created_at
FROM employees
WHERE employer_id = $1
  AND (sqlc.narg('workplace_id')::uuid IS NULL OR workplace_id = sqlc.narg('workplace_id')::uuid)
  AND (sqlc.narg('active_only')::boolean IS NULL OR (sqlc.narg('active_only')::boolean = true AND terminated_on IS NULL) OR sqlc.narg('active_only')::boolean = false)
ORDER BY full_name ASC, id ASC;

-- name: ListEmployeesByWorkplaces :many
SELECT id, employer_id, workplace_id, employee_number, full_name, curp, position,
       shift_policy_id, work_modality, exemption_code, registration_mode,
       hired_on, terminated_on, trained_on, retention_eligible_at, created_at
FROM employees
WHERE employer_id = $1
  AND workplace_id = ANY($2::uuid[])
  AND (sqlc.narg('workplace_id')::uuid IS NULL OR workplace_id = sqlc.narg('workplace_id')::uuid)
  AND (sqlc.narg('active_only')::boolean IS NULL OR (sqlc.narg('active_only')::boolean = true AND terminated_on IS NULL) OR sqlc.narg('active_only')::boolean = false)
ORDER BY full_name ASC, id ASC;

-- name: GetEmployeeByID :one
SELECT id, employer_id, workplace_id, employee_number, full_name, curp, position,
       shift_policy_id, work_modality, exemption_code, registration_mode,
       hired_on, terminated_on, trained_on, retention_eligible_at, created_at
FROM employees
WHERE employer_id = $1
  AND id = $2
LIMIT 1;

-- name: UpdateEmployee :one
UPDATE employees
SET workplace_id = $3,
    employee_number = $4,
    full_name = $5,
    position = $6,
    shift_policy_id = $7,
    work_modality = $8,
    exemption_code = $9,
    registration_mode = $10,
    hired_on = $11,
    terminated_on = $12,
    trained_on = $13,
    retention_eligible_at = $14
WHERE employer_id = $1
  AND id = $2
RETURNING id, employer_id, workplace_id, employee_number, full_name, curp, position,
          shift_policy_id, work_modality, exemption_code, registration_mode,
          hired_on, terminated_on, trained_on, retention_eligible_at, created_at;

-- name: CreateEmployeeAgreement :one
INSERT INTO employee_agreements (
  id,
  employer_id,
  employee_id,
  kind,
  version,
  signed_on,
  document_sha256,
  storage_ref,
  recorded_by
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING id, employer_id, employee_id, kind, version, signed_on,
          document_sha256, storage_ref, recorded_by, recorded_at;

-- name: ListEmployeeAgreements :many
SELECT id, employer_id, employee_id, kind, version, signed_on,
       document_sha256, storage_ref, recorded_by, recorded_at
FROM employee_agreements
WHERE employer_id = $1
  AND employee_id = $2
ORDER BY signed_on DESC, recorded_at DESC;

-- name: CreateDevice :one
INSERT INTO devices (
  id,
  employer_id,
  kind,
  employee_id,
  workplace_id,
  public_key,
  platform
) VALUES (
  $1, $2, $3, $4, $5, $6, $7
)
RETURNING id, employer_id, kind, employee_id, workplace_id, public_key,
          platform, last_server_time_utc, revoked_at, created_at;

-- name: ListDevices :many
SELECT id, employer_id, kind, employee_id, workplace_id, public_key,
       platform, last_server_time_utc, revoked_at, created_at
FROM devices
WHERE employer_id = $1
ORDER BY created_at DESC, id DESC;

-- name: GetDeviceByID :one
SELECT id, employer_id, kind, employee_id, workplace_id, public_key,
       platform, last_server_time_utc, revoked_at, created_at
FROM devices
WHERE employer_id = $1
  AND id = $2
LIMIT 1;

-- name: RevokeDevice :one
UPDATE devices
SET revoked_at = $3
WHERE employer_id = $1
  AND id = $2
  AND revoked_at IS NULL
RETURNING id, employer_id, kind, employee_id, workplace_id, public_key,
          platform, last_server_time_utc, revoked_at, created_at;

-- name: ListIncidentTypes :many
SELECT id, employer_id, code, name, is_system, active
FROM incident_types
WHERE employer_id = $1
ORDER BY is_system DESC, code ASC;

-- name: GetIncidentTypeByID :one
SELECT id, employer_id, code, name, is_system, active
FROM incident_types
WHERE employer_id = $1
  AND id = $2
LIMIT 1;

-- name: CreateIncidentType :one
INSERT INTO incident_types (id, employer_id, code, name, is_system, active)
VALUES ($1, $2, $3, $4, false, true)
RETURNING id, employer_id, code, name, is_system, active;

-- name: UpdateIncidentType :one
UPDATE incident_types
SET name = $3,
    active = $4
WHERE employer_id = $1
  AND id = $2
RETURNING id, employer_id, code, name, is_system, active;

-- name: ListHolidays :many
SELECT id, employer_id, holiday_date, name
FROM holidays
WHERE employer_id = $1
ORDER BY holiday_date ASC;

-- name: CreateHoliday :one
INSERT INTO holidays (id, employer_id, holiday_date, name)
VALUES ($1, $2, $3, $4)
RETURNING id, employer_id, holiday_date, name;

-- name: DeleteHoliday :one
DELETE FROM holidays
WHERE employer_id = $1
  AND id = $2
RETURNING id, employer_id, holiday_date, name;

-- name: GetEmployerDisputePolicy :one
SELECT employer_id, window_days, day_count, approver_roles, late_policy, updated_at
FROM employer_dispute_policies
WHERE employer_id = $1
LIMIT 1;

-- name: UpsertEmployerDisputePolicy :one
INSERT INTO employer_dispute_policies (
  employer_id,
  window_days,
  day_count,
  approver_roles,
  late_policy,
  updated_at
) VALUES (
  $1, $2, $3, $4, $5, $6
)
ON CONFLICT (employer_id) DO UPDATE
SET window_days = EXCLUDED.window_days,
    day_count = EXCLUDED.day_count,
    approver_roles = EXCLUDED.approver_roles,
    late_policy = EXCLUDED.late_policy,
    updated_at = EXCLUDED.updated_at
RETURNING employer_id, window_days, day_count, approver_roles, late_policy, updated_at;

-- name: ListTenantUsers :many
SELECT id, employer_id, employee_id, email, password_hash, role, invited_by_user_id, auth_mechanism, active, created_at
FROM users
WHERE employer_id = $1
ORDER BY created_at ASC, id ASC;

-- name: CreateTenantUser :one
INSERT INTO users (
  id,
  employer_id,
  employee_id,
  email,
  password_hash,
  role,
  invited_by_user_id,
  auth_mechanism,
  active
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING id, employer_id, employee_id, email, password_hash, role, invited_by_user_id, auth_mechanism, active, created_at;

-- name: UpdateTenantUser :one
UPDATE users
SET role = $3,
    active = $4,
    employee_id = $5
WHERE employer_id = $1
  AND id = $2
RETURNING id, employer_id, employee_id, email, password_hash, role, invited_by_user_id, auth_mechanism, active, created_at;

-- name: DeleteUserScopes :exec
DELETE FROM user_scopes
WHERE employer_id = $1
  AND user_id = $2;

-- name: InsertUserScope :exec
INSERT INTO user_scopes (employer_id, user_id, workplace_id)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, workplace_id) DO NOTHING;
