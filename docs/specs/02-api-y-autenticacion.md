# Spec 02 — API y autenticación

**Proyecto:** Khronos · Depende de: [spec 00](00-dominio-y-cumplimiento.md), [spec 01](01-modelo-datos-y-ledger.md)

Convenciones de origen: **[LEGAL]**, **[DISEÑO]**, **[SUPUESTO]** (ver spec 00, sección 0).

## 1. Convenciones generales

**[DISEÑO: D2]** La API se implementa en Go con `go-chi/chi/v5` como router y `Huma v2` para handlers tipados, validación declarativa y generación automática de OpenAPI 3.1.

- Prefijo: `/v1`. Cambios incompatibles implican `/v2`; agregar campos opcionales no cambia la versión.
- JSON en `snake_case`; identificadores UUID; instantes RFC 3339 UTC con `Z`; fechas `YYYY-MM-DD`; duraciones de jornada en minutos enteros.
- **Contrato único:** `contracts/openapi.json`, generado por el backend (`make openapi`). No se edita a mano. Los clientes se generan desde él (sección 7).
- Documentación interactiva en `/docs`; OpenAPI servido en `/openapi.json`.
- Salud: `GET /healthz` (proceso vivo) y `GET /readyz` (conexión a PostgreSQL y migraciones aplicadas).
- Cada respuesta incluye `X-Request-Id` (generado si no viene); se guarda en `audit_log.request_id`.

### 1.1 Errores (RFC 9457)

Todos los errores usan `Content-Type: application/problem+json` con el formato Problem Details de Huma:

```json
{
  "type": "https://khronos.example/problems/idempotency-conflict",
  "title": "Conflict",
  "status": 409,
  "detail": "La Idempotency-Key ya se usó con un payload distinto.",
  "code": "IDEMPOTENCY_CONFLICT",
  "errors": [{ "location": "header.Idempotency-Key", "message": "..." }]
}
```

`code` es una extensión estable para que los clientes reaccionen sin parsear textos. Códigos mínimos: `VALIDATION_ERROR`, `UNAUTHENTICATED`, `FORBIDDEN`, `NOT_FOUND`, `IDEMPOTENCY_CONFLICT`, `IDEMPOTENCY_KEY_REQUIRED`, `DISPUTE_OUT_OF_WINDOW`, `INVALID_STATE_TRANSITION`, `RETENTION_BELOW_MINIMUM`, `OFFLINE_DISABLED`, `DEVICE_REVOKED`.

Un recurso de otro empleador responde `404` (no `403`), para no revelar su existencia **[DISEÑO]**, reforzando la confidencialidad **[LEGAL: STPS Novena Confidencialidad]**.

### 1.2 Paginación, filtros y orden

- Paginación por cursor: `?limit=50&cursor=<opaco>` (`limit` máx. 200). Respuesta: `{ "items": [...], "next_cursor": "..." | null }`. El cursor codifica `(orden, id)` del último elemento.
- Filtros comunes: `employee_id`, `workplace_id`, `date_from`, `date_to`, `status`, `requires_review`.
- Orden por defecto: ascendente por tiempo de ocurrencia e `id`.

## 2. Autenticación, sesiones y RBAC

### 2.1 Mecanismos

El sistema debe identificar individualmente a cada persona trabajadora con mecanismos **previamente autorizados** **[LEGAL: STPS Segunda VI; Séptima II]**: lectores biométricos, tarjetas o credenciales, certificados digitales, dispositivos móviles, códigos de verificación, bitácoras digitales u otros equivalentes.

**[DISEÑO: D4]** Mecanismos del MVP:

| Mecanismo (`auth_mechanism`) | Uso | Relación con STPS Séptima II |
|---|---|---|
| `PASSWORD` | Web admin y app (correo + contraseña, Argon2id) | Equivalente (g) |
| `MOBILE_DEVICE` | App Flutter en dispositivo registrado y vinculado a la persona | Dispositivos móviles (d) |
| `VERIFICATION_CODE` | Kiosco: número de empleado + PIN; o código de un solo uso para activar la app | Códigos de verificación (e) |
| `PASSKEY` | WebAuthn en web admin y app web; la biometría queda en el dispositivo | Equivalente (g) |
| `DIGITAL_CERTIFICATE` | Reservado, no en MVP | (c) |
| `CARD` | Reservado para credenciales/lectores externos | (b) |

La biometría **local** del dispositivo solo desbloquea la app o la llave local; no se envía al servidor (spec 03).

### 2.2 Tokens

**[DISEÑO]**
- `POST /v1/auth/login` → `access_token` (JWT firmado EdDSA, 15 min) + `refresh_token` opaco (30 días, rotativo, hash en `refresh_sessions`).
- Claims del access token: `sub` (user id), `emp` (`employer_id`), `role`, `eid` (`employee_id` si aplica), `did` (`device_id` si aplica), `exp`.
- `POST /v1/auth/refresh`, `POST /v1/auth/logout`, `GET /v1/auth/me`.
- Kiosco: `POST /v1/auth/kiosk/session` con credenciales del dispositivo; luego cada fichaje identifica a la persona con `employee_number` + PIN o código QR personal de un solo uso mostrado en su app.
- Activación de cuenta de persona trabajadora: RH genera invitación; la persona la canjea con `POST /v1/auth/activate`.

### 2.3 Roles

**[DISEÑO]** RBAC. La norma no define roles; exige control de acceso para confidencialidad **[LEGAL: STPS Novena Confidencialidad; Séptima IV]**.

| Rol | Alcance |
|---|---|
| `platform_admin` | Operación de la plataforma: alta de empleadores y sus administradores. No consulta registros de jornada salvo por operación auditada |
| `employer_admin` | Todo dentro de su `employer_id`: configuración, centros, personas, políticas, exportaciones |
| `hr_reviewer` | Consulta de jornadas, revisión de `requires_review`, resolución de aclaraciones, incidencias, ajustes, exportaciones |
| `supervisor` | Igual que `hr_reviewer` pero limitado a sus `workplaces` asignados (`user_scopes`) y solo si la política D6 lo incluye como aprobador |
| `employee` | Fichar, consultar **sus** registros, crear incidencias propias, abrir/cancelar sus aclaraciones |
| `kiosk_device` | Solo registrar fichajes de personas de su centro de trabajo y sincronizar su cola offline |

Autorización en dos capas: middleware de rol/alcance en la API y RLS por `employer_id` en PostgreSQL (spec 01 §2). El filtro "solo sus propios registros" para `employee` se aplica en la capa de servicio.

## 3. Idempotencia

**[DISEÑO]** Toda operación `POST` que crea eventos, incidencias, aclaraciones, ajustes o exportaciones exige el encabezado `Idempotency-Key` (UUID generado por el cliente, 1–128 caracteres).

Para `POST /v1/attendance/events`:
1. Falta el encabezado → `400 IDEMPOTENCY_KEY_REQUIRED`.
2. Se calcula `request_sha256` sobre el cuerpo JSON canónico (RFC 8785).
3. En la misma transacción que inserta el evento se inserta la fila en `idempotency_keys`. Si ya existe (conflicto de llave primaria) se lee la existente:
   - mismo `request_sha256` → `200` con el mismo cuerpo de respuesta original;
   - distinto `request_sha256` → `409 IDEMPOTENCY_CONFLICT`.
4. Petición nueva → `201`.
5. Peticiones concurrentes con la misma llave: la segunda espera el bloqueo de la primera (inserción con la misma llave primaria) y luego responde `200` o `409` según el hash. Resultado: exactamente un evento.

## 4. Endpoints

### 4.1 Organización

