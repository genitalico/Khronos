# Spec 01 — Modelo de datos y ledger

**Proyecto:** Khronos · Depende de: [spec 00](00-dominio-y-cumplimiento.md)

Este spec define el esquema PostgreSQL listo para migraciones **goose** (`backend/db/migrations/`) y consultas **sqlc** (`backend/db/queries/`) **[DISEÑO: D2]**. El SQL de abajo es normativo en su semántica; los agentes pueden ajustar nombres de índices o tipos auxiliares siempre que conserven columnas, restricciones, triggers y políticas.

Convenciones de origen: **[LEGAL]** norma, **[DISEÑO]** decisión técnica de Khronos, **[SUPUESTO]** interpretación no resuelta por la norma (ver spec 00, sección 0).

## 1. Principios

1. Los datos de entrada, salida y el registro de sus modificaciones no pueden borrarse ni manipularse **[LEGAL: STPS Segunda VII]**. Se implementa con tablas append-only protegidas por triggers y permisos **[DISEÑO]**.
2. La fecha y hora de cada evento se incorpora automáticamente **[LEGAL: STPS Séptima I]**. La columna `recorded_at_utc` la asigna el servidor **[DISEÑO]**.
3. Toda fila de datos de tenant lleva `employer_id NOT NULL` y está protegida por RLS **[DISEÑO: D3]**.
4. Cada evento queda encadenado por hash SHA-256 y cada acción queda atribuida a un actor **[DISEÑO: D5]**, como medio para la integridad, trazabilidad y no repudio **[LEGAL: STPS Séptima III, Novena]**.
5. Identificadores `UUID` versión 7 generados por la aplicación **[DISEÑO]**.

## 2. Roles de base de datos y Row-Level Security

**[DISEÑO: D3]**

| Rol | Uso | Atributos |
|---|---|---|
| `khronos_owner` | Ejecuta migraciones goose | Dueño de tablas; no se usa en tiempo de ejecución |
| `khronos_app` | Pool `pgx/v5` de la API | `NOSUPERUSER NOBYPASSRLS`, no dueño de tablas, sin `DELETE`/`UPDATE` sobre tablas append-only |
| `khronos_platform` | Operaciones de plataforma del modo Super Admin (alta y administración de tenants, bootstrap) y tareas programadas de sellado | `NOBYPASSRLS`; administra tablas de plataforma solo con `app.current_scope = 'platform'` (§2.1); sin `UPDATE`/`DELETE` sobre tablas append-only |
| `khronos_readonly` | Soporte / verificación | Solo `SELECT`, `NOBYPASSRLS` |

Todas las tablas con `employer_id` activan `ENABLE ROW LEVEL SECURITY` y `FORCE ROW LEVEL SECURITY` (para que aplique incluso al dueño en consultas accidentales).

```sql
-- Patrón aplicado a cada tabla de tenant
ALTER TABLE attendance_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE attendance_events FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON attendance_events
  USING (employer_id = NULLIF(current_setting('app.current_employer_id', true), '')::uuid)
  WITH CHECK (employer_id = NULLIF(current_setting('app.current_employer_id', true), '')::uuid);
```

Reglas de ejecución:
- Cada petición autenticada abre una transacción `pgx` y ejecuta `SELECT set_config('app.current_employer_id', $1, true)` (equivalente a `SET LOCAL`), con el `employer_id` **tomado del token**, nunca de un parámetro del cliente. Al terminar la transacción el valor se descarta, por lo que es seguro con pool de conexiones.
- `current_setting(..., true)` devuelve `NULL` si no se fijó; la política entonces no deja ver ni escribir ninguna fila (**denegar por defecto**).
- La tabla `employers` usa `id` como clave de tenant: política `id = current_setting(...)`.
- `super_admin` y procesos internos, cuando operan sobre datos de un tenant, fijan `app.current_employer_id` al empleador concreto sobre el que operan (§2.1).
- El alta de un nuevo empleador se hace desde `/v1/platform/employers` con `app.current_scope = 'platform'`; inserta en `employers`, siembra sus catálogos base y `ledger_heads`, opcionalmente crea el primer `employer_admin`, y registra la acción en `platform_audit_log` en la misma transacción.
- Pruebas obligatorias de aislamiento en el [spec 05](05-pruebas-e-invariantes.md).

### 2.1 Alcance de plataforma y Super Admin

**[DISEÑO: D3]** Además de `app.current_employer_id`, cada transacción fija `app.current_scope`, que vale `'platform'` o `'tenant'`. Si no se fija, se trata como `'tenant'` (denegar por defecto para tablas de plataforma).

| Variable de sesión | Valores | Quién la fija |
|---|---|---|
| `app.current_scope` | `'platform'` / `'tenant'` | Middleware: `'platform'` solo en endpoints `/v1/platform/...` con token de rol `super_admin`; `'tenant'` en el resto |
| `app.current_employer_id` | UUID del tenant / vacío | Token del tenant; o, para `super_admin`, el `employer_id` de la ruta en una **vista de soporte** sobre un solo tenant |

Reglas:

1. **Tablas de plataforma** (`employers` en su administración global, `platform_audit_log` y las filas de `users` con rol `super_admin`): se administran (listar todos los tenants, insertar, cambiar `status`) solo cuando `app.current_scope = 'platform'`.
2. **Tablas de datos del tenant** (`attendance_events`, `attendance_adjustments`, `workday_summaries`, `disputes`, `incidents`, `employees`, `workplaces`, exportaciones, etc.): **siempre** exigen un `app.current_employer_id` concreto, sin importar el alcance. `app.current_scope = 'platform'` **no** abre acceso a datos de tenant. Nunca se permite una consulta sin tenant que mezcle filas de distintos empleadores, tampoco para `super_admin`.
3. **Métricas operativas por tenant:** los conteos globales (centros de trabajo, personas activas, último registro) se obtienen con funciones `SECURITY DEFINER` propiedad de `khronos_owner` que devuelven **solo agregados** por `employer_id` y solo son ejecutables con `app.current_scope = 'platform'`. No devuelven nombres, CURP ni eventos individuales.
4. **Vista de soporte:** `super_admin` fija `app.current_scope = 'platform'` y `app.current_employer_id = <tenant>`; la transacción se abre en modo **solo lectura** (`SET TRANSACTION READ ONLY`), exige `reason` y se registra en `platform_audit_log` (acción `support.view`). La única escritura permitida en soporte es generar exportaciones de cumplimiento STPS de ese tenant (vía endpoint propio, auditado).
5. Un token de tenant nunca puede fijar `app.current_scope = 'platform'`; el middleware lo deriva del rol verificado, nunca de encabezados o parámetros del cliente.

