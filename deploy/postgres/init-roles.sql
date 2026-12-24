-- Inicialización de roles y bases de datos de desarrollo para Khronos (spec 01 §2).
-- En producción, las contraseñas deben gestionarse mediante secretos externos.
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'khronos_owner') THEN
    CREATE ROLE khronos_owner LOGIN PASSWORD 'khronos_owner_dev' NOSUPERUSER NOBYPASSRLS CREATEDB;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'khronos_app') THEN
    CREATE ROLE khronos_app LOGIN PASSWORD 'khronos_app_dev' NOSUPERUSER NOBYPASSRLS;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'khronos_platform') THEN
    CREATE ROLE khronos_platform LOGIN PASSWORD 'khronos_platform_dev' NOSUPERUSER NOBYPASSRLS;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'khronos_readonly') THEN
    CREATE ROLE khronos_readonly LOGIN PASSWORD 'khronos_readonly_dev' NOSUPERUSER NOBYPASSRLS;
  END IF;
END
$$;

ALTER DATABASE khronos OWNER TO khronos_owner;
ALTER SCHEMA public OWNER TO khronos_owner;
GRANT CONNECT ON DATABASE khronos TO khronos_app, khronos_platform, khronos_readonly;
GRANT USAGE ON SCHEMA public TO khronos_app, khronos_platform, khronos_readonly;
