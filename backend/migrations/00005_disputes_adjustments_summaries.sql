-- +goose Up
CREATE TABLE disputes (
  id                  uuid PRIMARY KEY,
  employer_id         uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  employee_id         uuid NOT NULL,
  attendance_event_id uuid REFERENCES attendance_events(id) ON DELETE RESTRICT,
  work_date           date,
  reason              text NOT NULL,
  requested_change    jsonb,
  status              text NOT NULL DEFAULT 'OPEN'
                      CHECK (status IN ('OPEN','UNDER_REVIEW','APPROVED','REJECTED','CANCELLED')),
  submitted_at_utc    timestamptz NOT NULL,
  deadline_date       date NOT NULL,
  out_of_window       boolean NOT NULL DEFAULT false,
  override_by         uuid,
  resolved_at_utc     timestamptz,
  FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id) ON DELETE RESTRICT
);

CREATE TABLE dispute_events (
  id              uuid PRIMARY KEY,
  employer_id     uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  dispute_id      uuid NOT NULL REFERENCES disputes(id) ON DELETE RESTRICT,
  from_status     text,
  to_status       text NOT NULL,
  actor_type      text NOT NULL,
  actor_id        uuid NOT NULL,
  comment         text,
  occurred_at_utc timestamptz NOT NULL
);

CREATE TRIGGER dispute_events_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON dispute_events
  FOR EACH STATEMENT EXECUTE FUNCTION khronos_forbid_mutation();

CREATE TABLE attendance_adjustments (
  id              uuid PRIMARY KEY,
  employer_id     uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  employee_id     uuid NOT NULL,
  target_event_id uuid REFERENCES attendance_events(id) ON DELETE RESTRICT,
  adjustment_kind text NOT NULL CHECK (adjustment_kind IN ('MODIFY_TIME','MODIFY_TYPE','VOID_EVENT','ADD_MISSING_EVENT')),
  previous_value  jsonb,
  new_value       jsonb,
  work_date       date NOT NULL,
  reason          text NOT NULL,
  dispute_id      uuid REFERENCES disputes(id) ON DELETE RESTRICT,
  incident_id     uuid REFERENCES incidents(id) ON DELETE RESTRICT,
  actor_type      text NOT NULL,
  actor_id        uuid NOT NULL,
  recorded_at_utc timestamptz NOT NULL,
  seq_no          bigint NOT NULL,
  prev_hash       bytea NOT NULL CHECK (octet_length(prev_hash) = 32),
  adjustment_hash bytea NOT NULL CHECK (octet_length(adjustment_hash) = 32),
  FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id) ON DELETE RESTRICT,
  UNIQUE (employer_id, seq_no)
);

CREATE TRIGGER attendance_adjustments_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON attendance_adjustments
  FOR EACH STATEMENT EXECUTE FUNCTION khronos_forbid_mutation();

CREATE TABLE workday_summaries (
  employer_id                 uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  employee_id                 uuid NOT NULL,
  work_date                   date NOT NULL,
  workplace_id                uuid NOT NULL,
  timezone                    text NOT NULL,
  started_at_utc              timestamptz,
  ended_at_utc                timestamptz,
  break_minutes               int NOT NULL DEFAULT 0,
  worked_minutes              int NOT NULL DEFAULT 0,
  ordinary_minutes            int NOT NULL DEFAULT 0,
  overtime_100_minutes        int NOT NULL DEFAULT 0,
  overtime_200_minutes        int NOT NULL DEFAULT 0,
  overtime_beyond_200_minutes int NOT NULL DEFAULT 0,
  sunday_worked               boolean NOT NULL DEFAULT false,
  modalities                  text[] NOT NULL DEFAULT '{}',
  alerts                      text[] NOT NULL DEFAULT '{}',
  requires_review             boolean NOT NULL DEFAULT false,
  incomplete                  boolean NOT NULL DEFAULT false,
  rules_year                  smallint NOT NULL,
  projection_version          int NOT NULL,
  computed_at_utc             timestamptz NOT NULL,
  PRIMARY KEY (employer_id, employee_id, work_date)
);

-- +goose Down
DROP TABLE IF EXISTS workday_summaries;
DROP TABLE IF EXISTS attendance_adjustments;
DROP TABLE IF EXISTS dispute_events;
DROP TABLE IF EXISTS disputes;