```sql
-- employers: el tenant ve/edita solo su propia fila; la plataforma administra todas
ALTER TABLE employers ENABLE ROW LEVEL SECURITY;
ALTER TABLE employers FORCE ROW LEVEL SECURITY;

CREATE POLICY employers_access ON employers
  USING (id = NULLIF(current_setting('app.current_employer_id', true), '')::uuid
         OR current_setting('app.current_scope', true) = 'platform')
  WITH CHECK (current_setting('app.current_scope', true) = 'platform'
         OR id = NULLIF(current_setting('app.current_employer_id', true), '')::uuid);

-- El tenant no puede cambiar su propio estado ni su trazabilidad de creación
CREATE TRIGGER employers_protect_platform_fields
  BEFORE UPDATE ON employers
  FOR EACH ROW EXECUTE FUNCTION khronos_employers_protect_platform_fields();
-- la función rechaza cambios de status, status_reason, status_changed_at_utc
-- y created_by_user_id si current_setting('app.current_scope', true) <> 'platform'

-- platform_audit_log: solo alcance de plataforma
ALTER TABLE platform_audit_log ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_audit_log FORCE ROW LEVEL SECURITY;
CREATE POLICY platform_only ON platform_audit_log
  USING (current_setting('app.current_scope', true) = 'platform')
  WITH CHECK (current_setting('app.current_scope', true) = 'platform');
```

La política de inserción de `employers` exige `app.current_scope = 'platform'` (un `INSERT` solo evalúa `WITH CHECK`; el alta siempre ocurre desde `/v1/platform/employers`). No existe `DELETE` sobre `employers`: archivar es cambiar `status` a `ARCHIVED` (spec 00 §2.1).

## 3. Protección append-only

**[DISEÑO]** aplicado a `attendance_events`, `attendance_adjustments`, `dispute_events`, `export_signatures`, `timestamp_seals`, `audit_log` y `platform_audit_log`. Aplica a **todos** los roles de base de datos y de aplicación, incluido `super_admin` (spec 00 §2.1).

```sql
CREATE OR REPLACE FUNCTION khronos_forbid_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'khronos: % sobre % no está permitido (tabla append-only)', TG_OP, TG_TABLE_NAME
    USING ERRCODE = 'insufficient_privilege';
END;
$$;

CREATE TRIGGER attendance_events_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON attendance_events
  FOR EACH STATEMENT EXECUTE FUNCTION khronos_forbid_mutation();
-- (PostgreSQL no permite TRUNCATE en triggers FOR EACH ROW; se usa FOR EACH STATEMENT,
--  que también cubre UPDATE y DELETE.)

REVOKE UPDATE, DELETE, TRUNCATE ON attendance_events FROM khronos_app, khronos_platform, khronos_readonly;
REVOKE DELETE, TRUNCATE ON employers FROM khronos_app, khronos_platform, khronos_readonly;
GRANT SELECT, INSERT ON attendance_events TO khronos_app;
```

`TRUNCATE` además exige ser dueño de la tabla; `khronos_app` no lo es. Las claves foráneas hacia tablas append-only usan `ON DELETE RESTRICT`.

## 4. Esquema

### 4.1 Organización y configuración

