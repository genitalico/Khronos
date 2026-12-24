# Base de datos de Khronos — Esquema canónico

**Proyecto:** Khronos · **Estado:** base obligatoria del esquema · **Fuente:** [spec 01 — Modelo de datos y ledger](specs/01-modelo-datos-y-ledger.md)

Este documento es el **contrato canónico del esquema de base de datos** de Khronos. Está sincronizado con [`docs/specs/01-modelo-datos-y-ledger.md`](specs/01-modelo-datos-y-ledger.md), del que reproduce fielmente tablas, columnas, tipos, restricciones, índices, triggers y políticas. Toda migración **goose** (`backend/db/migrations/`), toda consulta **sqlc** (`backend/db/queries/`) y todo código de `backend/` que lea o escriba en PostgreSQL **debe cumplir** este esquema.

Reglas de uso:

- Si este documento y el spec 01 difieren, **manda el spec 01**; la diferencia debe corregirse en el mismo cambio para que ambos queden sincronizados.
- No se agregan, renombran ni eliminan tablas, columnas o restricciones sin actualizar antes el spec 01 y este documento en el mismo commit.
- Como indica el spec 01, el SQL es normativo en su semántica: se pueden ajustar nombres de índices o tipos auxiliares siempre que se conserven columnas, restricciones, triggers y políticas.
- Convenciones de origen heredadas de los specs: **[LEGAL]** norma, **[DISEÑO]** decisión técnica, **[SUPUESTO]** interpretación no resuelta por la norma.
- Notación de columnas: **Sí** = `NOT NULL`; **No** = admite `NULL`. Las restricciones `CHECK` se transcriben tal como aparecen en el spec 01.

## 1. Resumen de tablas (27)

Jerarquía **[DISEÑO: D3]**: `Plataforma (super_admin) → Tenant / Empleador (employers) → Centro de trabajo (workplaces) → Persona trabajadora (employees)`.

Columna **Scope**:
- **Plataforma**: tabla administrada con `app.current_scope = 'platform'`.
- **Tenant (RLS)**: tabla de datos del tenant; siempre exige un `app.current_employer_id` concreto.
- **Mixta**: combina ambos alcances (ver sección 5.2).

Columna **Inmutabilidad**:
- **append-only**: trigger `BEFORE UPDATE OR DELETE OR TRUNCATE` que rechaza toda mutación.
- **sin DELETE**: admite `UPDATE`, pero nunca se borra.
- **mutable**: datos maestros con `UPDATE` auditado en `audit_log`.
- **proyección**: se puede borrar y recalcular.

| # | Tabla | Dominio | Scope | Inmutabilidad |
|---|---|---|---|---|
| 1 | `employers` | 1. Plataforma, usuarios y seguridad | Mixta: plataforma administra todas; el tenant ve/edita solo su fila | sin DELETE (archivar = `status = 'ARCHIVED'`) |
| 2 | `users` | 1. Plataforma, usuarios y seguridad | Mixta: filas `super_admin` solo con alcance plataforma; filas de tenant por `employer_id` | mutable (baja lógica con `active`) |
| 3 | `user_scopes` | 1. Plataforma, usuarios y seguridad | Tenant (RLS) | mutable |
| 4 | `refresh_sessions` | 1. Plataforma, usuarios y seguridad | Tenant (RLS); `employer_id` admite `NULL` | mutable (revocación con `revoked_at`) |
| 5 | `devices` | 1. Plataforma, usuarios y seguridad | Tenant (RLS) | mutable (revocación con `revoked_at`) |
| 6 | `platform_audit_log` | 1. Plataforma, usuarios y seguridad | Plataforma (política `platform_only`) | **append-only** |
| 7 | `workplaces` | 2. Organización, políticas y cumplimiento | Tenant (RLS) | mutable (auditado) |
| 8 | `shift_policies` | 2. Organización, políticas y cumplimiento | Tenant (RLS) | mutable (auditado) |
| 9 | `employees` | 2. Organización, políticas y cumplimiento | Tenant (RLS) | mutable (auditado); bajas lógicas (`terminated_on`), nunca `DELETE` |
| 10 | `employee_agreements` | 2. Organización, políticas y cumplimiento | Tenant (RLS) | evidencia; sin regla especial declarada |
| 11 | `employer_dispute_policies` | 2. Organización, políticas y cumplimiento | Tenant (RLS) | mutable (auditado) |
| 12 | `holidays` | 2. Organización, políticas y cumplimiento | Tenant (RLS) | mutable (auditado) |
| 13 | `incident_types` | 2. Organización, políticas y cumplimiento | Tenant (RLS) | mutable (auditado) |
| 14 | `ledger_heads` | 3. Ledger e idempotencia | Tenant (RLS) | mutable solo por la inserción encadenada (cabeza de la cadena) |
| 15 | `attendance_events` | 3. Ledger e idempotencia | Tenant (RLS) | **append-only** |
| 16 | `attendance_adjustments` | 3. Ledger e idempotencia | Tenant (RLS) | **append-only** |
| 17 | `idempotency_keys` | 3. Ledger e idempotencia | Tenant (RLS) | técnica (expira a los 7 días) |
| 18 | `incidents` | 4. Incidencias, aclaraciones y proyección | Tenant (RLS) | sin regla especial declarada |
| 19 | `disputes` | 4. Incidencias, aclaraciones y proyección | Tenant (RLS) | mutable solo en `status`, `resolved_at_utc` y `override_by` |
| 20 | `dispute_events` | 4. Incidencias, aclaraciones y proyección | Tenant (RLS) | **append-only** |
| 21 | `workday_summaries` | 4. Incidencias, aclaraciones y proyección | Tenant (RLS) | proyección reconstruible (se puede borrar y recalcular) |
| 22 | `export_batches` | 5. Exportación STPS, firma, sellado y auditoría | Tenant (RLS) | mutable en su ciclo (`status`) |
| 23 | `export_files` | 5. Exportación STPS, firma, sellado y auditoría | Tenant (RLS) | sin regla especial declarada |
| 24 | `export_signatures` | 5. Exportación STPS, firma, sellado y auditoría | Tenant (RLS) | **append-only** |
| 25 | `signing_keys` | 5. Exportación STPS, firma, sellado y auditoría | Mixta: `employer_id` admite `NULL` (llave del sistema Khronos) | mutable (revocación con `revoked_at`) |
| 26 | `timestamp_seals` | 5. Exportación STPS, firma, sellado y auditoría | Tenant (RLS) | **append-only** |
| 27 | `audit_log` | 5. Exportación STPS, firma, sellado y auditoría | Tenant (RLS); `employer_id` admite `NULL` | **append-only** |

Totales: **27 tablas**; **7 append-only** (`platform_audit_log`, `attendance_events`, `attendance_adjustments`, `dispute_events`, `export_signatures`, `timestamp_seals`, `audit_log`); `employers` sin `DELETE`.

## 2. Diagrama entidad–relación

