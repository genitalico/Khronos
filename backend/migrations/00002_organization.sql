-- +goose Up
CREATE TABLE employers (
  id                                 uuid PRIMARY KEY,
  legal_name                         text NOT NULL,
  rfc                                text,
  employer_registration              text,
  size_band                          text CHECK (size_band IN ('MICRO','SMALL','MEDIUM','LARGE')),
  retention_active_months            int  NOT NULL DEFAULT 12 CHECK (retention_active_months >= 12),
  retention_after_termination_months int  NOT NULL DEFAULT 12 CHECK (retention_after_termination_months >= 12),
  geolocation_enabled                boolean NOT NULL DEFAULT false,
  status                             text NOT NULL DEFAULT 'ACTIVE'
                                     CHECK (status IN ('ACTIVE','SUSPENDED','ARCHIVED')),
  status_reason                      text,
  status_changed_at_utc              timestamptz,
  created_by_user_id                 uuid,
  created_at                         timestamptz NOT NULL DEFAULT now(),
  updated_at                         timestamptz NOT NULL DEFAULT now(),
  CHECK (rfc IS NOT NULL OR employer_registration IS NOT NULL),
  CHECK (status = 'ACTIVE' OR status_reason IS NOT NULL)
);
CREATE INDEX employers_status_idx ON employers (status);
CREATE UNIQUE INDEX employers_rfc_uq ON employers (rfc) WHERE rfc IS NOT NULL;

CREATE TRIGGER employers_forbid_delete
  BEFORE DELETE OR TRUNCATE ON employers
  FOR EACH STATEMENT EXECUTE FUNCTION khronos_forbid_delete();

CREATE TRIGGER employers_protect_platform_fields
  BEFORE UPDATE ON employers
  FOR EACH ROW EXECUTE FUNCTION khronos_employers_protect_platform_fields();

CREATE TABLE workplaces (
  id                           uuid PRIMARY KEY,
  employer_id                  uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  name                         text NOT NULL,
  timezone                     text NOT NULL,
  size_band                    text CHECK (size_band IN ('MICRO','SMALL','MEDIUM','LARGE')),
  offline_enabled              boolean NOT NULL DEFAULT true,
  clock_skew_tolerance_seconds int NOT NULL DEFAULT 120,
  business_day_cutoff          time,
  created_at                   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (employer_id, id)
);
CREATE INDEX workplaces_employer_id_idx ON workplaces (employer_id);

CREATE TABLE shift_policies (
  id                     uuid PRIMARY KEY,
  employer_id            uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  name                   text NOT NULL,
  shift_kind             text NOT NULL CHECK (shift_kind IN ('DAY','NIGHT','MIXED')),
  daily_ordinary_minutes int  NOT NULL CHECK (daily_ordinary_minutes > 0),
  weekly_distribution    jsonb,
  working_days           smallint[] NOT NULL DEFAULT '{1,2,3,4,5}',
  created_at             timestamptz NOT NULL DEFAULT now(),
  UNIQUE (employer_id, id)
);

CREATE TABLE employees (
  id                    uuid PRIMARY KEY,
  employer_id           uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  workplace_id          uuid NOT NULL,
  employee_number       text,
  full_name             text NOT NULL,
  curp                  text NOT NULL CHECK (curp ~ '^[A-Z]{4}[0-9]{6}[HM][A-Z]{5}[A-Z0-9][0-9]$'),
  position              text NOT NULL,
  shift_policy_id       uuid,
  work_modality         text NOT NULL DEFAULT 'ONSITE' CHECK (work_modality IN ('ONSITE','HYBRID','REMOTE')),
  exemption_code        text,
  registration_mode     text NOT NULL DEFAULT 'MANDATORY' CHECK (registration_mode IN ('MANDATORY','VOLUNTARY_EXEMPT')),
  hired_on              date,
  terminated_on         date,
  trained_on            date,
  retention_eligible_at date,
  created_at            timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (employer_id, workplace_id) REFERENCES workplaces (employer_id, id) ON DELETE RESTRICT,
  FOREIGN KEY (employer_id, shift_policy_id) REFERENCES shift_policies (employer_id, id) ON DELETE RESTRICT,
  UNIQUE (employer_id, id),
  UNIQUE (employer_id, curp)
);

CREATE TABLE employee_agreements (
  id              uuid PRIMARY KEY,
  employer_id     uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  employee_id     uuid,
  kind            text NOT NULL CHECK (kind IN ('INDIVIDUAL_CONTRACT','COLLECTIVE_CONTRACT','INTERNAL_REGULATION','OTHER')),
  version         text,
  signed_on       date NOT NULL,
  document_sha256 bytea CHECK (document_sha256 IS NULL OR octet_length(document_sha256) = 32),
  storage_ref     text,
  recorded_by     uuid NOT NULL,
  recorded_at     timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id) ON DELETE RESTRICT
);

CREATE TABLE employer_dispute_policies (
  employer_id    uuid PRIMARY KEY REFERENCES employers(id) ON DELETE RESTRICT,
  window_days    int  NOT NULL DEFAULT 15 CHECK (window_days >= 1),
  day_count      text NOT NULL DEFAULT 'CALENDAR' CHECK (day_count IN ('CALENDAR','BUSINESS')),
  approver_roles text[] NOT NULL DEFAULT '{hr_reviewer,employer_admin}',
  late_policy    text NOT NULL DEFAULT 'ALLOW_FLAGGED'
                 CHECK (late_policy IN ('ALLOW_FLAGGED','REQUIRE_ADMIN_OVERRIDE','REJECT')),
  updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE holidays (
  id           uuid PRIMARY KEY,
  employer_id  uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  holiday_date date NOT NULL,
  name         text NOT NULL,
  UNIQUE (employer_id, holiday_date)
);

CREATE TABLE incident_types (
  id          uuid PRIMARY KEY,
  employer_id uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  code        text NOT NULL,
  name        text NOT NULL,
  is_system   boolean NOT NULL DEFAULT false,
  active      boolean NOT NULL DEFAULT true,
  UNIQUE (employer_id, code),
  UNIQUE (employer_id, id)
);

CREATE TABLE incidents (
  id                  uuid PRIMARY KEY,
  employer_id         uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  employee_id         uuid NOT NULL,
  incident_type_id    uuid NOT NULL,
  attendance_event_id uuid,
  work_date           date,
  date_from           date,
  date_to             date,
  description         text,
  reported_by_type    text NOT NULL CHECK (reported_by_type IN ('EMPLOYEE','USER','DEVICE','SYSTEM')),
  reported_by_id      uuid NOT NULL,
  recorded_at_utc     timestamptz NOT NULL,
  FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id) ON DELETE RESTRICT,
  FOREIGN KEY (employer_id, incident_type_id) REFERENCES incident_types (employer_id, id) ON DELETE RESTRICT
);

-- +goose Down
DROP TABLE IF EXISTS incidents;
DROP TABLE IF EXISTS incident_types;
DROP TABLE IF EXISTS holidays;
DROP TABLE IF EXISTS employer_dispute_policies;
DROP TABLE IF EXISTS employee_agreements;
DROP TABLE IF EXISTS employees;
DROP TABLE IF EXISTS shift_policies;
DROP TABLE IF EXISTS workplaces;
DROP TABLE IF EXISTS employers;