```sql
CREATE TABLE employers (
  id                               uuid PRIMARY KEY,
  legal_name                       text NOT NULL,                 -- STPS Cuarta II
  rfc                              text,
  employer_registration            text,                          -- registro patronal
  size_band                        text CHECK (size_band IN ('MICRO','SMALL','MEDIUM','LARGE')),
  retention_active_months          int  NOT NULL DEFAULT 12 CHECK (retention_active_months >= 12),
  retention_after_termination_months int NOT NULL DEFAULT 12 CHECK (retention_after_termination_months >= 12),
  geolocation_enabled              boolean NOT NULL DEFAULT false,
  status                           text NOT NULL DEFAULT 'ACTIVE'
                                   CHECK (status IN ('ACTIVE','SUSPENDED','ARCHIVED')),  -- spec 00 §2.1
  status_reason                    text,                          -- motivo del último cambio de estado
  status_changed_at_utc            timestamptz,
  created_by_user_id               uuid REFERENCES users(id),     -- super_admin que dio de alta el tenant
  created_at                       timestamptz NOT NULL DEFAULT now(),
  updated_at                       timestamptz NOT NULL DEFAULT now(),
  CHECK (rfc IS NOT NULL OR employer_registration IS NOT NULL),
  CHECK (status = 'ACTIVE' OR status_reason IS NOT NULL)
);
CREATE INDEX ON employers (status);
CREATE UNIQUE INDEX ON employers (rfc) WHERE rfc IS NOT NULL;

CREATE TABLE workplaces (
  id                    uuid PRIMARY KEY,
  employer_id           uuid NOT NULL REFERENCES employers(id),
  name                  text NOT NULL,
  timezone              text NOT NULL,             -- IANA, p. ej. 'America/Mexico_City'
  size_band             text CHECK (size_band IN ('MICRO','SMALL','MEDIUM','LARGE')),
  offline_enabled       boolean NOT NULL DEFAULT true,   -- permitir registro alternativo desde dispositivos personales
  clock_skew_tolerance_seconds int NOT NULL DEFAULT 120,
  business_day_cutoff   time,                      -- opcional
  created_at            timestamptz NOT NULL DEFAULT now(),
  UNIQUE (employer_id, id)
);
CREATE INDEX ON workplaces (employer_id);

CREATE TABLE shift_policies (
  id                     uuid PRIMARY KEY,
  employer_id            uuid NOT NULL REFERENCES employers(id),
  name                   text NOT NULL,
  shift_kind             text NOT NULL CHECK (shift_kind IN ('DAY','NIGHT','MIXED')),
  daily_ordinary_minutes int  NOT NULL CHECK (daily_ordinary_minutes > 0),
  weekly_distribution    jsonb,                    -- {"mon":480,...,"sun":0} o NULL
  working_days           smallint[] NOT NULL DEFAULT '{1,2,3,4,5}',
  created_at             timestamptz NOT NULL DEFAULT now(),
  UNIQUE (employer_id, id)
);

CREATE TABLE employees (
  id                 uuid PRIMARY KEY,
  employer_id        uuid NOT NULL REFERENCES employers(id),
  workplace_id       uuid NOT NULL,
  employee_number    text,
  full_name          text NOT NULL,                -- STPS Cuarta III
  curp               text NOT NULL CHECK (curp ~ '^[A-Z]{4}[0-9]{6}[HM][A-Z]{5}[A-Z0-9][0-9]$'),
  position           text NOT NULL,                -- puesto o categoría
  shift_policy_id    uuid,
  work_modality      text NOT NULL DEFAULT 'ONSITE' CHECK (work_modality IN ('ONSITE','HYBRID','REMOTE')),
  exemption_code     text,                         -- ver spec 00 §5.2
  registration_mode  text NOT NULL DEFAULT 'MANDATORY' CHECK (registration_mode IN ('MANDATORY','VOLUNTARY_EXEMPT')),
  hired_on           date,
  terminated_on      date,
  trained_on         date,
  retention_eligible_at date,                      -- calculado al dar de baja (D7)
  created_at         timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (employer_id, workplace_id) REFERENCES workplaces (employer_id, id),
  FOREIGN KEY (employer_id, shift_policy_id) REFERENCES shift_policies (employer_id, id),
  UNIQUE (employer_id, id),
  UNIQUE (employer_id, curp)
);

CREATE TABLE employee_agreements (           -- evidencia de acuerdo (LFT 132 XXXIV párr. 3; STPS Décima Primera I)
  id               uuid PRIMARY KEY,
  employer_id      uuid NOT NULL REFERENCES employers(id),
  employee_id      uuid,                     -- NULL si es evidencia de contrato colectivo
  kind             text NOT NULL CHECK (kind IN ('INDIVIDUAL_CONTRACT','COLLECTIVE_CONTRACT','INTERNAL_REGULATION','OTHER')),
  version          text,
  signed_on        date NOT NULL,
  document_sha256  bytea CHECK (document_sha256 IS NULL OR octet_length(document_sha256) = 32),
  storage_ref      text,
  recorded_by      uuid NOT NULL,
  recorded_at      timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id)
);

CREATE TABLE employer_dispute_policies (     -- D6
  employer_id      uuid PRIMARY KEY REFERENCES employers(id),
  window_days      int  NOT NULL DEFAULT 15 CHECK (window_days >= 1),
  day_count        text NOT NULL DEFAULT 'CALENDAR' CHECK (day_count IN ('CALENDAR','BUSINESS')),
  approver_roles   text[] NOT NULL DEFAULT '{hr_reviewer,employer_admin}',
  late_policy      text NOT NULL DEFAULT 'ALLOW_FLAGGED'
                   CHECK (late_policy IN ('ALLOW_FLAGGED','REQUIRE_ADMIN_OVERRIDE','REJECT')),
  updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE holidays (                      -- calendario para días hábiles (D6)
  id           uuid PRIMARY KEY,
  employer_id  uuid NOT NULL REFERENCES employers(id),
  holiday_date date NOT NULL,
  name         text NOT NULL,
  UNIQUE (employer_id, holiday_date)
);

CREATE TABLE incident_types (
  id           uuid PRIMARY KEY,
  employer_id  uuid NOT NULL REFERENCES employers(id),
  code         text NOT NULL,
  name         text NOT NULL,
  is_system    boolean NOT NULL DEFAULT false,
  active       boolean NOT NULL DEFAULT true,
  UNIQUE (employer_id, code),
  UNIQUE (employer_id, id)
);

CREATE TABLE incidents (
  id                uuid PRIMARY KEY,
  employer_id       uuid NOT NULL REFERENCES employers(id),
  employee_id       uuid NOT NULL,
  incident_type_id  uuid NOT NULL,
  attendance_event_id uuid,                  -- opcional
  work_date         date,
  date_from         date,
  date_to           date,
  description       text,
  reported_by_type  text NOT NULL CHECK (reported_by_type IN ('EMPLOYEE','USER','DEVICE','SYSTEM')),
  reported_by_id    uuid NOT NULL,
  recorded_at_utc   timestamptz NOT NULL,
  FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id),
  FOREIGN KEY (employer_id, incident_type_id) REFERENCES incident_types (employer_id, id)
);
```

`created_by_user_id` referencia `users`; como `users` referencia `employers`, la migración crea primero ambas tablas y agrega esta FK después. Cada cambio de `status` se registra en `platform_audit_log` con su motivo (§4.6).

Las tablas de organización (`employees`, `workplaces`, `shift_policies`, `incident_types`, políticas) admiten `UPDATE` de datos maestros (p. ej. cambio de puesto), pero cada cambio se registra en `audit_log` con valores anterior y nuevo **[DISEÑO]**. Las bajas son lógicas (`terminated_on`), nunca `DELETE`.

### 4.2 Identidades, dispositivos y sesiones

**[DISEÑO]** (detalle de autenticación en el [spec 02](02-api-y-autenticacion.md)).