```mermaid
erDiagram
    users ||--o{ employers : "crea (created_by_user_id, super_admin)"
    employers ||--o{ users : "cuentas del tenant"
    users ||--o{ users : "invita (invited_by_user_id)"
    users ||--o{ user_scopes : "alcance por centro"
    users ||--o{ refresh_sessions : "sesiones"
    users |o--o{ platform_audit_log : "actor (actor_user_id)"
    users |o--o{ platform_audit_log : "objetivo (target_user_id)"
    employers |o--o{ platform_audit_log : "objetivo (target_employer_id)"

    employers ||--o{ workplaces : "centros de trabajo"
    employers ||--o{ shift_policies : "horarios"
    employers ||--|| employer_dispute_policies : "politica 15 dias"
    employers ||--o{ holidays : "feriados"
    employers ||--o{ incident_types : "catalogo abierto"
    employers ||--o{ devices : "moviles / kioscos / web"
    workplaces ||--o{ employees : "adscrito a (FK compuesta)"
    shift_policies |o--o{ employees : "horario base (FK compuesta)"
    employees |o--o{ employee_agreements : "acuerdos (FK compuesta)"

    employers ||--|| ledger_heads : "cabeza SHA-256"
    employers ||--o{ attendance_events : "ledger"
    employees ||--o{ attendance_events : "fichajes (FK compuesta)"
    workplaces ||--o{ attendance_events : "lugar (FK compuesta)"
    employers ||--o{ attendance_adjustments : "ajustes"
    employees ||--o{ attendance_adjustments : "ajustes (FK compuesta)"
    attendance_events |o--o{ attendance_adjustments : "corrige (target_event_id)"
    employers ||--o{ idempotency_keys : "idempotencia HTTP"

    employers ||--o{ incidents : "incidencias"
    employees ||--o{ incidents : "incidencias (FK compuesta)"
    incident_types ||--o{ incidents : "tipo (FK compuesta)"
    employers ||--o{ disputes : "aclaraciones"
    employees ||--o{ disputes : "solicita (FK compuesta)"
    attendance_events |o--o{ disputes : "sobre evento"
    disputes ||--o{ dispute_events : "historial"
    disputes |o--o{ attendance_adjustments : "origina"
    incidents |o--o{ attendance_adjustments : "vincula"
    employers ||--o{ workday_summaries : "resumen reconstruible"

    employers ||--o{ export_batches : "lotes STPS"
    export_batches ||--o{ export_files : "JSON / CSV / PDF"
    export_batches ||--o{ export_signatures : "firma"
    employers |o--o{ signing_keys : "llaves publicas"
    employers ||--o{ timestamp_seals : "sellos de tiempo"
    employers |o--o{ audit_log : "auditoria del tenant"
```

Notas del diagrama:

- Solo se dibujan relaciones respaldadas por una clave foránea declarada en el spec 01. Varias columnas referencian otras tablas **sin FK declarada** en el spec: `users.employee_id`, `user_scopes.employer_id` y `user_scopes.workplace_id`, `devices.employee_id` y `devices.workplace_id`, `refresh_sessions.employer_id` y `refresh_sessions.device_id`, `incidents.attendance_event_id`, `workday_summaries.employee_id` y `workday_summaries.workplace_id`, `export_batches.employee_id` y `export_files.employee_id`. Se documentan en el diccionario tal como están; no se agregan FKs no previstas.
- `attendance_events` y `attendance_adjustments` comparten la cadena SHA-256 y el espacio de `seq_no` por empleador a través de `ledger_heads` (sección 5.4).
- `created_by_user_id` referencia `users`; como `users` referencia `employers`, la migración crea primero ambas tablas y agrega esta FK después.

## 3. Diccionario de tablas

### 3.1 Dominio 1 — Plataforma, usuarios y seguridad

#### 3.1.1 `employers`

Tenant: persona empleadora o razón social **[LEGAL: STPS Cuarta II]**; multi-tenant **[DISEÑO: D3]**.

- **PK:** `id`
- **Scope / inmutabilidad:** mixta; sin `DELETE` (`REVOKE DELETE, TRUNCATE ON employers FROM khronos_app, khronos_platform, khronos_readonly`).

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `legal_name` | `text` | Sí | STPS Cuarta II |
| `rfc` | `text` | No | |
| `employer_registration` | `text` | No | registro patronal |
| `size_band` | `text` | No | `CHECK (size_band IN ('MICRO','SMALL','MEDIUM','LARGE'))` |
| `retention_active_months` | `int` | Sí | `DEFAULT 12`, `CHECK (retention_active_months >= 12)` |
| `retention_after_termination_months` | `int` | Sí | `DEFAULT 12`, `CHECK (retention_after_termination_months >= 12)` |
| `geolocation_enabled` | `boolean` | Sí | `DEFAULT false` |
| `status` | `text` | Sí | `DEFAULT 'ACTIVE'`, `CHECK (status IN ('ACTIVE','SUSPENDED','ARCHIVED'))` (spec 00 §2.1) |
| `status_reason` | `text` | No | motivo del último cambio de estado |
| `status_changed_at_utc` | `timestamptz` | No | |
| `created_by_user_id` | `uuid` | No | `super_admin` que dio de alta el tenant |
| `created_at` | `timestamptz` | Sí | `DEFAULT now()` |
| `updated_at` | `timestamptz` | Sí | `DEFAULT now()` |

- **Restricciones de tabla:** `CHECK (rfc IS NOT NULL OR employer_registration IS NOT NULL)`; `CHECK (status = 'ACTIVE' OR status_reason IS NOT NULL)`.
- **FK:** `created_by_user_id REFERENCES users(id)`.
- **Índices:** `CREATE INDEX ON employers (status)`; `CREATE UNIQUE INDEX ON employers (rfc) WHERE rfc IS NOT NULL`.
- **Triggers / RLS:** `employers_protect_platform_fields` (`BEFORE UPDATE`); RLS `ENABLE` + `FORCE` con política `employers_access` (sección 5.2). Cada cambio de `status` se registra en `platform_audit_log` con su motivo.

#### 3.1.2 `users`

Cuentas de acceso de plataforma y de tenant **[DISEÑO]**. No existe una tabla `platform_users` separada: `users` distingue el alcance con `employer_id` y el `CHECK users_scope_chk`.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | No | `NULL` solo para `super_admin` (alcance plataforma) |
| `employee_id` | `uuid` | No | sin FK declarada |
| `email` | `text` | No | |
| `password_hash` | `text` | No | Argon2id; `NULL` si usa otro mecanismo |
| `role` | `text` | Sí | `CHECK (role IN ('super_admin','employer_admin','hr_reviewer','supervisor','employee'))` |
| `invited_by_user_id` | `uuid` | No | p. ej. `super_admin` que dio de alta al primer `employer_admin` |
| `auth_mechanism` | `text` | Sí | `CHECK (auth_mechanism IN ('PASSWORD','MOBILE_DEVICE','VERIFICATION_CODE','DIGITAL_CERTIFICATE','PASSKEY','CARD'))` |
| `active` | `boolean` | Sí | `DEFAULT true` |
| `created_at` | `timestamptz` | Sí | `DEFAULT now()` |