| Método y ruta | Descripción | Roles |
|---|---|---|
| `POST /v1/platform/employers` | Alta de empleador + admin inicial + catálogos base | `platform_admin` |
| `GET /v1/employer` / `PATCH /v1/employer` | Datos y configuración del empleador (retención, geolocalización) | `employer_admin` |
| `GET/POST /v1/workplaces`, `GET/PATCH /v1/workplaces/{id}` | Centros de trabajo | `employer_admin` (lectura: `hr_reviewer`) |
| `GET/POST /v1/employees`, `GET/PATCH /v1/employees/{id}` | Personas trabajadoras; `PATCH` con `terminated_on` da de baja lógica | `employer_admin`, `hr_reviewer` |
| `GET/POST /v1/employees/{id}/agreements` | Evidencias de acuerdo | `employer_admin`, `hr_reviewer` |
| `GET/POST /v1/shift-policies`, `PATCH /v1/shift-policies/{id}` | Políticas de jornada | `employer_admin` |
| `GET /v1/incident-types`, `POST /v1/incident-types`, `PATCH /v1/incident-types/{id}` | Catálogo de incidencias | lectura: todos; escritura: `employer_admin` |
| `GET/PUT /v1/employer/dispute-policy` | Política de aclaraciones (D6) | `employer_admin` |
| `GET/POST/DELETE /v1/employer/holidays` | Calendario de días inhábiles para días hábiles | `employer_admin` |
| `GET/POST /v1/devices`, `POST /v1/devices/{id}/revoke` | Dispositivos y kioscos | `employer_admin` |
| `GET/POST /v1/users` | Cuentas y roles | `employer_admin` |

`DELETE` de feriados solo afecta el calendario de configuración, nunca registros.

### 4.2 Ledger y fichaje

#### `POST /v1/attendance/events`

Registra un evento en línea. Roles: `employee`, `kiosk_device`. Encabezado `Idempotency-Key` obligatorio.

```json
{
  "event_type": "CLOCK_IN",
  "modality": "ONSITE",
  "employee_id": "opcional; obligatorio para kiosk_device",
  "kiosk_credential": { "employee_number": "A-1023", "pin": "****" },
  "location": { "latitude": 21.1619, "longitude": -86.8515 }
}
```

- El cliente **no** envía la hora oficial: `occurred_at_utc` = `recorded_at_utc` = hora del servidor **[LEGAL: STPS Séptima I]**.
- `location` se ignora si `employers.geolocation_enabled = false`.
- Respuesta `201` (o `200` en reintento idéntico):

```json
{
  "id": "0190f3a2-...",
  "employee_id": "...",
  "event_type": "CLOCK_IN",
  "modality": "ONSITE",
  "source": "ONLINE",
  "occurred_at_utc": "2027-05-03T13:58:12.123456Z",
  "recorded_at_utc": "2027-05-03T13:58:12.123456Z",
  "seq_no": 1842,
  "event_hash": "hex...",
  "requires_review": false,
  "server_time_utc": "2027-05-03T13:58:12.130000Z"
}
```

`server_time_utc` se incluye en toda respuesta de fichaje y en `GET /v1/time` para que la app actualice su anclaje de reloj (spec 03).

#### `POST /v1/attendance/batch-sync`

Incorpora registros alternativos generados sin conexión **[LEGAL: STPS Séptima VI]**. Roles: `employee`, `kiosk_device`. `Idempotency-Key` obligatorio para el lote; además cada elemento trae su propio `idempotency_key`.

```json
{
  "device_id": "...",
  "events": [
    {
      "idempotency_key": "0190f3b0-...",
      "event_type": "CLOCK_OUT",
      "modality": "REMOTE",
      "employee_id": "solo kiosco",
      "client_reported_at_utc": "2027-05-03T23:02:10.000000Z",
      "client_monotonic_ms": 98234567,
      "client_anchor_server_utc": "2027-05-03T13:00:00.000000Z",
      "client_anchor_monotonic_ms": 62100000,
      "device_seq": 57,
      "monotonic_valid": true
    }
  ]
}
```