```sql
CREATE TABLE users (                          -- cuentas de acceso (plataforma y tenant)
  id             uuid PRIMARY KEY,
  employer_id    uuid REFERENCES employers(id),  -- NULL solo para super_admin (alcance plataforma)
  employee_id    uuid,
  email          text,
  password_hash  text,                        -- Argon2id; NULL si usa otro mecanismo
  role           text NOT NULL CHECK (role IN ('super_admin','employer_admin','hr_reviewer','supervisor','employee')),
  invited_by_user_id uuid REFERENCES users(id), -- p. ej. super_admin que dio de alta al primer employer_admin
  auth_mechanism text NOT NULL CHECK (auth_mechanism IN ('PASSWORD','MOBILE_DEVICE','VERIFICATION_CODE','DIGITAL_CERTIFICATE','PASSKEY','CARD')),
  active         boolean NOT NULL DEFAULT true,
  created_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (employer_id, email),
  -- alcance plataforma vs tenant: super_admin sin tenant; todo rol de tenant con tenant
  CONSTRAINT users_scope_chk CHECK (
    (role = 'super_admin' AND employer_id IS NULL)
    OR (role <> 'super_admin' AND employer_id IS NOT NULL)
  )
);
-- UNIQUE (employer_id, email) no impide correos repetidos cuando employer_id es NULL
CREATE UNIQUE INDEX users_platform_email_uq ON users (lower(email)) WHERE employer_id IS NULL;

-- [DISEÑO] No se crea una tabla platform_users separada: users distingue el alcance con
-- employer_id y el CHECK users_scope_chk. Las filas con role = 'super_admin' solo son
-- visibles/administrables con app.current_scope = 'platform'; en alcance de tenant, RLS las oculta.
ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE users FORCE ROW LEVEL SECURITY;
CREATE POLICY users_scope ON users
  USING (employer_id = NULLIF(current_setting('app.current_employer_id', true), '')::uuid
         OR (current_setting('app.current_scope', true) = 'platform'
             AND (employer_id IS NULL OR role = 'employer_admin')))
  WITH CHECK (employer_id = NULLIF(current_setting('app.current_employer_id', true), '')::uuid
         OR (current_setting('app.current_scope', true) = 'platform'
             AND (role = 'super_admin' OR role = 'employer_admin')));
```

```sql
CREATE TABLE user_scopes (                    -- centros de trabajo asignados a supervisor
  employer_id  uuid NOT NULL,
  user_id      uuid NOT NULL REFERENCES users(id),
  workplace_id uuid NOT NULL,
  PRIMARY KEY (user_id, workplace_id)
);

CREATE TABLE devices (                        -- dispositivos móviles personales y kioscos
  id             uuid PRIMARY KEY,
  employer_id    uuid NOT NULL REFERENCES employers(id),
  kind           text NOT NULL CHECK (kind IN ('MOBILE','KIOSK','WEB')),
  employee_id    uuid,                        -- dueño si es personal
  workplace_id   uuid,                        -- ubicación si es kiosco
  public_key     bytea,                       -- llave pública del dispositivo (Ed25519), opcional
  platform       text CHECK (platform IN ('ANDROID','IOS','WEB')),
  last_server_time_utc timestamptz,           -- último contacto, para análisis de reloj
  revoked_at     timestamptz,
  created_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (employer_id, id)
);

CREATE TABLE refresh_sessions (
  id             uuid PRIMARY KEY,
  employer_id    uuid,
  user_id        uuid NOT NULL REFERENCES users(id),
  device_id      uuid,
  token_sha256   bytea NOT NULL,
  expires_at     timestamptz NOT NULL,
  revoked_at     timestamptz,
  created_at     timestamptz NOT NULL DEFAULT now()
);
```

### 4.3 Ledger de asistencia

```sql
CREATE TABLE ledger_heads (                   -- cabeza de la cadena por empleador
  employer_id   uuid PRIMARY KEY REFERENCES employers(id),
  last_seq_no   bigint NOT NULL DEFAULT 0,
  last_hash     bytea  NOT NULL              -- 32 bytes; génesis = 32 bytes 0x00
);

CREATE TABLE attendance_events (
  id                    uuid PRIMARY KEY,          -- UUID v7
  employer_id           uuid NOT NULL REFERENCES employers(id),
  seq_no                bigint NOT NULL,           -- consecutivo por empleador, empieza en 1
  employee_id           uuid NOT NULL,
  workplace_id          uuid NOT NULL,
  event_type            text NOT NULL CHECK (event_type IN ('CLOCK_IN','CLOCK_OUT','BREAK_START','BREAK_END')),
  modality              text NOT NULL CHECK (modality IN ('ONSITE','REMOTE')),   -- STPS Décima Primera II
  source                text NOT NULL CHECK (source IN ('ONLINE','OFFLINE_SYNC','KIOSK','ADMIN_ENTRY')),
  occurred_at_utc       timestamptz NOT NULL,      -- momento efectivo del evento
  recorded_at_utc       timestamptz NOT NULL,      -- momento en que el servidor lo incorporó (hora del servidor)
  client_reported_at_utc timestamptz,              -- hora de pared reportada por el cliente (solo evidencia)
  client_monotonic_ms   bigint,                    -- reloj monotónico del dispositivo al capturar (offline)
  client_anchor_server_utc timestamptz,            -- hora del servidor del último anclaje conocido por el cliente
  client_anchor_monotonic_ms bigint,
  device_id             uuid,
  device_seq            bigint,                    -- consecutivo local por dispositivo
  idempotency_key       text NOT NULL,
  clock_tampered        boolean NOT NULL DEFAULT false,
  requires_review       boolean NOT NULL DEFAULT false,
  review_reasons        text[] NOT NULL DEFAULT '{}',
  latitude              numeric(9,6),              -- solo si geolocation_enabled
  longitude             numeric(9,6),
  actor_type            text NOT NULL CHECK (actor_type IN ('EMPLOYEE','USER','DEVICE','SYSTEM')),
  actor_id              uuid NOT NULL,             -- quién generó/incorporó (no repudio)
  hash_version          smallint NOT NULL DEFAULT 1,
  prev_hash             bytea NOT NULL CHECK (octet_length(prev_hash) = 32),
  event_hash            bytea NOT NULL CHECK (octet_length(event_hash) = 32),
  FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id),
  FOREIGN KEY (employer_id, workplace_id) REFERENCES workplaces (employer_id, id),
  UNIQUE (employer_id, seq_no),
  UNIQUE (employer_id, event_hash)
);
CREATE INDEX ON attendance_events (employer_id, employee_id, occurred_at_utc);
CREATE INDEX ON attendance_events (employer_id, device_id, device_seq);
```