- **FK:** `employer_id REFERENCES employers(id)`; `invited_by_user_id REFERENCES users(id)`.
- **Únicas:** `UNIQUE (employer_id, email)`.
- **CHECK:** `CONSTRAINT users_scope_chk CHECK ((role = 'super_admin' AND employer_id IS NULL) OR (role <> 'super_admin' AND employer_id IS NOT NULL))`.
- **Índices:** `CREATE UNIQUE INDEX users_platform_email_uq ON users (lower(email)) WHERE employer_id IS NULL` (`UNIQUE (employer_id, email)` no impide correos repetidos cuando `employer_id` es `NULL`).
- **RLS:** `ENABLE` + `FORCE` con política `users_scope` (sección 5.2).

#### 3.1.3 `user_scopes`

Centros de trabajo asignados a un `supervisor`.

- **PK:** `(user_id, workplace_id)`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `employer_id` | `uuid` | Sí | sin FK declarada |
| `user_id` | `uuid` | Sí | |
| `workplace_id` | `uuid` | Sí | sin FK declarada |

- **FK:** `user_id REFERENCES users(id)`.

#### 3.1.4 `refresh_sessions`

Sesiones de refresco (solo se guarda el hash del token).

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | No | sin FK declarada |
| `user_id` | `uuid` | Sí | |
| `device_id` | `uuid` | No | sin FK declarada |
| `token_sha256` | `bytea` | Sí | |
| `expires_at` | `timestamptz` | Sí | |
| `revoked_at` | `timestamptz` | No | |
| `created_at` | `timestamptz` | Sí | `DEFAULT now()` |

- **FK:** `user_id REFERENCES users(id)`.

#### 3.1.5 `devices`

Dispositivos móviles personales y kioscos.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `kind` | `text` | Sí | `CHECK (kind IN ('MOBILE','KIOSK','WEB'))` |
| `employee_id` | `uuid` | No | dueño si es personal; sin FK declarada |
| `workplace_id` | `uuid` | No | ubicación si es kiosco; sin FK declarada |
| `public_key` | `bytea` | No | llave pública del dispositivo (Ed25519), opcional |
| `platform` | `text` | No | `CHECK (platform IN ('ANDROID','IOS','WEB'))` |
| `last_server_time_utc` | `timestamptz` | No | último contacto, para análisis de reloj |
| `revoked_at` | `timestamptz` | No | |
| `created_at` | `timestamptz` | Sí | `DEFAULT now()` |

- **FK:** `employer_id REFERENCES employers(id)`.
- **Únicas:** `UNIQUE (employer_id, id)`.

#### 3.1.6 `platform_audit_log`

Bitácora **append-only** de acciones de `super_admin` para no repudio **[DISEÑO: D3, D5]** **[LEGAL: STPS Novena No repudio]**.

- **PK:** `id`
- **Scope / inmutabilidad:** plataforma (política `platform_only`); **append-only** (trigger `platform_audit_log_append_only`).

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `actor_user_id` | `uuid` | No | `super_admin`; `NULL` solo para bootstrap por CLI (actor `SYSTEM`) |
| `actor_type` | `text` | Sí | `DEFAULT 'SUPER_ADMIN'`, `CHECK (actor_type IN ('SUPER_ADMIN','SYSTEM'))` |
| `action` | `text` | Sí | `'tenant.create'`, `'tenant.update'`, `'tenant.suspend'`, `'tenant.reactivate'`, `'tenant.archive'`, `'tenant_admin.create'`, `'tenant_admin.activate'`, `'tenant_admin.deactivate'`, `'support.view'`, `'support.export'`, `'super_admin.bootstrap'` |
| `target_employer_id` | `uuid` | No | |
| `target_user_id` | `uuid` | No | p. ej. `employer_admin` creado/desactivado |
| `reason` | `text` | No | obligatorio en suspend/reactivate/archive y `support.*` |
| `metadata` | `jsonb` | Sí | `DEFAULT '{}'`; p. ej. valores anterior/nuevo de `status` o configuración |
| `request_id` | `text` | No | |
| `ip` | `inet` | No | |
| `created_at_utc` | `timestamptz` | Sí | |

- **FK:** `actor_user_id REFERENCES users(id)`; `target_employer_id REFERENCES employers(id)`; `target_user_id REFERENCES users(id)`.
- **CHECK:** `CHECK (action NOT IN ('tenant.suspend','tenant.reactivate','tenant.archive','support.view','support.export') OR (reason IS NOT NULL AND length(trim(reason)) > 0))`; `CHECK (actor_type = 'SYSTEM' OR actor_user_id IS NOT NULL)`.
- **Índices:** `CREATE INDEX ON platform_audit_log (target_employer_id, created_at_utc)`; `CREATE INDEX ON platform_audit_log (actor_user_id, created_at_utc)`.
- **Permisos:** `REVOKE UPDATE, DELETE, TRUNCATE ON platform_audit_log FROM khronos_app, khronos_platform, khronos_readonly`; `GRANT SELECT, INSERT ON platform_audit_log TO khronos_app, khronos_platform`.
- **Reglas:** `metadata` no guarda contraseñas, tokens ni invitaciones en claro. La acción de plataforma y su fila en `platform_audit_log` se escriben en la **misma transacción**: si no se puede auditar, la acción no se confirma. Las acciones de soporte de `super_admin` dentro de un tenant se registran además en el `audit_log` de ese tenant con `actor_type = 'PLATFORM'`.

### 3.2 Dominio 2 — Organización, políticas y cumplimiento

Las tablas de organización (`employees`, `workplaces`, `shift_policies`, `incident_types`, políticas) admiten `UPDATE` de datos maestros (p. ej. cambio de puesto), pero cada cambio se registra en `audit_log` con valores anterior y nuevo **[DISEÑO]**. Las bajas son lógicas (`terminated_on`), nunca `DELETE`.

#### 3.2.1 `workplaces`

Centros de trabajo **[LEGAL: STPS Segunda II]**.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `name` | `text` | Sí | |
| `timezone` | `text` | Sí | IANA, p. ej. `'America/Mexico_City'` |
| `size_band` | `text` | No | `CHECK (size_band IN ('MICRO','SMALL','MEDIUM','LARGE'))` |
| `offline_enabled` | `boolean` | Sí | `DEFAULT true`; permitir registro alternativo desde dispositivos personales |
| `clock_skew_tolerance_seconds` | `int` | Sí | `DEFAULT 120` |
| `business_day_cutoff` | `time` | No | opcional |
| `created_at` | `timestamptz` | Sí | `DEFAULT now()` |

- **FK:** `employer_id REFERENCES employers(id)`.
- **Únicas:** `UNIQUE (employer_id, id)` (destino de FKs compuestas).
- **Índices:** `CREATE INDEX ON workplaces (employer_id)`.

#### 3.2.2 `shift_policies`

Tipo y distribución de jornada **[LEGAL: LFT art. 61; art. 58, segundo párrafo]**.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `name` | `text` | Sí | |
| `shift_kind` | `text` | Sí | `CHECK (shift_kind IN ('DAY','NIGHT','MIXED'))` |
| `daily_ordinary_minutes` | `int` | Sí | `CHECK (daily_ordinary_minutes > 0)` |
| `weekly_distribution` | `jsonb` | No | `{"mon":480,...,"sun":0}` o `NULL` |
| `working_days` | `smallint[]` | Sí | `DEFAULT '{1,2,3,4,5}'` |
| `created_at` | `timestamptz` | Sí | `DEFAULT now()` |

