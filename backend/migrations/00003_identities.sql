-- +goose Up
CREATE TABLE users (
  id                 uuid PRIMARY KEY,
  employer_id        uuid REFERENCES employers(id) ON DELETE RESTRICT,
  employee_id        uuid,
  email              text,
  password_hash      text,
  role               text NOT NULL CHECK (role IN ('super_admin','employer_admin','hr_reviewer','supervisor','employee')),
  invited_by_user_id uuid REFERENCES users(id) ON DELETE RESTRICT,
  auth_mechanism     text NOT NULL CHECK (auth_mechanism IN ('PASSWORD','MOBILE_DEVICE','VERIFICATION_CODE','DIGITAL_CERTIFICATE','PASSKEY','CARD')),
  active             boolean NOT NULL DEFAULT true,
  created_at         timestamptz NOT NULL DEFAULT now(),
  UNIQUE (employer_id, email),
  CONSTRAINT users_scope_chk CHECK (
    (role = 'super_admin' AND employer_id IS NULL)
    OR (role <> 'super_admin' AND employer_id IS NOT NULL)
  )
);
CREATE UNIQUE INDEX users_platform_email_uq ON users (lower(email)) WHERE employer_id IS NULL;

ALTER TABLE employers
  ADD CONSTRAINT employers_created_by_user_id_fkey
  FOREIGN KEY (created_by_user_id) REFERENCES users(id) ON DELETE RESTRICT;

CREATE TABLE user_scopes (
  employer_id  uuid NOT NULL,
  user_id      uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  workplace_id uuid NOT NULL,
  PRIMARY KEY (user_id, workplace_id),
  FOREIGN KEY (employer_id, workplace_id) REFERENCES workplaces (employer_id, id) ON DELETE RESTRICT
);

CREATE TABLE devices (
  id                   uuid PRIMARY KEY,
  employer_id          uuid NOT NULL REFERENCES employers(id) ON DELETE RESTRICT,
  kind                 text NOT NULL CHECK (kind IN ('MOBILE','KIOSK','WEB')),
  employee_id          uuid,
  workplace_id         uuid,
  public_key           bytea,
  platform             text CHECK (platform IN ('ANDROID','IOS','WEB')),
  last_server_time_utc timestamptz,
  revoked_at           timestamptz,
  created_at           timestamptz NOT NULL DEFAULT now(),
  UNIQUE (employer_id, id)
);

CREATE TABLE refresh_sessions (
  id           uuid PRIMARY KEY,
  employer_id  uuid,
  user_id      uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  device_id    uuid,
  token_sha256 bytea NOT NULL,
  expires_at   timestamptz NOT NULL,
  revoked_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS refresh_sessions;
DROP TABLE IF EXISTS devices;
DROP TABLE IF EXISTS user_scopes;
ALTER TABLE employers DROP CONSTRAINT IF EXISTS employers_created_by_user_id_fkey;
DROP TABLE IF EXISTS users;