Semántica de tiempos:
- `recorded_at_utc`: hora del servidor al persistir; nunca viene del cliente **[LEGAL: STPS Séptima I]**.
- `occurred_at_utc`: en `ONLINE` y `KIOSK` en línea es igual a `recorded_at_utc`. En `OFFLINE_SYNC` es la hora original estimada del registro alternativo, y se conserva como **evidencia de la fecha y hora en que fue originalmente generado** **[LEGAL: STPS Séptima VI]**; la estimación y sus controles se describen en la sección 8 y en el [spec 03](03-clientes-y-modalidades.md).
- `ADMIN_ENTRY` **[DISEÑO]**: registro capturado por RH (p. ej. bitácora manual usada como registro alternativo, STPS Séptima II f). `occurred_at_utc` es la hora declarada, `requires_review = true` y `actor_id` identifica a quien lo capturó.

### 4.4 Ajustes, aclaraciones y proyecciones

```sql
CREATE TABLE disputes (
  id                 uuid PRIMARY KEY,
  employer_id        uuid NOT NULL REFERENCES employers(id),
  employee_id        uuid NOT NULL,
  attendance_event_id uuid REFERENCES attendance_events(id),
  work_date          date,
  reason             text NOT NULL,
  requested_change   jsonb,                   -- p. ej. {"event_type":"CLOCK_OUT","occurred_at_utc":"..."}
  status             text NOT NULL DEFAULT 'OPEN'
                     CHECK (status IN ('OPEN','UNDER_REVIEW','APPROVED','REJECTED','CANCELLED')),
  submitted_at_utc   timestamptz NOT NULL,
  deadline_date      date NOT NULL,           -- calculado con la política D6 vigente al enviar
  out_of_window      boolean NOT NULL DEFAULT false,
  override_by        uuid,                    -- si late_policy = REQUIRE_ADMIN_OVERRIDE
  resolved_at_utc    timestamptz,
  FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id)
);

CREATE TABLE dispute_events (                 -- historial append-only de la aclaración
  id             uuid PRIMARY KEY,
  employer_id    uuid NOT NULL REFERENCES employers(id),
  dispute_id     uuid NOT NULL REFERENCES disputes(id),
  from_status    text,
  to_status      text NOT NULL,
  actor_type     text NOT NULL,
  actor_id       uuid NOT NULL,
  comment        text,
  occurred_at_utc timestamptz NOT NULL
);

CREATE TABLE attendance_adjustments (         -- append-only
  id                  uuid PRIMARY KEY,
  employer_id         uuid NOT NULL REFERENCES employers(id),
  employee_id         uuid NOT NULL,
  target_event_id     uuid REFERENCES attendance_events(id),  -- evento corregido; NULL si agrega un evento faltante
  adjustment_kind     text NOT NULL CHECK (adjustment_kind IN ('MODIFY_TIME','MODIFY_TYPE','VOID_EVENT','ADD_MISSING_EVENT')),
  previous_value      jsonb,                  -- valor anterior (trazabilidad)
  new_value           jsonb,                  -- valor nuevo; NULL si VOID_EVENT
  work_date           date NOT NULL,
  reason              text NOT NULL,
  dispute_id          uuid REFERENCES disputes(id),
  incident_id         uuid REFERENCES incidents(id),
  actor_type          text NOT NULL,
  actor_id            uuid NOT NULL,
  recorded_at_utc     timestamptz NOT NULL,
  seq_no              bigint NOT NULL,        -- participa en la misma cadena del empleador
  prev_hash           bytea NOT NULL CHECK (octet_length(prev_hash) = 32),
  adjustment_hash     bytea NOT NULL CHECK (octet_length(adjustment_hash) = 32),
  FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id),
  UNIQUE (employer_id, seq_no)
);

CREATE TABLE workday_summaries (              -- proyección reconstruible
  employer_id          uuid NOT NULL REFERENCES employers(id),
  employee_id          uuid NOT NULL,
  work_date            date NOT NULL,
  workplace_id         uuid NOT NULL,
  timezone             text NOT NULL,
  started_at_utc       timestamptz,
  ended_at_utc         timestamptz,
  break_minutes        int NOT NULL DEFAULT 0,
  worked_minutes       int NOT NULL DEFAULT 0,
  ordinary_minutes     int NOT NULL DEFAULT 0,
  overtime_100_minutes int NOT NULL DEFAULT 0,
  overtime_200_minutes int NOT NULL DEFAULT 0,
  overtime_beyond_200_minutes int NOT NULL DEFAULT 0,
  sunday_worked        boolean NOT NULL DEFAULT false,
  modalities           text[] NOT NULL DEFAULT '{}',
  alerts               text[] NOT NULL DEFAULT '{}',
  requires_review      boolean NOT NULL DEFAULT false,
  incomplete           boolean NOT NULL DEFAULT false,  -- falta entrada o salida
  rules_year           smallint NOT NULL,
  projection_version   int NOT NULL,
  computed_at_utc      timestamptz NOT NULL,
  PRIMARY KEY (employer_id, employee_id, work_date)
);
```