- **FK:** `employer_id REFERENCES employers(id)`.
- **Únicas:** `UNIQUE (employer_id, id)`.

#### 3.2.3 `employees`

Personas trabajadoras **[LEGAL: STPS Cuarta III]**.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `workplace_id` | `uuid` | Sí | |
| `employee_number` | `text` | No | |
| `full_name` | `text` | Sí | STPS Cuarta III |
| `curp` | `text` | Sí | `CHECK (curp ~ '^[A-Z]{4}[0-9]{6}[HM][A-Z]{5}[A-Z0-9][0-9]$')` |
| `position` | `text` | Sí | puesto o categoría |
| `shift_policy_id` | `uuid` | No | |
| `work_modality` | `text` | Sí | `DEFAULT 'ONSITE'`, `CHECK (work_modality IN ('ONSITE','HYBRID','REMOTE'))` |
| `exemption_code` | `text` | No | ver spec 00 §5.2 |
| `registration_mode` | `text` | Sí | `DEFAULT 'MANDATORY'`, `CHECK (registration_mode IN ('MANDATORY','VOLUNTARY_EXEMPT'))` |
| `hired_on` | `date` | No | |
| `terminated_on` | `date` | No | baja lógica |
| `trained_on` | `date` | No | |
| `retention_eligible_at` | `date` | No | calculado al dar de baja (D7) |
| `created_at` | `timestamptz` | Sí | `DEFAULT now()` |

- **FK:** `employer_id REFERENCES employers(id)`; **compuesta** `FOREIGN KEY (employer_id, workplace_id) REFERENCES workplaces (employer_id, id)`; **compuesta** `FOREIGN KEY (employer_id, shift_policy_id) REFERENCES shift_policies (employer_id, id)`.
- **Únicas:** `UNIQUE (employer_id, id)`; `UNIQUE (employer_id, curp)`.

#### 3.2.4 `employee_agreements`

Evidencia de acuerdo **[LEGAL: LFT 132 XXXIV párr. 3; STPS Décima Primera I]**.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `employee_id` | `uuid` | No | `NULL` si es evidencia de contrato colectivo |
| `kind` | `text` | Sí | `CHECK (kind IN ('INDIVIDUAL_CONTRACT','COLLECTIVE_CONTRACT','INTERNAL_REGULATION','OTHER'))` |
| `version` | `text` | No | |
| `signed_on` | `date` | Sí | |
| `document_sha256` | `bytea` | No | `CHECK (document_sha256 IS NULL OR octet_length(document_sha256) = 32)` |
| `storage_ref` | `text` | No | |
| `recorded_by` | `uuid` | Sí | sin FK declarada |
| `recorded_at` | `timestamptz` | Sí | `DEFAULT now()` |

- **FK:** `employer_id REFERENCES employers(id)`; **compuesta** `FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id)`.

#### 3.2.5 `employer_dispute_policies`

Política de aclaraciones por tenant (D6).

- **PK:** `employer_id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `employer_id` | `uuid` | Sí | PK |
| `window_days` | `int` | Sí | `DEFAULT 15`, `CHECK (window_days >= 1)` |
| `day_count` | `text` | Sí | `DEFAULT 'CALENDAR'`, `CHECK (day_count IN ('CALENDAR','BUSINESS'))` |
| `approver_roles` | `text[]` | Sí | `DEFAULT '{hr_reviewer,employer_admin}'` |
| `late_policy` | `text` | Sí | `DEFAULT 'ALLOW_FLAGGED'`, `CHECK (late_policy IN ('ALLOW_FLAGGED','REQUIRE_ADMIN_OVERRIDE','REJECT'))` |
| `updated_at` | `timestamptz` | Sí | `DEFAULT now()` |

- **FK:** `employer_id REFERENCES employers(id)`.

#### 3.2.6 `holidays`

Calendario para días hábiles (D6).

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `holiday_date` | `date` | Sí | |
| `name` | `text` | Sí | |

- **FK:** `employer_id REFERENCES employers(id)`.
- **Únicas:** `UNIQUE (employer_id, holiday_date)`.

#### 3.2.7 `incident_types`

Catálogo abierto de incidencias **[LEGAL: STPS Segunda VIII]**.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `code` | `text` | Sí | |
| `name` | `text` | Sí | |
| `is_system` | `boolean` | Sí | `DEFAULT false` |
| `active` | `boolean` | Sí | `DEFAULT true` |

- **FK:** `employer_id REFERENCES employers(id)`.
- **Únicas:** `UNIQUE (employer_id, code)`; `UNIQUE (employer_id, id)`.

### 3.3 Dominio 3 — Ledger e idempotencia

#### 3.3.1 `ledger_heads`

Cabeza de la cadena SHA-256 por empleador.

- **PK:** `employer_id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `employer_id` | `uuid` | Sí | PK |
| `last_seq_no` | `bigint` | Sí | `DEFAULT 0` |
| `last_hash` | `bytea` | Sí | 32 bytes; génesis = 32 bytes `0x00` |

- **FK:** `employer_id REFERENCES employers(id)`.
- **Uso:** se bloquea con `SELECT ... FOR UPDATE` al insertar (sección 5.4); se crea al dar de alta el empleador.

#### 3.3.2 `attendance_events`

Fichajes originales del ledger, **append-only**.

- **PK:** `id` (UUID v7)

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK, UUID v7 |
| `employer_id` | `uuid` | Sí | |
| `seq_no` | `bigint` | Sí | consecutivo por empleador, empieza en 1 |
| `employee_id` | `uuid` | Sí | |
| `workplace_id` | `uuid` | Sí | |
| `event_type` | `text` | Sí | `CHECK (event_type IN ('CLOCK_IN','CLOCK_OUT','BREAK_START','BREAK_END'))` |
| `modality` | `text` | Sí | `CHECK (modality IN ('ONSITE','REMOTE'))` (STPS Décima Primera II) |
| `source` | `text` | Sí | `CHECK (source IN ('ONLINE','OFFLINE_SYNC','KIOSK','ADMIN_ENTRY'))` |
| `occurred_at_utc` | `timestamptz` | Sí | momento efectivo del evento |
| `recorded_at_utc` | `timestamptz` | Sí | momento en que el servidor lo incorporó (hora del servidor) **[LEGAL: STPS Séptima I]** |
| `client_reported_at_utc` | `timestamptz` | No | hora de pared reportada por el cliente (solo evidencia) |
| `client_monotonic_ms` | `bigint` | No | reloj monotónico del dispositivo al capturar (offline) |
| `client_anchor_server_utc` | `timestamptz` | No | hora del servidor del último anclaje conocido por el cliente |
| `client_anchor_monotonic_ms` | `bigint` | No | |
| `device_id` | `uuid` | No | |
| `device_seq` | `bigint` | No | consecutivo local por dispositivo |
| `idempotency_key` | `text` | Sí | |
| `clock_tampered` | `boolean` | Sí | `DEFAULT false` |
| `requires_review` | `boolean` | Sí | `DEFAULT false` |
| `review_reasons` | `text[]` | Sí | `DEFAULT '{}'` |
| `latitude` | `numeric(9,6)` | No | solo si `geolocation_enabled` |
| `longitude` | `numeric(9,6)` | No | |
| `actor_type` | `text` | Sí | `CHECK (actor_type IN ('EMPLOYEE','USER','DEVICE','SYSTEM'))` |
| `actor_id` | `uuid` | Sí | quién generó/incorporó (no repudio) |
| `hash_version` | `smallint` | Sí | `DEFAULT 1` |
| `prev_hash` | `bytea` | Sí | `CHECK (octet_length(prev_hash) = 32)` |
| `event_hash` | `bytea` | Sí | `CHECK (octet_length(event_hash) = 32)` |