Respuesta `200` con resultado por elemento (éxito parcial permitido):

```json
{
  "results": [
    {
      "idempotency_key": "0190f3b0-...",
      "status": "ACCEPTED",
      "event_id": "...",
      "occurred_at_utc": "2027-05-03T23:02:11.000000Z",
      "recorded_at_utc": "2027-05-04T05:10:44.000000Z",
      "clock_tampered": false,
      "requires_review": false,
      "review_reasons": []
    }
  ],
  "server_time_utc": "2027-05-04T05:10:44.010000Z"
}
```

`status` por elemento: `ACCEPTED`, `DUPLICATE` (misma llave y payload; devuelve el evento existente), `CONFLICT` (misma llave, payload distinto), `REJECTED` (validación; incluye `code`). Límite: 500 elementos por lote **[DISEÑO]**. Si `workplaces.offline_enabled = false` para un dispositivo personal, los elementos se aceptan igualmente con `requires_review = true` y `OFFLINE_DISABLED_BY_POLICY` (no se pierde el registro).

#### Consulta

| Método y ruta | Descripción | Roles |
|---|---|---|
| `GET /v1/time` | `{ "server_time_utc": "..." }` para anclaje de reloj | autenticados |
| `GET /v1/attendance/me` | Eventos propios (incluye ajustes aplicados y estado de revisión) | `employee` |
| `GET /v1/attendance/me/workdays` | Resúmenes diarios propios | `employee` |
| `GET /v1/attendance/events` | Eventos por filtros | `employer_admin`, `hr_reviewer`, `supervisor` |
| `GET /v1/attendance/workdays` | Resúmenes diarios; filtros `requires_review`, `alert` | `employer_admin`, `hr_reviewer`, `supervisor` |
| `POST /v1/attendance/workdays/recompute` | Recalcular proyección de un rango | `employer_admin`, `hr_reviewer` |

### 4.3 Incidencias, aclaraciones y ajustes

| Método y ruta | Descripción | Roles |
|---|---|---|
| `POST /v1/incidents` | Registrar incidencia (`Idempotency-Key`) | `employee` (propias), `hr_reviewer`, `supervisor`, `employer_admin` |
| `GET /v1/incidents` | Listar | según alcance |
| `POST /v1/disputes` | Abrir aclaración (`Idempotency-Key`) | `employee` |
| `GET /v1/disputes` | Listar (`employee` solo las propias) | todos según alcance |
| `GET /v1/disputes/{id}` | Detalle + historial `dispute_events` | según alcance |
| `POST /v1/disputes/{id}/take` | `OPEN → UNDER_REVIEW` | aprobadores configurados |
| `POST /v1/disputes/{id}/resolve` | `{ "decision": "APPROVED" \| "REJECTED", "comment": "...", "adjustment": { ... } }` | aprobadores configurados |
| `POST /v1/disputes/{id}/cancel` | Cancelación por la persona solicitante mientras no esté resuelta | `employee` |
| `POST /v1/disputes/{id}/override` | Autorizar trámite fuera de plazo cuando `late_policy = REQUIRE_ADMIN_OVERRIDE` | `employer_admin` |
| `POST /v1/attendance/adjustments` | Ajuste directo por RH (`Idempotency-Key`), siempre con `reason` | `employer_admin`, `hr_reviewer` |
| `GET /v1/attendance/adjustments` | Historial de ajustes | `employer_admin`, `hr_reviewer`, `supervisor`; `employee` los propios |

`POST /v1/disputes`:
```json
{
  "attendance_event_id": "...",
  "work_date": "2027-05-03",
  "reason": "Olvidé registrar mi salida",
  "requested_change": { "adjustment_kind": "ADD_MISSING_EVENT", "event_type": "CLOCK_OUT", "occurred_at_utc": "2027-05-03T23:00:00Z" }
}
```
Respuesta `201` con `deadline_date` y `out_of_window`. Si está fuera de plazo: con `ALLOW_FLAGGED` se crea marcada; con `REQUIRE_ADMIN_OVERRIDE` se crea en espera de autorización; con `REJECT` → `422 DISPUTE_OUT_OF_WINDOW` (spec 04).