- `disputes` es mutable solo en `status`, `resolved_at_utc` y `override_by`; cada transición se escribe en `dispute_events` (append-only).
- `workday_summaries` es una **proyección**: se puede borrar y recalcular sin perder información legal, porque se deriva del ledger y de los ajustes. Su recálculo es determinista (mismos insumos y misma `projection_version` → mismas filas). Por eso no es append-only. Las exportaciones firmadas conservan una copia de lo proyectado al momento de exportar.
- **Vista efectiva** **[DISEÑO]**: los eventos efectivos de una persona y día son los eventos originales con el último ajuste aplicable (`MODIFY_*`), sin los `VOID_EVENT`, más los `ADD_MISSING_EVENT`. "Último" = mayor `seq_no` del ajuste.

### 4.5 Exportaciones, sellos, auditoría e idempotencia

```sql
CREATE TABLE export_batches (
  id               uuid PRIMARY KEY,
  employer_id      uuid NOT NULL REFERENCES employers(id),
  employee_id      uuid,                      -- NULL = varios trabajadores (un archivo por trabajador dentro del lote)
  date_from        date NOT NULL,
  date_to          date NOT NULL,
  formats          text[] NOT NULL,           -- subconjunto de {'json','csv','pdf'}; siempre incluye 'pdf' y al menos uno de json/csv
  status           text NOT NULL CHECK (status IN ('PENDING','READY','FAILED')),
  requested_by     uuid NOT NULL,
  requested_at_utc timestamptz NOT NULL,
  chain_seq_to     bigint,                    -- último seq_no incluido
  chain_head_hash  bytea,                     -- event/adjustment hash en chain_seq_to
  manifest         jsonb,                     -- manifiesto canónico firmado
  storage_ref      text
);

CREATE TABLE export_files (
  id               uuid PRIMARY KEY,
  employer_id      uuid NOT NULL REFERENCES employers(id),
  export_batch_id  uuid NOT NULL REFERENCES export_batches(id),
  employee_id      uuid NOT NULL,
  format           text NOT NULL CHECK (format IN ('json','csv','pdf')),
  sha256           bytea NOT NULL CHECK (octet_length(sha256) = 32),
  size_bytes       bigint NOT NULL,
  storage_ref      text NOT NULL
);

CREATE TABLE export_signatures (              -- append-only
  id               uuid PRIMARY KEY,
  employer_id      uuid NOT NULL REFERENCES employers(id),
  export_batch_id  uuid NOT NULL REFERENCES export_batches(id),
  algorithm        text NOT NULL DEFAULT 'Ed25519',
  key_id           text NOT NULL,
  signature        bytea NOT NULL,
  signed_at_utc    timestamptz NOT NULL
);

CREATE TABLE signing_keys (                   -- llaves públicas; la privada vive fuera de la BD
  key_id           text PRIMARY KEY,
  employer_id      uuid REFERENCES employers(id),  -- NULL = llave del sistema Khronos
  algorithm        text NOT NULL DEFAULT 'Ed25519',
  public_key       bytea NOT NULL,
  certificate_pem  text,                      -- X.509 opcional
  valid_from       timestamptz NOT NULL,
  valid_to         timestamptz,
  revoked_at       timestamptz
);

CREATE TABLE timestamp_seals (                -- append-only
  id               uuid PRIMARY KEY,
  employer_id      uuid NOT NULL REFERENCES employers(id),
  seq_from         bigint NOT NULL,
  seq_to           bigint NOT NULL,
  head_hash        bytea NOT NULL,
  sealed_at_utc    timestamptz NOT NULL,
  method           text NOT NULL CHECK (method IN ('LOCAL_ED25519','RFC3161')),
  key_id           text,
  seal_signature   bytea,                     -- LOCAL_ED25519
  tsa_token        bytea,                     -- RFC3161 TimeStampToken (DER)
  tsa_url          text
);

CREATE TABLE audit_log (                      -- append-only
  id               uuid PRIMARY KEY,
  employer_id      uuid REFERENCES employers(id),
  actor_type       text NOT NULL CHECK (actor_type IN ('EMPLOYEE','USER','DEVICE','SYSTEM','PLATFORM')),
  actor_id         uuid,
  action           text NOT NULL,             -- p. ej. 'employee.update', 'export.download', 'auth.login'
  entity_type      text,
  entity_id        uuid,
  before_value     jsonb,
  after_value      jsonb,
  request_id       text,
  ip               inet,
  occurred_at_utc  timestamptz NOT NULL
);

CREATE TABLE idempotency_keys (
  employer_id      uuid NOT NULL REFERENCES employers(id),
  principal_id     uuid NOT NULL,             -- usuario o dispositivo que envía
  idempotency_key  text NOT NULL,
  endpoint         text NOT NULL,
  request_sha256   bytea NOT NULL,            -- hash del cuerpo canónico
  response_status  int,
  response_body    jsonb,
  resource_id      uuid,
  created_at_utc   timestamptz NOT NULL DEFAULT now(),
  expires_at_utc   timestamptz NOT NULL,      -- created + 7 días [DISEÑO]
  PRIMARY KEY (employer_id, principal_id, idempotency_key)
);
```

### 4.6 Bitácora de plataforma (modo Super Admin)

**[DISEÑO: D3, D5]** Toda acción de `super_admin` queda registrada para no repudio **[LEGAL: STPS Novena No repudio]**.

