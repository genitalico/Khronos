# Spec 05 — Pruebas e invariantes

**Proyecto:** Khronos · Depende de: specs [00](00-dominio-y-cumplimiento.md), [01](01-modelo-datos-y-ledger.md), [02](02-api-y-autenticacion.md), [03](03-clientes-y-modalidades.md), [04](04-portal-aclaraciones-y-exportacion.md)

Las pruebas de este spec son **obligatorias antes de cualquier merge a `main` o release**. Las invariantes protegen la inalterabilidad, trazabilidad y no repudio **[LEGAL: STPS Segunda VII, Séptima III, Novena]**; las técnicas concretas (ledger, hash chain, RLS, idempotencia) son **[DISEÑO]**.

## 1. Invariantes y pruebas

### 1.1 Inmutabilidad en base de datos

| ID | Prueba | Resultado esperado |
|---|---|---|
| INV-01 | Con `khronos_app`: `UPDATE attendance_events SET occurred_at_utc = ...` | Error (permiso denegado) |
| INV-02 | Con `khronos_owner`: `UPDATE` y `DELETE` sobre `attendance_events` | Excepción del trigger `khronos_forbid_mutation` |
| INV-03 | `TRUNCATE attendance_events` | Falla |
| INV-04 | Repetir INV-01..03 para `attendance_adjustments`, `dispute_events`, `export_signatures`, `timestamp_seals`, `audit_log`, `platform_audit_log` | Falla siempre |
| INV-05 | `DELETE` de `employees` o `employers` con eventos asociados | Falla por FK `RESTRICT` / permisos |
| INV-06 | Tras un intento fallido, la fila original y su `event_hash` no cambian | Idénticos |
| INV-07 | Con `khronos_platform` y con sesión `app.current_scope = 'platform'`: `UPDATE`/`DELETE` sobre `attendance_events`, `attendance_adjustments`, `audit_log` y `platform_audit_log` | Falla por permisos o por el trigger `khronos_forbid_mutation` |

### 1.2 Idempotencia

| ID | Prueba | Resultado esperado |
|---|---|---|
| IDEMP-01 | 10 peticiones paralelas a `POST /v1/attendance/events` con la misma `Idempotency-Key` y mismo payload | Exactamente 1 fila nueva; una respuesta `201`, las demás `200` con el mismo `id` |
| IDEMP-02 | Misma llave con payload distinto | `409 IDEMPOTENCY_CONFLICT`; sin fila nueva |
| IDEMP-03 | Sin encabezado | `400 IDEMPOTENCY_KEY_REQUIRED` |
| IDEMP-04 | Misma llave usada por otro principal u otro empleador | Se trata como llave distinta (ámbito `employer_id + principal_id`) |
| IDEMP-05 | `batch-sync` reenviado completo tras corte de red | Todos `DUPLICATE`; ningún duplicado en el ledger |

### 1.3 Cadena de hashes SHA-256

| ID | Prueba | Resultado esperado |
|---|---|---|
| HASH-01 | Vectores fijos de `hash_vectors.json` | Hashes esperados exactos |
| HASH-02 | 50 inserciones concurrentes de varios empleados del mismo empleador | `seq_no` 1..N sin huecos ni repetidos; `verify-chain` válido |
| HASH-03 | Inserciones concurrentes de dos empleadores | Cadenas independientes; sin bloqueo cruzado observable |
| HASH-04 | Alterar en una BD de prueba (deshabilitando trigger como superusuario de prueba) un campo de un evento intermedio | `verify-chain` detecta y reporta ese `seq_no` |
| HASH-05 | Borrar un evento intermedio en BD de prueba | `verify-chain` detecta hueco de `seq_no` o `prev_hash` distinto |
| HASH-06 | Reordenar dos eventos en BD de prueba | Detectado |
| HASH-07 | Ajustes intercalados con eventos | Participan en la misma cadena; verificación válida |

### 1.4 Aislamiento multi-tenant (RLS)