- **FK:** `employer_id REFERENCES employers(id)`; **compuesta** `FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id)`; **compuesta** `FOREIGN KEY (employer_id, workplace_id) REFERENCES workplaces (employer_id, id)`.
- **Únicas:** `UNIQUE (employer_id, seq_no)`; `UNIQUE (employer_id, event_hash)`.
- **Índices:** `CREATE INDEX ON attendance_events (employer_id, employee_id, occurred_at_utc)`; `CREATE INDEX ON attendance_events (employer_id, device_id, device_seq)`.
- **Triggers / permisos:** `attendance_events_append_only`; `REVOKE UPDATE, DELETE, TRUNCATE ON attendance_events FROM khronos_app, khronos_platform, khronos_readonly`; `GRANT SELECT, INSERT ON attendance_events TO khronos_app`.
- **Semántica de tiempos:** en `ONLINE` y `KIOSK` en línea, `occurred_at_utc = recorded_at_utc`. En `OFFLINE_SYNC`, `occurred_at_utc` es la hora original estimada del registro alternativo, conservada como evidencia de la fecha y hora en que fue originalmente generado **[LEGAL: STPS Séptima VI]**. En `ADMIN_ENTRY` **[DISEÑO]**, `occurred_at_utc` es la hora declarada, `requires_review = true` y `actor_id` identifica a quien lo capturó.

#### 3.3.3 `attendance_adjustments`

Correcciones trazables, **append-only**; participan en la misma cadena SHA-256 del empleador.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `employee_id` | `uuid` | Sí | |
| `target_event_id` | `uuid` | No | evento corregido; `NULL` si agrega un evento faltante |
| `adjustment_kind` | `text` | Sí | `CHECK (adjustment_kind IN ('MODIFY_TIME','MODIFY_TYPE','VOID_EVENT','ADD_MISSING_EVENT'))` |
| `previous_value` | `jsonb` | No | valor anterior (trazabilidad) |
| `new_value` | `jsonb` | No | valor nuevo; `NULL` si `VOID_EVENT` |
| `work_date` | `date` | Sí | |
| `reason` | `text` | Sí | |
| `dispute_id` | `uuid` | No | |
| `incident_id` | `uuid` | No | |
| `actor_type` | `text` | Sí | |
| `actor_id` | `uuid` | Sí | |
| `recorded_at_utc` | `timestamptz` | Sí | |
| `seq_no` | `bigint` | Sí | participa en la misma cadena del empleador |
| `prev_hash` | `bytea` | Sí | `CHECK (octet_length(prev_hash) = 32)` |
| `adjustment_hash` | `bytea` | Sí | `CHECK (octet_length(adjustment_hash) = 32)` |

- **FK:** `employer_id REFERENCES employers(id)`; **compuesta** `FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id)`; `target_event_id REFERENCES attendance_events(id)`; `dispute_id REFERENCES disputes(id)`; `incident_id REFERENCES incidents(id)`.
- **Únicas:** `UNIQUE (employer_id, seq_no)`.

#### 3.3.4 `idempotency_keys`

Idempotencia HTTP (`201` / `200` / `409`).

- **PK:** `(employer_id, principal_id, idempotency_key)`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `employer_id` | `uuid` | Sí | PK |
| `principal_id` | `uuid` | Sí | PK; usuario o dispositivo que envía |
| `idempotency_key` | `text` | Sí | PK |
| `endpoint` | `text` | Sí | |
| `request_sha256` | `bytea` | Sí | hash del cuerpo canónico |
| `response_status` | `int` | No | |
| `response_body` | `jsonb` | No | |
| `resource_id` | `uuid` | No | |
| `created_at_utc` | `timestamptz` | Sí | `DEFAULT now()` |
| `expires_at_utc` | `timestamptz` | Sí | created + 7 días **[DISEÑO]** |

- **FK:** `employer_id REFERENCES employers(id)`.

### 3.4 Dominio 4 — Incidencias, aclaraciones y proyección

#### 3.4.1 `incidents`

Incidencias registradas por persona y rango de fechas.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `employee_id` | `uuid` | Sí | |
| `incident_type_id` | `uuid` | Sí | |
| `attendance_event_id` | `uuid` | No | opcional; sin FK declarada |
| `work_date` | `date` | No | |
| `date_from` | `date` | No | |
| `date_to` | `date` | No | |
| `description` | `text` | No | |
| `reported_by_type` | `text` | Sí | `CHECK (reported_by_type IN ('EMPLOYEE','USER','DEVICE','SYSTEM'))` |
| `reported_by_id` | `uuid` | Sí | |
| `recorded_at_utc` | `timestamptz` | Sí | |

- **FK:** `employer_id REFERENCES employers(id)`; **compuesta** `FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id)`; **compuesta** `FOREIGN KEY (employer_id, incident_type_id) REFERENCES incident_types (employer_id, id)`.

#### 3.4.2 `disputes`

Solicitudes de aclaración de la persona trabajadora. Mutable solo en `status`, `resolved_at_utc` y `override_by`; cada transición se escribe en `dispute_events` (append-only).

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `employee_id` | `uuid` | Sí | |
| `attendance_event_id` | `uuid` | No | |
| `work_date` | `date` | No | |
| `reason` | `text` | Sí | |
| `requested_change` | `jsonb` | No | p. ej. `{"event_type":"CLOCK_OUT","occurred_at_utc":"..."}` |
| `status` | `text` | Sí | `DEFAULT 'OPEN'`, `CHECK (status IN ('OPEN','UNDER_REVIEW','APPROVED','REJECTED','CANCELLED'))` |
| `submitted_at_utc` | `timestamptz` | Sí | |
| `deadline_date` | `date` | Sí | calculado con la política D6 vigente al enviar |
| `out_of_window` | `boolean` | Sí | `DEFAULT false` |
| `override_by` | `uuid` | No | si `late_policy = REQUIRE_ADMIN_OVERRIDE` |
| `resolved_at_utc` | `timestamptz` | No | |

- **FK:** `employer_id REFERENCES employers(id)`; `attendance_event_id REFERENCES attendance_events(id)`; **compuesta** `FOREIGN KEY (employer_id, employee_id) REFERENCES employees (employer_id, id)`.

#### 3.4.3 `dispute_events`