```sql
CREATE TABLE platform_audit_log (             -- append-only
  id                  uuid PRIMARY KEY,
  actor_user_id       uuid REFERENCES users(id),   -- super_admin; NULL solo para bootstrap por CLI (actor SYSTEM)
  actor_type          text NOT NULL DEFAULT 'SUPER_ADMIN' CHECK (actor_type IN ('SUPER_ADMIN','SYSTEM')),
  action              text NOT NULL,          -- 'tenant.create', 'tenant.update', 'tenant.suspend', 'tenant.reactivate',
                                              -- 'tenant.archive', 'tenant_admin.create', 'tenant_admin.activate',
                                              -- 'tenant_admin.deactivate', 'support.view', 'support.export',
                                              -- 'super_admin.bootstrap'
  target_employer_id  uuid REFERENCES employers(id),
  target_user_id      uuid REFERENCES users(id),   -- p. ej. employer_admin creado/desactivado
  reason              text,                   -- obligatorio en suspend/reactivate/archive y support.*
  metadata            jsonb NOT NULL DEFAULT '{}', -- p. ej. valores anterior/nuevo de status o configuración
  request_id          text,
  ip                  inet,
  created_at_utc      timestamptz NOT NULL,
  CHECK (action NOT IN ('tenant.suspend','tenant.reactivate','tenant.archive','support.view','support.export')
         OR (reason IS NOT NULL AND length(trim(reason)) > 0)),
  CHECK (actor_type = 'SYSTEM' OR actor_user_id IS NOT NULL)
);
CREATE INDEX ON platform_audit_log (target_employer_id, created_at_utc);
CREATE INDEX ON platform_audit_log (actor_user_id, created_at_utc);

CREATE TRIGGER platform_audit_log_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON platform_audit_log
  FOR EACH STATEMENT EXECUTE FUNCTION khronos_forbid_mutation();
REVOKE UPDATE, DELETE, TRUNCATE ON platform_audit_log FROM khronos_app, khronos_platform, khronos_readonly;
GRANT SELECT, INSERT ON platform_audit_log TO khronos_app, khronos_platform;
-- (RLS limita lectura y escritura a app.current_scope = 'platform'; la API usa el pool khronos_app) 
```

- `metadata` no guarda contraseñas, tokens ni invitaciones en claro.
- La acción de plataforma y su fila en `platform_audit_log` se escriben en la **misma transacción**: si no se puede auditar, la acción no se confirma.
- `audit_log` sigue siendo la bitácora de cada tenant; las acciones de soporte de `super_admin` dentro de un tenant se registran además en el `audit_log` de ese tenant con `actor_type = 'PLATFORM'`.

### 4.7 Bootstrap del primer `super_admin`

**[DISEÑO]**
- Comando de CLI en el mismo binario: `khronos bootstrap-super-admin`. Lee el correo y la contraseña inicial de variables de entorno (`KHRONOS_BOOTSTRAP_SUPERADMIN_EMAIL`, `KHRONOS_BOOTSTRAP_SUPERADMIN_PASSWORD`) o de un archivo montado (`KHRONOS_BOOTSTRAP_SUPERADMIN_PASSWORD_FILE`).
- **Nunca** hay contraseñas ni usuarios por defecto en el repositorio, en migraciones ni en la imagen Docker.
- Es idempotente y solo crea la cuenta si no existe ningún `super_admin`; si ya existe, termina sin cambios. Inserta `role = 'super_admin'`, `employer_id = NULL`, hash Argon2id, y registra `super_admin.bootstrap` en `platform_audit_log` con `actor_type = 'SYSTEM'`.
- La contraseña inicial debe cambiarse en el primer inicio de sesión; no se imprime en logs.

`signing_keys` y `refresh_sessions` no guardan secretos privados ni tokens en claro (solo hashes o llaves públicas).

## 5. Cadena de hashes SHA-256

**[DISEÑO: D5]** como medio de integridad y detección de alteraciones **[LEGAL: STPS Segunda VII, Séptima III, Novena Integridad]**.

### 5.1 Partición y secuencia

- Hay **una cadena por `employer_id`**. Participan `attendance_events` y `attendance_adjustments`, que comparten el espacio de `seq_no`.
- Para insertar, la transacción ejecuta `SELECT last_seq_no, last_hash FROM ledger_heads WHERE employer_id = $1 FOR UPDATE`. El bloqueo de fila **serializa** las inserciones del mismo empleador: asigna `seq_no = last_seq_no + 1`, `prev_hash = last_hash`, inserta y actualiza `ledger_heads`. Empleadores distintos no se bloquean entre sí.
- Si no existe la fila de `ledger_heads`, se crea al dar de alta el empleador con `last_seq_no = 0` y `last_hash` = 32 bytes `0x00` (génesis).

### 5.2 Serialización canónica (`hash_version = 1`)

El hash se calcula sobre una codificación binaria determinista, independiente de JSON y de la configuración regional:

```
event_hash = SHA-256( prev_hash || 0x1E || "attendance_event" || 0x1E || canonical_fields )
adjustment_hash = SHA-256( prev_hash || 0x1E || "attendance_adjustment" || 0x1E || canonical_fields )
```

`canonical_fields` = concatenación, en el orden indicado, de cada campo codificado como:
- `NULL` → byte `0x00`.
- Valor presente → byte `0x01` + longitud en bytes como entero sin signo de 4 bytes big-endian + bytes del valor.

Codificación de valores:
- Texto y UUID: UTF-8, UUID en minúsculas con guiones.
- Enteros: decimal ASCII sin ceros a la izquierda.
- Booleanos: `true` / `false`.
- Instantes: UTC con exactamente 6 decimales, formato `YYYY-MM-DDTHH:MM:SS.ffffffZ`. Antes de calcular el hash, el instante se trunca a microsegundos (precisión de `timestamptz`).
- Fechas: `YYYY-MM-DD`.
- Arreglos de texto (`review_reasons`): elementos ordenados lexicográficamente y unidos por `0x1F`.
- JSON (`previous_value`, `new_value`): JSON canónico según RFC 8785 (JCS).
- Decimales de geolocalización: 6 decimales fijos.

Orden de campos de `attendance_events`: `hash_version, employer_id, seq_no, id, employee_id, workplace_id, event_type, modality, source, occurred_at_utc, recorded_at_utc, client_reported_at_utc, client_monotonic_ms, client_anchor_server_utc, client_anchor_monotonic_ms, device_id, device_seq, idempotency_key, clock_tampered, requires_review, review_reasons, latitude, longitude, actor_type, actor_id`.