| ID | Prueba | Resultado esperado |
|---|---|---|
| RLS-01 | Transacción con `app.current_employer_id = A`: `SELECT * FROM attendance_events` sin `WHERE` | Solo filas de A |
| RLS-02 | Igual para todas las tablas de tenant | Solo filas de A |
| RLS-03 | Insertar con `employer_id = B` estando en A | Error de política (`WITH CHECK`) |
| RLS-04 | `UPDATE` de `employees` de B estando en A (tablas mutables) | 0 filas afectadas |
| RLS-05 | Transacción sin fijar `app.current_employer_id` | 0 filas visibles; inserciones rechazadas |
| RLS-06 | Verificar que `khronos_app` no tiene `BYPASSRLS` ni es dueño de tablas | Confirmado en `pg_roles`/`pg_class` |
| RLS-07 | Reutilizar conexión del pool tras una petición de A para una de B | No aparecen datos de A |
| RLS-08 | API: pedir `GET /v1/employees/{id}` de B con token de A | `404` |
| RLS-09 | `super_admin` con `app.current_scope = 'platform'` y sin `app.current_employer_id`: `SELECT` sobre `attendance_events`, `workday_summaries`, `disputes`, `employees` | 0 filas; ningún dato de tenant visible |
| RLS-10 | `super_admin` en vista de soporte de A: `SELECT * FROM attendance_events` sin `WHERE` | Solo filas de A |
| RLS-11 | Token de rol de tenant intenta operar con `app.current_scope = 'platform'` (p. ej. encabezado manipulado) | El alcance se deriva del rol verificado; tablas de plataforma no administrables |
| RLS-12 | Rol de tenant: `SELECT` sobre `platform_audit_log` o sobre filas `users` con `role = 'super_admin'` | 0 filas |
| RLS-13 | `employer_admin` intenta `UPDATE employers SET status = 'ACTIVE'` o cambiar `created_by_user_id` de su tenant | Rechazado por `employers_protect_platform_fields` |
| RLS-14 | Insertar `users` con `role = 'super_admin'` y `employer_id` no nulo, o rol de tenant con `employer_id` nulo | Falla por `users_scope_chk` |
| RLS-15 | Dos `super_admin` con el mismo correo (distinta capitalización) | Falla por `users_platform_email_uq` |

### 1.5 Sincronización offline y manipulación de reloj

| ID | Prueba | Resultado esperado |
|---|---|---|
| OFF-01 | Evento capturado offline y sincronizado 6 h después | `occurred_at_utc` = hora original estimada; `recorded_at_utc` ≈ 6 h posterior; `source = OFFLINE_SYNC` |
| OFF-02 | Reloj de pared adelantado/atrasado 2 h, monotónico coherente | `clock_tampered = true`, `requires_review = true`; `occurred_at_utc` = estimación monotónica |
| OFF-03 | Sin anclaje monotónico (web) | `review_reasons` contiene `NO_MONOTONIC_ANCHOR`, `requires_review = true` |
| OFF-04 | `occurred_at_utc` posterior a `recorded_at_utc` + tolerancia | `FUTURE_TIME`, `requires_review = true`; el evento se incorpora |
| OFF-05 | `device_seq` menor o igual a uno ya sincronizado del mismo dispositivo | `DEVICE_SEQ_REGRESSION`, `requires_review = true` |
| OFF-06 | Dispositivo reiniciado entre anclaje y captura | `monotonic_valid = false`; sin estimación; revisión |
| OFF-07 | Centro con `offline_enabled = false` | Evento incorporado con `OFFLINE_DISABLED_BY_POLICY` y `requires_review = true` |
| OFF-08 | Ningún caso offline descarta el registro | Todos los elementos válidos quedan en el ledger |

### 1.6 Motor de cumplimiento LFT 2026–2030

Pruebas unitarias de función pura, con tabla de casos:

| ID | Caso | Resultado esperado |
|---|---|---|
| LFT-01 | Semana de 2026 con 48 h ordinarias | 0 extra; 48 h 00 min → ordinaria completa |
| LFT-02 | Semana de 2027 con 47 h trabajadas | 46 h ordinarias + 1 h extra al 100 % |
| LFT-03 | Semanas de 2028 (44 h), 2029 (42 h), 2030 (40 h) justo en el límite y +1 min | Límite sin extra; +1 min extra |
| LFT-04 | Semana que cruza el 31 dic 2027 / 1 ene 2028 | Se aplica el año de la semana según regla documentada **[SUPUESTO: año del lunes de inicio]** |
| LFT-05 | 2027: 9 h extra en la semana dentro de distribución | Todas al 100 % |
| LFT-06 | 2027: 10 h extra en la semana | 9 h al 100 % + 1 h al 200 % |
| LFT-07 | 2027: 14 h extra en la semana | 9 h al 100 % + 4 h al 200 % + 1 h `overtime_beyond_200_minutes` + `OVERTIME_WEEKLY_LIMIT_EXCEEDED` |
| LFT-08 | 5 h extra en un día | `OVERTIME_DAILY_DISTRIBUTION_EXCEEDED` |
| LFT-09 | Extras en 5 días de la semana | `OVERTIME_DAYS_EXCEEDED` |
| LFT-10 | Día con 12 h 00 min ordinarias + extra | Sin alerta de tope |
| LFT-11 | Día con 12 h 01 min | `DAILY_12H_LIMIT_EXCEEDED`; evento registrado, no rechazado |
| LFT-12 | Turno nocturno 22:00–06:00 hora local | `work_date` = día de inicio; 8 h trabajadas |
| LFT-13 | Turno que cruza cambio de horario de verano en `America/Tijuana` (inicio y fin del horario de verano) | Duración = diferencia real UTC (7 h o 9 h según el caso) |
| LFT-14 | Mismo instante en `America/Cancun` y `America/Mexico_City` | Fecha/hora local correcta según zona |
| LFT-15 | Trabajo en domingo | `sunday_worked = true` y minutos en domingo |
| LFT-16 | 7 días consecutivos trabajados | `WEEKLY_REST_MISSING` |
| LFT-17 | Jornada mixta 7.5 h y nocturna 7 h por defecto | Ordinarias diarias 450 y 420 min |
| LFT-18 | Persona `VOLUNTARY_EXEMPT` | Se evalúan límites igual |
| LFT-19 | Descansos registrados | Se descuentan del tiempo trabajado |

### 1.7 Aclaraciones y ajustes

| ID | Prueba | Resultado esperado |
|---|---|---|
| DIS-01 | Aprobar aclaración con ajuste de hora | `event_hash` y fila del evento original sin cambios; nuevo ajuste en la cadena |
| DIS-02 | Recalcular `workday_summaries` dos veces tras ajustes | Resultados idénticos |
| DIS-03 | Transición inválida (p. ej. `APPROVED → OPEN`) | `409 INVALID_STATE_TRANSITION` |
| DIS-04 | Cada transición genera `dispute_events` con actor | Sí |
| DIS-05 | Ventana `CALENDAR`, 15 días: envío el día 15 y el día 16 | En plazo / fuera de plazo |
| DIS-06 | Ventana `BUSINESS` con feriados | Cuenta solo días hábiles |
| DIS-07 | Fuera de plazo con `ALLOW_FLAGGED` | `201`, `out_of_window = true` |
| DIS-08 | Fuera de plazo con `REQUIRE_ADMIN_OVERRIDE` | `201`; resolver antes de override → `409`; tras override → permitido |
| DIS-09 | Fuera de plazo con `REJECT` | `422 DISPUTE_OUT_OF_WINDOW` |
| DIS-10 | `window_days` configurado a 30 | Plazo recalculado para nuevas solicitudes; existentes conservan su `deadline_date` |
| DIS-11 | Aprobador fuera de `approver_roles`, o supervisor de otro centro, o la propia persona | `403` |
| RET-01 | Configurar retención menor a 12 meses | `422 RETENTION_BELOW_MINIMUM` |
| RET-02 | Baja de persona | `retention_eligible_at` = baja + meses configurados; nada se borra |

### 1.8 Exportación STPS

| ID | Prueba | Resultado esperado |
|---|---|---|
| EXP-01 | Exportar JSON, CSV y PDF de una persona y rango | Cada archivo contiene empleador (nombre, RFC o registro patronal), trabajador (nombre, CURP, puesto), por día fecha, inicio, fin, ordinarias, extra 100 %, extra 200 %, descansos, incidencias e historial de ajustes |
| EXP-02 | Lote sin PDF o sin JSON/CSV | `422 VALIDATION_ERROR` |
| EXP-03 | Verificar firma del manifiesto | Válida |
| EXP-04 | Modificar un byte de un archivo exportado | Verificación falla por SHA-256 |
| EXP-05 | Modificar el manifiesto | Firma inválida |
| EXP-06 | Exportación con ajustes | Muestra valores anteriores y nuevos |
| EXP-07 | `employee` intenta exportar lote de otros | `403` |
| EXP-08 | Descarga registrada | Fila en `audit_log` |
| EXP-09 | PDF legible | Texto extraíble contiene los campos obligatorios (prueba con extractor de texto) |

