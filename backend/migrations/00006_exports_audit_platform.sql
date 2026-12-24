-- +goose Up
CREATE TABLE export_batches (
  id               uuid PRIMARY KEY,
  employer_id      uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  employee_id      uuid,
  date_from        date NOT NULL,
  date_to          date NOT NULL,
  formats          text[] NOT NULL,
  status           text NOT NULL CHECK (status IN ('PENDING','READY','FAILED')),
  requested_by     uuid NOT NULL,
  requested_at_utc timestamptz NOT NULL,
  chain_seq_to     bigint,
  chain_head_hash  bytea,
  manifest         jsonb,
  storage_ref      text
);

CREATE TABLE export_files (
  id              uuid PRIMARY KEY,
  employer_id     uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  export_batch_id uuid NOT NULL REFERENCES export_batches(id) ON DELETE RESTRICT,
  employee_id     uuid NOT NULL,
  format          text NOT NULL CHECK (format IN ('json','csv','pdf')),
  sha256          bytea NOT NULL CHECK (octet_length(sha256) = 32),
  size_bytes      bigint NOT NULL,
  storage_ref     text NOT NULL
);

CREATE TABLE export_signatures (
  id              uuid PRIMARY KEY,
  employer_id     uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  export_batch_id uuid NOT NULL REFERENCES export_batches(id) ON DELETE RESTRICT,
  algorithm       text NOT NULL DEFAULT 'Ed25519',
  key_id          text NOT NULL,
  signature       bytea NOT NULL,
  signed_at_utc   timestamptz NOT NULL
);

CREATE TRIGGER export_signatures_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON export_signatures
  FOR EACH STATEMENT EXECUTE FUNCTION khronos_forbid_mutation();

CREATE TABLE signing_keys (
  key_id          text PRIMARY KEY,
  employer_id     uuid REFERENCES employers(id) ON DELETE RESTRICT,
  algorithm       text NOT NULL DEFAULT 'Ed25519',
  public_key      bytea NOT NULL,
  certificate_pem text,
  valid_from      timestamptz NOT NULL,
  valid_to        timestamptz,
  revoked_at      timestamptz
);

CREATE TABLE timestamp_seals (
  id             uuid PRIMARY KEY,
  employer_id    uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  seq_from       bigint NOT NULL,
  seq_to         bigint NOT NULL,
  head_hash      bytea NOT NULL,
  sealed_at_utc  timestamptz NOT NULL,
  method         text NOT NULL CHECK (method IN ('LOCAL_ED25519','RFC3161')),
  key_id         text,
  seal_signature bytea,
  tsa_token      bytea,
  tsa_url        text
);

CREATE TRIGGER timestamp_seals_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON timestamp_seals
  FOR EACH STATEMENT EXECUTE FUNCTION khronos_forbid_mutation();

CREATE TABLE audit_log (
  id              uuid PRIMARY KEY,
  employer_id     uuid REFERENCES employers(id) ON DELETE RESTRICT,
  actor_type      text NOT NULL CHECK (actor_type IN ('EMPLOYEE','USER','DEVICE','SYSTEM','PLATFORM')),
  actor_id        uuid,
  action          text NOT NULL,
  entity_type     text,
  entity_id       uuid,
  before_value    jsonb,
  after_value     jsonb,
  request_id      text,
  ip              inet,
  occurred_at_utc timestamptz NOT NULL
);

CREATE TRIGGER audit_log_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON audit_log
  FOR EACH STATEMENT EXECUTE FUNCTION khronos_forbid_mutation();

CREATE TABLE idempotency_keys (
  employer_id     uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  principal_id    uuid NOT NULL,
  idempotency_key text NOT NULL,
  endpoint        text NOT NULL,
  request_sha256  bytea NOT NULL,
  response_status int,
  response_body   jsonb,
  resource_id     uuid,
  created_at_utc  timestamptz NOT NULL DEFAULT now(),
  expires_at_utc  timestamptz NOT NULL,
  PRIMARY KEY (employer_id, principal_id, idempotency_key)
);

CREATE TABLE platform_audit_log (
  id                 uuid PRIMARY KEY,
  actor_user_id      uuid REFERENCES users(id) ON DELETE RESTRICT,
  actor_type         text NOT NULL DEFAULT 'SUPER_ADMIN' CHECK (actor_type IN ('SUPER_ADMIN','SYSTEM')),
  action             text NOT NULL,
  target_employer_id uuid REFERENCES employers(id) ON DELETE RESTRICT,
  target_user_id     uuid REFERENCES users(id) ON DELETE RESTRICT,
  reason             text,
  metadata           jsonb NOT NULL DEFAULT '{}',
  request_id         text,
  ip                 inet,
  created_at_utc     timestamptz NOT NULL,
  CHECK (action NOT IN ('tenant.suspend','tenant.reactivate','tenant.archive','support.view','support.export')
         OR (reason IS NOT NULL AND length(trim(reason)) > 0)),
  CHECK (actor_type = 'SYSTEM' OR actor_user_id IS NOT NULL)
);
CREATE INDEX platform_audit_log_target_employer_idx ON platform_audit_log (target_employer_id, created_at_utc);
CREATE INDEX platform_audit_log_actor_user_idx ON platform_audit_log (actor_user_id, created_at_utc);

CREATE TRIGGER platform_audit_log_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON platform_audit_log
  FOR EACH STATEMENT EXECUTE FUNCTION khronos_forbid_mutation();

-- +goose Down
DROP TABLE IF EXISTS platform_audit_log;
DROP TABLE IF EXISTS idempotency_keys;
DROP TABLE IF EXISTS audit_log;
DROP TABLE IF EXISTS timestamp_seals;
DROP TABLE IF EXISTS signing_keys;
DROP TABLE IF EXISTS export_signatures;
DROP TABLE IF EXISTS export_files;
DROP TABLE IF EXISTS export_batches;