### 4.4 Exportación y auditoría

| Método y ruta | Descripción | Roles |
|---|---|---|
| `POST /v1/exports/stps` | `{ "employee_ids": [...] \| "all": true, "workplace_id": "...", "date_from": "...", "date_to": "...", "formats": ["pdf","json"] }` (`Idempotency-Key`) → `202` con `export_batch` | `employer_admin`, `hr_reviewer` |
| `GET /v1/exports` | Lotes generados | `employer_admin`, `hr_reviewer` |
| `GET /v1/exports/{id}` | Estado, manifiesto, lista de archivos con `sha256` | `employer_admin`, `hr_reviewer` |
| `GET /v1/exports/{id}/files/{file_id}` | Descarga del archivo | `employer_admin`, `hr_reviewer` |
| `GET /v1/exports/{id}/manifest` | Manifiesto canónico + firma | `employer_admin`, `hr_reviewer` |
| `POST /v1/exports/verify` | Verifica archivos + manifiesto + firma (público para la autoridad, sin datos personales en la respuesta) | sin sesión; solo verifica lo que se le entrega |
| `GET /v1/audit/verify-chain` | Verifica la cadena del empleador; opcional `seq_from`, `seq_to` | `employer_admin`, `hr_reviewer` |
| `GET /v1/audit/seals` | Sellos de tiempo del empleador | `employer_admin`, `hr_reviewer` |
| `GET /v1/audit/log` | Bitácora de acciones | `employer_admin` |
| `GET /v1/signing-keys` | Llaves públicas vigentes e históricas | autenticados |

Toda descarga de exportación se registra en `audit_log` (quién, cuándo) **[DISEÑO]**, como apoyo al no repudio y confidencialidad **[LEGAL: STPS Novena]**.

## 5. Flujo interno de una escritura al ledger

1. Middleware: autenticar, autorizar rol, abrir transacción, `set_config('app.current_employer_id', emp, true)`.
2. Validar `Idempotency-Key` y reservar la llave.
3. Bloquear `ledger_heads` del empleador (`FOR UPDATE`), asignar `seq_no` y `prev_hash`.
4. Calcular tiempos (`recorded_at_utc` del reloj del servidor) y banderas de revisión.
5. Calcular `event_hash`, insertar, actualizar `ledger_heads`.
6. Guardar respuesta en `idempotency_keys`, confirmar transacción.
7. Encolar recálculo de `workday_summaries` de la persona y semana afectadas (en la misma transacción o mediante trabajo posterior idempotente).

## 6. Seguridad

**[LEGAL: STPS Séptima IV]** medidas de seguridad conforme a la LFPDPPP. **[DISEÑO]**
- TLS obligatorio en el despliegue (terminación TLS en el proxy o en el propio binario).
- Contraseñas con Argon2id; tokens de refresco solo como hash.
- Límites de intentos en login y PIN de kiosco.
- Logs estructurados (`log/slog`) sin CURP, RFC, contraseñas ni tokens.
- CORS: solo orígenes configurados; la app Flutter web se sirve desde el mismo origen cuando sea posible.

## 7. Clientes tipados

**[DISEÑO: D2, D4, D9]**
- `web-admin/`: tipos y cliente TypeScript generados desde `contracts/openapi.json` (p. ej. `openapi-typescript` + `openapi-fetch`) en `web-admin/src/lib/api/generated/`.
- `app/`: cliente Dart generado (p. ej. `openapi-generator` con generador `dart-dio`) en `app/lib/api/generated/`.
- `make gen-clients` regenera ambos. CI falla si `contracts/openapi.json` no coincide con el generado por el backend o si los clientes generados no compilan.