Historial **append-only** de la aclaración.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `dispute_id` | `uuid` | Sí | |
| `from_status` | `text` | No | |
| `to_status` | `text` | Sí | |
| `actor_type` | `text` | Sí | |
| `actor_id` | `uuid` | Sí | |
| `comment` | `text` | No | |
| `occurred_at_utc` | `timestamptz` | Sí | |

- **FK:** `employer_id REFERENCES employers(id)`; `dispute_id REFERENCES disputes(id)`.

#### 3.4.4 `workday_summaries`

Proyección reconstruible por persona y día laboral. Se puede borrar y recalcular sin perder información legal, porque se deriva del ledger y de los ajustes; su recálculo es determinista (mismos insumos y misma `projection_version` → mismas filas). Por eso no es append-only. Las exportaciones firmadas conservan una copia de lo proyectado al momento de exportar.

- **PK:** `(employer_id, employee_id, work_date)`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `employer_id` | `uuid` | Sí | PK |
| `employee_id` | `uuid` | Sí | PK; sin FK declarada |
| `work_date` | `date` | Sí | PK |
| `workplace_id` | `uuid` | Sí | sin FK declarada |
| `timezone` | `text` | Sí | |
| `started_at_utc` | `timestamptz` | No | |
| `ended_at_utc` | `timestamptz` | No | |
| `break_minutes` | `int` | Sí | `DEFAULT 0` |
| `worked_minutes` | `int` | Sí | `DEFAULT 0` |
| `ordinary_minutes` | `int` | Sí | `DEFAULT 0` |
| `overtime_100_minutes` | `int` | Sí | `DEFAULT 0` |
| `overtime_200_minutes` | `int` | Sí | `DEFAULT 0` |
| `overtime_beyond_200_minutes` | `int` | Sí | `DEFAULT 0` |
| `sunday_worked` | `boolean` | Sí | `DEFAULT false` |
| `modalities` | `text[]` | Sí | `DEFAULT '{}'` |
| `alerts` | `text[]` | Sí | `DEFAULT '{}'` |
| `requires_review` | `boolean` | Sí | `DEFAULT false` |
| `incomplete` | `boolean` | Sí | `DEFAULT false`; falta entrada o salida |
| `rules_year` | `smallint` | Sí | |
| `projection_version` | `int` | Sí | |
| `computed_at_utc` | `timestamptz` | Sí | |

- **FK:** `employer_id REFERENCES employers(id)`.
- **Vista efectiva** **[DISEÑO]**: los eventos efectivos de una persona y día son los eventos originales con el último ajuste aplicable (`MODIFY_*`), sin los `VOID_EVENT`, más los `ADD_MISSING_EVENT`. "Último" = mayor `seq_no` del ajuste.

### 3.5 Dominio 5 — Exportación STPS, firma, sellado y auditoría

#### 3.5.1 `export_batches`

Solicitud y metadatos de cada exportación STPS.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `employee_id` | `uuid` | No | `NULL` = varios trabajadores (un archivo por trabajador dentro del lote); sin FK declarada |
| `date_from` | `date` | Sí | |
| `date_to` | `date` | Sí | |
| `formats` | `text[]` | Sí | subconjunto de `{'json','csv','pdf'}`; siempre incluye `'pdf'` y al menos uno de json/csv |
| `status` | `text` | Sí | `CHECK (status IN ('PENDING','READY','FAILED'))` |
| `requested_by` | `uuid` | Sí | |
| `requested_at_utc` | `timestamptz` | Sí | |
| `chain_seq_to` | `bigint` | No | último `seq_no` incluido |
| `chain_head_hash` | `bytea` | No | event/adjustment hash en `chain_seq_to` |
| `manifest` | `jsonb` | No | manifiesto canónico firmado |
| `storage_ref` | `text` | No | |

- **FK:** `employer_id REFERENCES employers(id)`.

#### 3.5.2 `export_files`

Archivos generados (`.json`, `.csv`, `.pdf`) con checksum SHA-256.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `export_batch_id` | `uuid` | Sí | |
| `employee_id` | `uuid` | Sí | sin FK declarada |
| `format` | `text` | Sí | `CHECK (format IN ('json','csv','pdf'))` |
| `sha256` | `bytea` | Sí | `CHECK (octet_length(sha256) = 32)` |
| `size_bytes` | `bigint` | Sí | |
| `storage_ref` | `text` | Sí | |

- **FK:** `employer_id REFERENCES employers(id)`; `export_batch_id REFERENCES export_batches(id)`.

#### 3.5.3 `export_signatures`

Firma del lote, **append-only**.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `export_batch_id` | `uuid` | Sí | |
| `algorithm` | `text` | Sí | `DEFAULT 'Ed25519'` |
| `key_id` | `text` | Sí | |
| `signature` | `bytea` | Sí | |
| `signed_at_utc` | `timestamptz` | Sí | |

- **FK:** `employer_id REFERENCES employers(id)`; `export_batch_id REFERENCES export_batches(id)`.

#### 3.5.4 `signing_keys`

Llaves públicas de verificación; la privada vive fuera de la BD.

