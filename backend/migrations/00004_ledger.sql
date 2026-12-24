-- +goose Up
CREATE TABLE ledger_heads (
  employer_id uuid PRIMARY KEY REFERENCES employers(id) ON DELETE RESTRICT,
  last_seq_no bigint NOT NULL DEFAULT 0,
  last_hash   bytea  NOT NULL CHECK (octet_length(last_hash) = 32)
);

CREATE TABLE attendance_events (
  id                         uuid PRIMARY KEY,
  employer_id                uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  seq_no                     bigint NOT NULL,
  employee_id                uuid NOT NULL,
  workplace_id               uuid NOT NULL,
  event_type                 text NOT NULL CHECK (event_type IN ('CLOCK_IN','CLOCK_OUT','BREAK_START','BREAK_END')),
  modality                   text NOT NULL CHECK (modality IN ('ONSITE','REMOTE')),
  source                     text NOT NULL CHECK (source IN ('ONLINE','OFFLINE_SYNC','KIOSK','ADMIN_ENTRY')),
  occurred_at_utc            timestamptz NOT NULL,
  recorded_at_utc            timestamptz NOT NULL,
  client_reported_at_utc     timestamptz,
  client_monotonic_ms        bigint,
  client_anchor_server_utc   timestamptz,
  client_anchor_monotonic_ms bigint,
  device_id                  uuid,
  device_seq                 bigint,
  idempotency_key            text NOT NULL,
  clock_tampered             boolean NOT NULL DEFAULT false,
  requires_review            boolean NOT NULL DEFAULT false,
  review_reasons             text[] NOT NULL DEFAULT '{}',
  latitude                   numeric(9,6),
  longitude                  numeric(9,6),
  actor_type                 text NOT NULL CHECK (actor_type IN ('EMPLOYEE','USER','DEVICE','SYSTEM')),
  actor_id                   uuid NOT NULL,
  hash_version               smallint NOT NULL DEFAULT 1,
  prev_hash                  bytea NOT NULL CHECK (octet_length(prev_hash) = 32),
  event_hash                 bytea NOT NULL CHECK (octet_length(event_hash) = 32),
  FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id) ON DELETE RESTRICT,
  FOREIGN KEY (employer_id, workplace_id) REFERENCES workplaces (employer_id, id) ON DELETE RESTRICT,
  UNIQUE (employer_id, seq_no),
  UNIQUE (employer_id, event_hash)
);
CREATE INDEX attendance_events_emp_occ_idx ON attendance_events (employer_id, employee_id, occurred_at_utc);
CREATE INDEX attendance_events_dev_seq_idx ON attendance_events (employer_id, device_id, device_seq);

CREATE TRIGGER attendance_events_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON attendance_events
  FOR EACH STATEMENT EXECUTE FUNCTION khronos_forbid_mutation();

-- +goose Down
DROP TABLE IF EXISTS attendance_events;
DROP TABLE IF EXISTS ledger_heads;