### 1.9 Modo Super Admin y ciclo de vida de tenants

| ID | Prueba | Resultado esperado |
|---|---|---|
| SA-01 | `employer_admin`, `hr_reviewer`, `supervisor`, `employee` llaman cualquier endpoint `/v1/platform/...` | `403 FORBIDDEN` (RFC 9457) |
| SA-02 | Sin sesión, llamar `/v1/platform/...` | `401 UNAUTHENTICATED` |
| SA-03 | `super_admin` llama rutas operativas de tenant (`/v1/attendance/events`, `/v1/employees`) fuera de soporte | `403` |
| SA-04 | `super_admin` crea tenant con `initial_admin` | `201`; tenant `ACTIVE` con `created_by_user_id`; catálogos base, política D6 y `ledger_heads` sembrados; `employer_admin` invitado; fila `tenant.create` en `platform_audit_log` |
| SA-05 | Alta sin `legal_name`, o sin `rfc` y sin `employer_registration` | `422 VALIDATION_ERROR` |
| SA-06 | Alta con `rfc` ya existente | `409` |
| SA-07 | `GET /v1/platform/employers` con filtros `status`, `rfc`, `legal_name` y paginación por cursor | Solo tenants que cumplen el filtro; `next_cursor` correcto |
| SA-08 | `GET /v1/platform/employers/{id}` | Detalle y `metrics` agregadas; sin nombres ni CURP de personas |
| SA-09 | Suspender tenant con `reason` y luego reactivar | `status` `SUSPENDED` → `ACTIVE`; `tenant.suspend` y `tenant.reactivate` en `platform_audit_log` con actor, motivo y fecha |
| SA-10 | Cambiar `status` sin `reason` | `422 REASON_REQUIRED`; sin cambio |
| SA-11 | Transición no permitida (p. ej. `ARCHIVED → SUSPENDED`) | `409 INVALID_TENANT_STATUS_TRANSITION` |
| SA-12 | Crear, desactivar y reactivar `employer_admin` de un tenant | Estados correctos; `tenant_admin.create` / `tenant_admin.deactivate` / `tenant_admin.activate` auditados; el admin desactivado no puede iniciar sesión |
| SA-13 | Toda escritura de plataforma queda auditada | Si falla la inserción en `platform_audit_log`, la acción completa se revierte |
| SA-14 | `super_admin` intenta `UPDATE`/`DELETE` de `attendance_events`, `attendance_adjustments` o `platform_audit_log` (por API no existe endpoint; por BD con el rol de la API) | Rechazado; filas y hashes intactos |
| SA-15 | Abrir vista de soporte sin `reason` | `422 REASON_REQUIRED` |
| SA-16 | Vista de soporte con `reason` | Lecturas solo del tenant indicado; `support.view` en `platform_audit_log` y `audit_log` del tenant (`actor_type = 'PLATFORM'`) |
| SA-17 | Escritura en vista de soporte (p. ej. ajuste o edición de persona) | `403 SUPPORT_READ_ONLY` o rechazada por transacción de solo lectura |
| SA-18 | `khronos bootstrap-super-admin` sin variables de entorno | Falla con mensaje claro; no crea cuenta |
| SA-19 | `khronos bootstrap-super-admin` con variables; ejecutarlo una segunda vez | Primera: crea `super_admin` con `employer_id` nulo y `super_admin.bootstrap` (`actor_type = 'SYSTEM'`); segunda: sin cambios. La contraseña no aparece en logs |
| SA-20 | Buscar contraseñas o usuarios por defecto en el repositorio y migraciones | Ninguno |
| SUS-01 | Tenant `SUSPENDED`: `POST /v1/attendance/events` | `403` con `type` `.../tenant-suspended` y `code: TENANT_SUSPENDED`; sin fila nueva |
| SUS-02 | Tenant `SUSPENDED`: escrituras operativas (personas, centros, incidencias, aclaraciones, ajustes, usuarios) | `403 TENANT_SUSPENDED` |
| SUS-03 | Tenant `SUSPENDED`: lecturas históricas, `verify-chain` y `POST /v1/exports/stps` por `employer_admin` | Permitido; exportación verificable |
| SUS-04 | Tenant `SUSPENDED`: `batch-sync` con registros capturados offline antes de suspender | Incorporados con `requires_review = true` y `TENANT_SUSPENDED_SYNC`; ninguno descartado |
| SUS-05 | Integridad tras suspender y reactivar | `verify-chain` válido; conteo de eventos y ajustes idéntico antes y después |
| SUS-06 | Tenant `ARCHIVED`: login de cuentas del tenant | `403 TENANT_ARCHIVED` |
| SUS-07 | Tenant `ARCHIVED`: `super_admin` genera exportación de cumplimiento con `reason` | Lote generado y firmado; `issuer.generated_by_role = 'super_admin'`; `support.export` auditado |
| SUS-08 | `DELETE` de `employers` | Rechazado por permisos/FK; archivar es el único cierre |