- **PK:** `key_id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `key_id` | `text` | Sí | PK |
| `employer_id` | `uuid` | No | `NULL` = llave del sistema Khronos |
| `algorithm` | `text` | Sí | `DEFAULT 'Ed25519'` |
| `public_key` | `bytea` | Sí | |
| `certificate_pem` | `text` | No | X.509 opcional |
| `valid_from` | `timestamptz` | Sí | |
| `valid_to` | `timestamptz` | No | |
| `revoked_at` | `timestamptz` | No | |

- **FK:** `employer_id REFERENCES employers(id)`.

#### 3.5.5 `timestamp_seals`

Sellos de tiempo sobre la cadena del ledger, **append-only**.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | Sí | |
| `seq_from` | `bigint` | Sí | |
| `seq_to` | `bigint` | Sí | |
| `head_hash` | `bytea` | Sí | |
| `sealed_at_utc` | `timestamptz` | Sí | |
| `method` | `text` | Sí | `CHECK (method IN ('LOCAL_ED25519','RFC3161'))` |
| `key_id` | `text` | No | |
| `seal_signature` | `bytea` | No | `LOCAL_ED25519` |
| `tsa_token` | `bytea` | No | RFC3161 TimeStampToken (DER) |
| `tsa_url` | `text` | No | |

- **FK:** `employer_id REFERENCES employers(id)`.
- **Uso:** un proceso programado (por defecto cada hora, y al generar una exportación) toma, por empleador, el rango `seq_from..seq_to` desde el último sello y escribe el `head_hash` de `seq_to` con `sealed_at_utc`.

#### 3.5.6 `audit_log`

Bitácora **append-only** de cada tenant.

- **PK:** `id`

| Columna | Tipo | Nulo | Default / restricción |
|---|---|---|---|
| `id` | `uuid` | Sí | PK |
| `employer_id` | `uuid` | No | |
| `actor_type` | `text` | Sí | `CHECK (actor_type IN ('EMPLOYEE','USER','DEVICE','SYSTEM','PLATFORM'))` |
| `actor_id` | `uuid` | No | |
| `action` | `text` | Sí | p. ej. `'employee.update'`, `'export.download'`, `'auth.login'` |
| `entity_type` | `text` | No | |
| `entity_id` | `uuid` | No | |
| `before_value` | `jsonb` | No | |
| `after_value` | `jsonb` | No | |
| `request_id` | `text` | No | |
| `ip` | `inet` | No | |
| `occurred_at_utc` | `timestamptz` | Sí | |

- **FK:** `employer_id REFERENCES employers(id)`.

## 4. Relaciones y claves foráneas

### 4.1 Llaves foráneas compuestas `(employer_id, id)`

Impiden a nivel SQL que una fila de un tenant apunte a una fila de otro tenant, además de RLS.

| Tabla origen | FK compuesta | Tabla destino (requiere `UNIQUE (employer_id, id)`) |
|---|---|---|
| `employees` | `(employer_id, workplace_id)` | `workplaces (employer_id, id)` |
| `employees` | `(employer_id, shift_policy_id)` | `shift_policies (employer_id, id)` |
| `employee_agreements` | `(employer_id, employee_id)` | `employees (employer_id, id)` |
| `incidents` | `(employer_id, employee_id)` | `employees (employer_id, id)` |
| `incidents` | `(employer_id, incident_type_id)` | `incident_types (employer_id, id)` |
| `attendance_events` | `(employer_id, employee_id)` | `employees (employer_id, id)` |
| `attendance_events` | `(employer_id, workplace_id)` | `workplaces (employer_id, id)` |
| `disputes` | `(employer_id, employee_id)` | `employees (employer_id, id)` |
| `attendance_adjustments` | `(employer_id, employee_id)` | `employees (employer_id, id)` |

Tablas con `UNIQUE (employer_id, id)` declarada: `workplaces`, `shift_policies`, `employees`, `incident_types`, `devices`.

### 4.2 Llaves foráneas simples

| Tabla origen | Columna | Tabla destino |
|---|---|---|
| `employers` | `created_by_user_id` | `users(id)` (se agrega después de crear ambas tablas) |
| `users` | `employer_id` | `employers(id)` |
| `users` | `invited_by_user_id` | `users(id)` |
| `user_scopes` | `user_id` | `users(id)` |
| `refresh_sessions` | `user_id` | `users(id)` |
| `workplaces`, `shift_policies`, `employees`, `employee_agreements`, `employer_dispute_policies`, `holidays`, `incident_types`, `devices`, `ledger_heads`, `attendance_events`, `attendance_adjustments`, `idempotency_keys`, `incidents`, `disputes`, `dispute_events`, `workday_summaries`, `export_batches`, `export_files`, `export_signatures`, `signing_keys`, `timestamp_seals`, `audit_log` | `employer_id` | `employers(id)` |
| `disputes` | `attendance_event_id` | `attendance_events(id)` |
| `dispute_events` | `dispute_id` | `disputes(id)` |
| `attendance_adjustments` | `target_event_id` | `attendance_events(id)` |
| `attendance_adjustments` | `dispute_id` | `disputes(id)` |
| `attendance_adjustments` | `incident_id` | `incidents(id)` |
| `export_files` | `export_batch_id` | `export_batches(id)` |
| `export_signatures` | `export_batch_id` | `export_batches(id)` |
| `platform_audit_log` | `actor_user_id` | `users(id)` |
| `platform_audit_log` | `target_employer_id` | `employers(id)` |
| `platform_audit_log` | `target_user_id` | `users(id)` |

Las claves foráneas hacia tablas append-only usan `ON DELETE RESTRICT`.

## 5. Invariantes transversales de base de datos

### 5.1 Roles de base de datos

| Rol | Uso | Atributos |
|---|---|---|
| `khronos_owner` | Ejecuta migraciones goose | Dueño de tablas; no se usa en tiempo de ejecución |
| `khronos_app` | Pool `pgx/v5` de la API | `NOSUPERUSER NOBYPASSRLS`, no dueño de tablas, sin `DELETE`/`UPDATE` sobre tablas append-only |
| `khronos_platform` | Operaciones de plataforma del modo Super Admin (alta y administración de tenants, bootstrap) y tareas programadas de sellado | `NOBYPASSRLS`; administra tablas de plataforma solo con `app.current_scope = 'platform'`; sin `UPDATE`/`DELETE` sobre tablas append-only |
| `khronos_readonly` | Soporte / verificación | Solo `SELECT`, `NOBYPASSRLS` |

### 5.2 Protección append-only

**[DISEÑO]** aplicado a las **7 tablas append-only**: `attendance_events`, `attendance_adjustments`, `dispute_events`, `export_signatures`, `timestamp_seals`, `audit_log` y `platform_audit_log`. Aplica a **todos** los roles de base de datos y de aplicación, incluido `super_admin` (spec 00 §2.1) **[LEGAL: STPS Segunda VII]**.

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

- Cada una de las 7 tablas lleva un trigger equivalente (`<tabla>_append_only`) `BEFORE UPDATE OR DELETE OR TRUNCATE ... FOR EACH STATEMENT`.
- `TRUNCATE` además exige ser dueño de la tabla; `khronos_app` no lo es.
- **`employers` sin `DELETE`:** no existe `DELETE` sobre `employers`; archivar es cambiar `status` a `ARCHIVED` (spec 00 §2.1).
- Las bajas de personas son lógicas (`terminated_on`), nunca `DELETE`.

### 5.3 Row-Level Security (RLS)

**[DISEÑO: D3]** Todas las tablas con `employer_id` activan `ENABLE ROW LEVEL SECURITY` y `FORCE ROW LEVEL SECURITY` (para que aplique incluso al dueño en consultas accidentales).

```sql
-- Patrón aplicado a cada tabla de tenant
ALTER TABLE attendance_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE attendance_events FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON attendance_events
  USING (employer_id = NULLIF(current_setting('app.current_employer_id', true), '')::uuid)
  WITH CHECK (employer_id = NULLIF(current_setting('app.current_employer_id', true), '')::uuid);
