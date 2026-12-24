-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION khronos_forbid_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'khronos: % sobre % no está permitido (tabla append-only)', TG_OP, TG_TABLE_NAME
    USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION khronos_forbid_delete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'khronos: % sobre % no está permitido (usar archivo lógico)', TG_OP, TG_TABLE_NAME
    USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION khronos_current_scope() RETURNS text
LANGUAGE sql STABLE AS $$
  SELECT COALESCE(NULLIF(current_setting('app.current_scope', true), ''), 'tenant');
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION khronos_current_employer_id() RETURNS uuid
LANGUAGE sql STABLE AS $$
  SELECT NULLIF(current_setting('app.current_employer_id', true), '')::uuid;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION khronos_employers_protect_platform_fields() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF COALESCE(current_setting('app.current_scope', true), '') <> 'platform' THEN
    IF NEW.status IS DISTINCT FROM OLD.status
       OR NEW.status_reason IS DISTINCT FROM OLD.status_reason
       OR NEW.status_changed_at_utc IS DISTINCT FROM OLD.status_changed_at_utc
       OR NEW.created_by_user_id IS DISTINCT FROM OLD.created_by_user_id THEN
      RAISE EXCEPTION 'khronos: solo el alcance de plataforma puede modificar el estado o la trazabilidad de creación de employers'
        USING ERRCODE = 'insufficient_privilege';
    END IF;
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS khronos_employers_protect_platform_fields();
DROP FUNCTION IF EXISTS khronos_current_employer_id();
DROP FUNCTION IF EXISTS khronos_current_scope();
DROP FUNCTION IF EXISTS khronos_forbid_delete();
DROP FUNCTION IF EXISTS khronos_forbid_mutation();