### 1.10 Tiempo del servidor

| ID | Prueba | Resultado esperado |
|---|---|---|
| TIME-01 | Cliente envía `occurred_at_utc` en `POST /v1/attendance/events` | Campo ignorado/rechazado; hora = servidor |
| TIME-02 | Reloj inyectable (`platform/clock`) en pruebas | Tiempos deterministas |

## 2. Estrategia por capa

| Capa | Herramienta | Alcance |
|---|---|---|
| Unitarias Go | `go test`, tablas de casos | Motor LFT, hash canónico, cálculo de ventana, validaciones de reloj |
| Integración PostgreSQL real | Contenedor PostgreSQL (p. ej. `testcontainers-go`), migraciones goose, roles reales | Triggers, permisos, RLS, concurrencia, idempotencia |
| API | `httptest` + Huma | Códigos, Problem Details, RBAC, contratos |
| Contrato OpenAPI | Comparar `contracts/openapi.json` con el generado; validar respuestas contra el esquema | Sincronía backend ↔ clientes |
| `web-admin/` | `vitest` para lógica; `svelte-check`; e2e con Playwright en hito 7 | Componentes, flujos de RH |
| `app/` | `flutter test`, pruebas de widgets; pruebas de cola offline con SQLite en memoria y Web | Cola, reintentos, reloj, estados |
| e2e | `docker compose` + Playwright / Flutter integration tests | Flujo completo fichaje → aclaración → exportación → verificación |

Reglas:
- Las pruebas de integración usan los mismos roles de BD que producción (sin superusuario en la conexión de la app).
- Datos de prueba sintéticos; nunca CURP, RFC o nombres reales.
- CI ejecuta `make test` (backend, web-admin, app) y falla ante cualquier prueba roja.

## 3. Orden de implementación por hitos

| Hito | Entregable | Criterio de terminado |
|---|---|---|
| **1. Esquema + RLS + ledger + hash chain** | `backend/` base, migraciones goose, roles, RLS (incluye `app.current_scope`), triggers append-only, `platform_audit_log`, bootstrap de `super_admin`, `internal/ledger`, cadena de hashes | INV-*, IDEMP-* (a nivel repositorio), HASH-*, RLS-*, SA-18..SA-20 en verde |
| **2. Motor LFT + resúmenes** | `internal/compliance`, `workday_summaries` reconstruible, ajustes | LFT-*, DIS-01, DIS-02 en verde |
| **3. API Huma + OpenAPI** | `/v1` organización, auth, RBAC, `/v1/platform/...` (Super Admin), estados de tenant, fichaje, batch-sync; `contracts/openapi.json` | Pruebas de API, OFF-*, TIME-*, SA-01..SA-17, SUS-*, contrato en verde |
| **4. Aclaraciones + exportaciones firmadas** | `internal/disputes`, `internal/exports`, firma Ed25519, sellos, verificación | DIS-*, RET-*, EXP-* en verde |
| **5. `web-admin/` Svelte 5** | Pantallas del spec 03 §2.2 y Modo Super Admin §2.3, cliente TS generado | `svelte-check`, unitarias y build en verde |
| **6. `app/` Flutter + offline** | App Android/iOS/Web, kiosco, cola offline, detección de reloj, biometría local | `flutter test` y pruebas de cola en verde |
| **7. Docker multi-stage + e2e** | `Dockerfile`, `docker-compose.yml` con PostgreSQL, estáticos embebidos, respaldos documentados | Imagen arranca, migraciones aplican, e2e completo en verde |

No se empieza un hito de clientes antes de que el contrato OpenAPI del hito 3 esté estable.