```

Variables de sesión:

| Variable de sesión | Valores | Quién la fija |
|---|---|---|
| `app.current_scope` | `'platform'` / `'tenant'` | Middleware: `'platform'` solo en endpoints `/v1/platform/...` con token de rol `super_admin`; `'tenant'` en el resto. Si no se fija, se trata como `'tenant'` |
| `app.current_employer_id` | UUID del tenant / vacío | Token del tenant; o, para `super_admin`, el `employer_id` de la ruta en una **vista de soporte** sobre un solo tenant |

Reglas de ejecución:

- Cada petición autenticada abre una transacción `pgx` y ejecuta `SELECT set_config('app.current_employer_id', $1, true)` (equivalente a `SET LOCAL`), con el `employer_id` **tomado del token**, nunca de un parámetro del cliente. Al terminar la transacción el valor se descarta, por lo que es seguro con pool de conexiones.
- `current_setting(..., true)` devuelve `NULL` si no se fijó; la política entonces no deja ver ni escribir ninguna fila (**denegar por defecto**).
- La tabla `employers` usa `id` como clave de tenant: política `id = current_setting(...)`, ampliada para plataforma (`employers_access`).
- **Tablas de plataforma** (`employers` en su administración global, `platform_audit_log` y las filas de `users` con rol `super_admin`): se administran solo cuando `app.current_scope = 'platform'`.
- **Tablas de datos del tenant** (`attendance_events`, `attendance_adjustments`, `workday_summaries`, `disputes`, `incidents`, `employees`, `workplaces`, exportaciones, etc.): **siempre** exigen un `app.current_employer_id` concreto, sin importar el alcance. `app.current_scope = 'platform'` **no** abre acceso a datos de tenant. Nunca se permite una consulta sin tenant que mezcle filas de distintos empleadores, tampoco para `super_admin`.
- **Métricas operativas por tenant:** conteos globales con funciones `SECURITY DEFINER` propiedad de `khronos_owner` que devuelven **solo agregados** por `employer_id` y solo son ejecutables con `app.current_scope = 'platform'`. No devuelven nombres, CURP ni eventos individuales.
- **Vista de soporte:** `super_admin` fija `app.current_scope = 'platform'` y `app.current_employer_id = <tenant>`; la transacción se abre en modo **solo lectura** (`SET TRANSACTION READ ONLY`), exige `reason` y se registra en `platform_audit_log` (acción `support.view`). La única escritura permitida en soporte es generar exportaciones de cumplimiento STPS de ese tenant (vía endpoint propio, auditado).
- Un token de tenant nunca puede fijar `app.current_scope = 'platform'`; el middleware lo deriva del rol verificado, nunca de encabezados o parámetros del cliente.
- El alta de un nuevo empleador se hace desde `/v1/platform/employers` con `app.current_scope = 'platform'`; inserta en `employers`, siembra sus catálogos base y `ledger_heads`, opcionalmente crea el primer `employer_admin`, y registra la acción en `platform_audit_log` en la misma transacción.
- sqlc: consultas de tenant parametrizadas siempre con `employer_id` además de RLS (defensa en profundidad). Las consultas de plataforma sobre datos de tenant también llevan un `employer_id` concreto.

Políticas específicas:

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

La política de inserción de `employers` exige `app.current_scope = 'platform'` (un `INSERT` solo evalúa `WITH CHECK`; el alta siempre ocurre desde `/v1/platform/employers`).

```sql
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

**`users_scope_chk`:** `super_admin` siempre sin tenant (`employer_id IS NULL`) y todo rol de tenant siempre con tenant (`employer_id IS NOT NULL`). Las filas con `role = 'super_admin'` solo son visibles/administrables con `app.current_scope = 'platform'`; en alcance de tenant, RLS las oculta.

### 5.4 Ciclo de vida del tenant (`employers.status`)

Estados **[DISEÑO]** (spec 00 §2.1, referenciado por el spec 01): `CHECK (status IN ('ACTIVE','SUSPENDED','ARCHIVED'))`, con `CHECK (status = 'ACTIVE' OR status_reason IS NOT NULL)`. Solo la plataforma cambia `status` (trigger `employers_protect_platform_fields`), siempre con motivo, y cada cambio se registra en `platform_audit_log`.

| Estado | Efecto sobre lecturas y escrituras |
|---|---|
| `ACTIVE` | Operación normal |
| `SUSPENDED` | Bloquea **nuevos fichajes en línea** y la **operación normal de escritura** del tenant (altas/ediciones de configuración, personas, centros, incidencias, aclaraciones, ajustes, usuarios, dispositivos). Conserva intactos todos sus registros históricos y permite la **exportación de cumplimiento STPS**. Los **registros alternativos capturados offline antes de la suspensión** se incorporan al sincronizar (`POST /v1/attendance/batch-sync`), con `requires_review = true` y la marca `TENANT_SUSPENDED_SYNC`, porque no se puede descartar un registro **[LEGAL: STPS Séptima VI; Segunda VII]** **[SUPUESTO]** |
| `ARCHIVED` | Igual que `SUSPENDED`, y además las cuentas del tenant no pueden iniciar sesión; solo `super_admin` puede consultar métricas y generar la exportación de cumplimiento. Nada se borra |

Una suspensión o archivado **nunca** borra, oculta ni impide exportar registros **[LEGAL: STPS Octava; Tercera, segundo párrafo; LFT art. 132 XXXIV, párr. 1]**. La restricción de escritura por estado del tenant la aplica la capa de aplicación (errores `403` `TENANT_SUSPENDED` / `TENANT_ARCHIVED`, spec 02); en la base de datos se reflejan las columnas de `employers` y la conservación de los registros.

### 5.5 Cadena de hashes SHA-256

**[DISEÑO: D5]** como medio de integridad y detección de alteraciones **[LEGAL: STPS Segunda VII, Séptima III, Novena Integridad]**.

**Partición y secuencia**
- Hay **una cadena por `employer_id`**. Participan `attendance_events` y `attendance_adjustments`, que comparten el espacio de `seq_no`.
- Para insertar, la transacción ejecuta `SELECT last_seq_no, last_hash FROM ledger_heads WHERE employer_id = $1 FOR UPDATE`. El bloqueo de fila **serializa** las inserciones del mismo empleador: asigna `seq_no = last_seq_no + 1`, `prev_hash = last_hash`, inserta y actualiza `ledger_heads`. Empleadores distintos no se bloquean entre sí.
- Si no existe la fila de `ledger_heads`, se crea al dar de alta el empleador con `last_seq_no = 0` y `last_hash` = 32 bytes `0x00` (génesis).

**Serialización canónica (`hash_version = 1`)**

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

El cálculo se hace en Go (`internal/ledger`), no en triggers, para poder probarlo con vectores fijos (`backend/internal/ledger/testdata/hash_vectors.json`).

**Verificación:** recorrer la cadena del empleador en orden `seq_no` (unión de eventos y ajustes), comprobar `seq_no` consecutivo desde 1, `prev_hash` igual al hash anterior, y recalcular cada hash. Devuelve el primer `seq_no` inconsistente. Expuesto en `GET /v1/audit/verify-chain` (spec 02).

### 5.6 Otras reglas del esquema

- Identificadores `UUID` versión 7 generados por la aplicación **[DISEÑO]**.
- Todos los instantes se almacenan en `timestamptz` (UTC); cada `workplace` tiene `timezone` IANA. Turnos nocturnos: `work_date` = fecha local del `CLOCK_IN` **[SUPUESTO]**.
- `signing_keys` y `refresh_sessions` no guardan secretos privados ni tokens en claro (solo hashes o llaves públicas).
- **Bootstrap del primer `super_admin`:** comando `khronos bootstrap-super-admin`; el primer `super_admin` **no** se crea en migraciones. Nunca hay contraseñas ni usuarios por defecto en el repositorio, migraciones ni imagen.
- **Migraciones goose**, una por bloque lógico: roles y funciones → organización → identidades → ledger → ajustes/aclaraciones → proyecciones → exportaciones/sellos/auditoría/idempotencia → bitácora de plataforma → RLS y permisos (incluye `app.current_scope`) → semillas. Las semillas de catálogos (`incident_types` del sistema, `employer_dispute_policies` por defecto) se insertan al crear cada empleador.