Orden de campos de `attendance_adjustments`: `employer_id, seq_no, id, employee_id, target_event_id, adjustment_kind, previous_value, new_value, work_date, reason, dispute_id, incident_id, actor_type, actor_id, recorded_at_utc`.

El cálculo se hace en Go (`internal/ledger`), no en triggers, para poder probarlo con vectores fijos. Debe existir un archivo de vectores de prueba (`backend/internal/ledger/testdata/hash_vectors.json`) con entradas y hashes esperados.

### 5.3 Verificación

Recorrer la cadena del empleador en orden `seq_no` (unión de eventos y ajustes), comprobar `seq_no` consecutivo desde 1, `prev_hash` igual al hash anterior, y recalcular cada hash. Devuelve el primer `seq_no` inconsistente. Expuesto en `GET /v1/audit/verify-chain` (spec 02).

## 6. Sellado de tiempo

**[DISEÑO: D5]**. La norma exige hora exacta automática **[LEGAL: STPS Séptima I]** y documentos íntegros **[LEGAL: STPS Novena]**, pero no exige un sellado de tiempo de tercero.

- **Hora autoritativa:** reloj del servidor, que debe estar sincronizado por NTP. Al arrancar y cada hora, el backend verifica el estado de sincronización del sistema (si está disponible) y registra en `audit_log` una advertencia `clock.unsync` si detecta desfase.
- **Sellos por lote:** un proceso programado (por defecto cada hora, y al generar una exportación) toma, por empleador, el rango `seq_from..seq_to` desde el último sello y escribe en `timestamp_seals` el `head_hash` de `seq_to` con `sealed_at_utc`.
- **Método `LOCAL_ED25519`** (por defecto): firma Ed25519 de la llave del sistema sobre la codificación canónica de `(employer_id, seq_from, seq_to, head_hash, sealed_at_utc)`.
- **Método `RFC3161`** (opcional, configurable por variable de entorno con la URL de una TSA): se envía el hash del mismo contenido y se guarda el `TimeStampToken`.
- Los sellos permiten demostrar que la cadena hasta `seq_to` existía en `sealed_at_utc`; no sustituyen a la cadena de hashes.

## 7. Zonas horarias y cortes de día

**[DISEÑO]**
- Todos los instantes se almacenan en `timestamptz` (PostgreSQL los guarda en UTC). La API los expone en RFC 3339 UTC con sufijo `Z`.
- Cada `workplace` tiene `timezone` IANA validada contra la base de datos de zonas (p. ej. `America/Mexico_City`, `America/Cancun`, `America/Tijuana`, `America/Hermosillo`, `America/Chihuahua`, `America/Ciudad_Juarez`, `America/Matamoros`, `America/Ojinaga`, `America/Bahia_Banderas`, `America/Mazatlan`, `America/Merida`, `America/Monterrey`).
- Fecha laboral, día de la semana, domingo y semana de cálculo se determinan convirtiendo a la zona del `workplace` del evento con la base IANA (incluye reglas históricas de horario de verano).
- Cambios de horario (horario de verano vigente en la frontera norte): la duración se calcula siempre como diferencia de instantes UTC, por lo que un turno que cruza el cambio dura las horas reales transcurridas.
- Turnos nocturnos que cruzan medianoche: `work_date` = fecha local del `CLOCK_IN` (spec 00 §4.6) **[SUPUESTO]**.
- Si una persona registra en un centro distinto al asignado, se usa la zona del `workplace_id` del evento.

## 8. Registros offline y evidencia de reloj

**[LEGAL: STPS Séptima VI]** los registros alternativos deben incorporarse preservando integridad, trazabilidad y evidencia de la hora original.

**[DISEÑO]** Para cada elemento offline la app envía: `client_reported_at_utc` (reloj de pared al capturar), `client_monotonic_ms`, `client_anchor_server_utc`, `client_anchor_monotonic_ms`, `device_id`, `device_seq` (ver spec 03).

El servidor calcula:
1. `estimated_occurred_at_utc = client_anchor_server_utc + (client_monotonic_ms − client_anchor_monotonic_ms)` si hay anclaje y el monotónico es válido (no hubo reinicio del dispositivo entre anclaje y captura).
2. Si existe estimación: `occurred_at_utc = estimated_occurred_at_utc`. Si `|client_reported_at_utc − estimated_occurred_at_utc| > clock_skew_tolerance_seconds` → `clock_tampered = true`.
3. Si no hay estimación (web sin monotónico persistente, reinicio): `occurred_at_utc = client_reported_at_utc` y `review_reasons` incluye `NO_MONOTONIC_ANCHOR`.
4. Validaciones que marcan `requires_review = true`: `occurred_at_utc > recorded_at_utc + tolerancia` (`FUTURE_TIME`); `occurred_at_utc` anterior al último evento sincronizado del mismo dispositivo o persona (`OUT_OF_ORDER`); `device_seq` no creciente (`DEVICE_SEQ_REGRESSION`); `clock_tampered`; demora de sincronización mayor a 72 h (`LATE_SYNC`, umbral **[DISEÑO]**).
5. Nunca se descarta un registro por estas marcas: se incorpora al ledger y queda visible para RH.

## 9. Migraciones

- Una migración goose por bloque lógico: roles y funciones → organización → identidades → ledger → ajustes/aclaraciones → proyecciones → exportaciones/sellos/auditoría/idempotencia → bitácora de plataforma → RLS y permisos (incluye `app.current_scope`) → semillas. El primer `super_admin` **no** se crea en migraciones (§4.7).
- Las semillas de catálogos (`incident_types` del sistema, `employer_dispute_policies` por defecto) se insertan al crear cada empleador.
- sqlc: consultas de tenant parametrizadas siempre con `employer_id` además de RLS (defensa en profundidad). Las consultas de plataforma sobre datos de tenant también llevan un `employer_id` concreto.
