# Spec 04 — Consulta, aclaraciones y exportación

**Proyecto:** Khronos · Depende de: [spec 00](00-dominio-y-cumplimiento.md), [spec 01](01-modelo-datos-y-ledger.md), [spec 02](02-api-y-autenticacion.md)

Convenciones de origen: **[LEGAL]**, **[DISEÑO]**, **[SUPUESTO]** (ver spec 00, sección 0).

## 1. Consulta por la persona trabajadora

**[LEGAL: STPS Sexta]** "La persona trabajadora podrá consultar sus registros…". Disponibilidad: información accesible cuando la requieran las personas trabajadoras o la autoridad **[LEGAL: STPS Segunda IV]**.

**[DISEÑO]** Desde la app (`app/`, spec 03) la persona consulta:
- Sus eventos originales con hora oficial, origen (`ONLINE`, `OFFLINE_SYNC`, `KIOSK`, `ADMIN_ENTRY`), modalidad y marcas de revisión.
- Sus resúmenes diarios: inicio, fin, descansos, ordinarias, extra 100 %, extra 200 %, alertas.
- Incidencias, ajustes aplicados (con valor anterior, valor nuevo, motivo, quién y cuándo) y aclaraciones.
- Puede descargar su propio registro en PDF para un rango de fechas (mismo formato del documento exportable, sección 4). Esta descarga es una conveniencia de diseño.

La persona solo ve sus propios datos.

## 2. Aclaraciones

**[LEGAL: STPS Sexta]** la persona "podrá solicitar la aclaración o corrección de inconsistencias" dentro de "los 15 días siguientes contados a partir de la fecha en que se haya realizado el registro que pretenda aclarar o corregir", conforme al contrato individual, colectivo o reglamento interior.

### 2.1 Máquina de estados

**[DISEÑO]**

```
            ┌──────────────┐  take   ┌──────────────┐  resolve(APPROVED)  ┌──────────┐
  crear ──► │     OPEN     │ ──────► │ UNDER_REVIEW │ ──────────────────► │ APPROVED │
            └──────────────┘         └──────────────┘  resolve(REJECTED)  ├──────────┤
               │        │                   │  ─────────────────────────► │ REJECTED │
               │        │                   │                             └──────────┘
               │        └──── cancel ───────┼──────────────► CANCELLED
               └──────────── resolve directo (opcional) ───► APPROVED / REJECTED
```

| Transición | Quién | Efecto |
|---|---|---|
| crear → `OPEN` | `employee` | Calcula `deadline_date`, marca `out_of_window`; escribe `dispute_events` |
| `OPEN` → `UNDER_REVIEW` | aprobador configurado | Asigna revisión |
| `OPEN`/`UNDER_REVIEW` → `APPROVED` | aprobador configurado | Crea `attendance_adjustments` ligado a `dispute_id`; recalcula `workday_summaries` |
| `OPEN`/`UNDER_REVIEW` → `REJECTED` | aprobador configurado | Requiere `comment` con motivo |
| `OPEN`/`UNDER_REVIEW` → `CANCELLED` | persona solicitante | Sin efecto sobre registros |

Cualquier otra transición → `409 INVALID_STATE_TRANSITION`. Cada transición se registra en `dispute_events` con actor y hora **[LEGAL: STPS Novena No repudio]**.

**Aprobadores:** roles listados en `employer_dispute_policies.approver_roles` (D6). Un `supervisor` solo resuelve aclaraciones de personas de sus centros asignados. Nadie resuelve su propia aclaración.

### 2.2 Vínculo con ajustes

- Aprobar una aclaración **nunca** modifica ni borra el evento original **[LEGAL: STPS Segunda VII]**.
- El ajuste guarda `target_event_id`, `previous_value`, `new_value`, `reason`, `actor_id`, `recorded_at_utc`, y entra en la cadena de hashes del empleador (spec 01 §5).
- Tipos: `MODIFY_TIME`, `MODIFY_TYPE`, `VOID_EVENT`, `ADD_MISSING_EVENT`.
- RH también puede crear ajustes directos (`POST /v1/attendance/adjustments`) sin aclaración, siempre con motivo; quedan igual de trazables.
- `workday_summaries` se recalcula con la vista efectiva; el resultado es determinista.

## 3. Ventana de aclaraciones configurable (D6)

**[DISEÑO: D6]** Parámetros en spec 00 §9.

### 3.1 Cálculo de `deadline_date`

- Fecha base = fecha local (zona del `workplace`) en que se registró el evento objeto de la aclaración (`recorded_at_utc` convertido a local). Si la aclaración se refiere a un día sin evento (omisión), fecha base = ese `work_date` **[SUPUESTO]**.
- `CALENDAR`: `deadline_date = fecha base + window_days`.
- `BUSINESS`: se cuentan `window_days` días hábiles (lunes a viernes, excluyendo `holidays` del empleador) a partir del día siguiente a la fecha base.
- La solicitud está **en plazo** si su fecha local de envío ≤ `deadline_date`.
- La política vigente al momento de enviar queda reflejada en `deadline_date`; cambios posteriores de política no alteran aclaraciones ya creadas.

### 3.2 Fuera de plazo

| `late_policy` | Comportamiento |
|---|---|
| `ALLOW_FLAGGED` (por defecto) | Se crea la aclaración con `out_of_window = true`; se muestra marcada en la bandeja |
| `REQUIRE_ADMIN_OVERRIDE` | Se crea con `out_of_window = true` y no puede pasar a `UNDER_REVIEW` ni resolverse hasta que `employer_admin` la autorice (`override_by`) |
| `REJECT` | `POST /v1/disputes` responde `422 DISPUTE_OUT_OF_WINDOW` |

Ninguno de estos comportamientos es exigido por la norma; la elección es de cada empleador.

## 4. Documentos electrónicos exportables para la STPS

### 4.1 Formatos

**[LEGAL: STPS Séptima V]** documentos electrónicos "en formato Notación de Objeto de JavaScript (.JSON) o de texto plano en valores separados por comas (.CSV) y formato de documento portátil (.PDF)".
**[LEGAL: STPS Segunda V]** documento electrónico: "Archivo digital generado por el sistema que contiene datos individualizados, exportable y en formato legible."
**[LEGAL: STPS Tercera; LFT art. 132 XXXIV]** se entregan a la autoridad **cuando le sea requerido**.

**[DISEÑO]**
- Un lote (`export_batches`) genera, **por cada persona trabajadora**, un PDF y al menos uno de JSON o CSV; por defecto los tres formatos.
- Cada archivo cubre una persona y un rango de fechas `date_from..date_to` (fechas laborales).
- Nombre: `khronos_<rfc-o-registro>_<curp>_<date_from>_<date_to>.<ext>`.
- Codificación UTF-8; CSV con separador coma, encabezado y RFC 4180.

### 4.2 Contenido obligatorio

Datos de la Disposición Cuarta **[LEGAL: STPS Cuarta]**, más el historial de cambios **[LEGAL: STPS Novena Integridad; Segunda VII]**.

| Sección | Campos |
|---|---|
| Encabezado del documento | `document_id`, `generated_at_utc`, `system` (`Khronos`), `system_version`, `issuer` (quien generó: nombre/rol), `employer` |
| Persona empleadora | `legal_name`, `rfc`, `employer_registration` (Cuarta II) |
| Persona trabajadora | `full_name`, `curp`, `position`, `employee_number`, centro de trabajo, zona horaria (Cuarta III) |
| Rango | `date_from`, `date_to` |
| Jornadas (por día) | `work_date`, `started_at` (inicio), `ended_at` (fin), `break_periods`, `break_minutes`, `ordinary_minutes`, `overtime_100_minutes`, `overtime_200_minutes`, `overtime_beyond_200_minutes`, `sunday_worked`, `modalities`, `alerts` (Cuarta I) |
| Eventos | `id`, `seq_no`, `event_type`, `occurred_at_utc`, `occurred_at_local`, `recorded_at_utc`, `source`, `modality`, `clock_tampered`, `requires_review`, `review_reasons`, `actor`, `event_hash` |
| Incidencias | tipo, fechas, descripción, quién reportó, cuándo (Cuarta I) |
| Descansos | periodos de descanso registrados (Cuarta I, "en su caso") |
| Historial de correcciones | todos los `attendance_adjustments` del rango: evento objetivo, tipo, valor anterior, valor nuevo, motivo, actor, fecha, aclaración relacionada, `adjustment_hash` |
| Aclaraciones | solicitudes del rango con estado e historial |
| Integridad | `chain_seq_to`, `chain_head_hash`, resultado de verificación de cadena al generar, sellos de tiempo aplicables |

El PDF es legible para personas: tablas por día, horas en zona local con indicación de zona, y al final el historial de correcciones y un pie con `document_id`, SHA-256 del archivo, `key_id` de firma y URL/instrucciones de verificación. JSON y CSV contienen los mismos datos; el CSV usa una fila por evento/jornada con columna `record_kind` (`WORKDAY`, `EVENT`, `INCIDENT`, `ADJUSTMENT`, `DISPUTE`) y secciones de encabezado como filas `META`.

### 4.3 Manifiesto y firma

**[DISEÑO: D5]**

Manifiesto `manifest.json` del lote, en JSON canónico (RFC 8785):

```json
{
  "manifest_version": 1,
  "export_batch_id": "...",
  "system": "Khronos",
  "system_version": "...",
  "issuer": { "employer_id": "...", "legal_name": "...", "rfc": "...", "generated_by_user_id": "...", "generated_by_role": "hr_reviewer" },
  "generated_at_utc": "2027-06-01T18:00:00.000000Z",
  "date_from": "2027-05-01",
  "date_to": "2027-05-31",
  "files": [ { "name": "...pdf", "employee_id": "...", "format": "pdf", "sha256": "hex", "size_bytes": 12345 } ],
  "chain": { "employer_id": "...", "seq_to": 1842, "head_hash": "hex" },
  "timestamp_seal": { "method": "LOCAL_ED25519", "sealed_at_utc": "...", "key_id": "...", "seal_signature": "base64" }
}
```

- Firma: **Ed25519** sobre los bytes canónicos del manifiesto. Llave del sistema o del empleador (`signing_keys`); la privada se inyecta por variable de entorno o archivo montado, nunca en el repo ni en la base de datos.
- Opcional: certificado X.509 que contenga la llave pública, para identificar al emisor ante terceros.
- Se guarda en `export_signatures` (append-only) y se entrega junto con el lote en un ZIP: archivos + `manifest.json` + `manifest.sig` + `public_key.pem`.
- Checksum: SHA-256 de cada archivo en el manifiesto.

### 4.4 Atributos de la Disposición Novena

**[LEGAL: STPS Novena]** y cómo los cubre Khronos **[DISEÑO: D5]**:

| Atributo | Texto legal (resumen fiel) | Mecanismo en Khronos |
|---|---|---|
| **Autenticidad** | Reflejar origen, identidad de la persona emisora y vinculación con el sistema de registro | Manifiesto con `system = Khronos`, versión, empleador emisor y usuario que generó; firma con llave identificada por `key_id` |
| **Integridad** | Completos e inalterables desde su generación; modificaciones posteriores registradas y trazables | SHA-256 por archivo; cadena de hashes del ledger incluida; historial completo de ajustes dentro del documento; archivos generados no se modifican, una nueva exportación es un lote nuevo |
| **Confidencialidad** | Protección contra consultas, uso o divulgación no autorizados | Solo roles autorizados generan y descargan; RLS por empleador; cada descarga en `audit_log`; TLS |
| **No repudio** | Toda acción atribuible de manera verificable a quien la efectuó | Cada evento, ajuste, transición y exportación guarda `actor_type`/`actor_id`; firma digital y sellado de tiempo del manifiesto |

### 4.5 Verificación

- `POST /v1/exports/verify` (spec 02): recibe los archivos, `manifest.json` y `manifest.sig`; responde si los SHA-256 coinciden, si la firma es válida y con qué `key_id`, y si el sello de tiempo es válido.
- Herramienta de línea de comandos `khronos verify` en el mismo binario, para verificar sin acceso al servidor usando la llave pública publicada.
- `GET /v1/audit/verify-chain` verifica la cadena del empleador en la base de datos.

### 4.6 Exportación con tenant suspendido o archivado

**[DISEÑO]** (estados en spec 00 §2.1 y respuesta HTTP en spec 02 §1.1.1).

- La suspensión o archivado de un tenant **no** altera sus registros ni su cadena; el registro se conserva **[LEGAL: STPS Octava]** y debe poder entregarse a la autoridad cuando lo requiera **[LEGAL: STPS Tercera, segundo párrafo; LFT art. 132 XXXIV, párr. 1]**.
- Tenant `SUSPENDED`: `employer_admin` y `hr_reviewer` pueden seguir generando y descargando exportaciones STPS (`POST /v1/exports/stps`) y consultando registros. `super_admin` puede generarlas desde la vista de soporte con motivo (`POST /v1/platform/employers/{employer_id}/exports/stps`).
- Tenant `ARCHIVED`: solo `super_admin` genera la exportación de cumplimiento, con motivo.
- El manifiesto identifica a quien generó el lote en `issuer.generated_by_user_id` y `issuer.generated_by_role` (p. ej. `super_admin`); `issuer` sigue identificando al empleador cuyos registros se exportan. Cada generación o descarga por `super_admin` queda en `platform_audit_log` (`support.export`) y en el `audit_log` del tenant.
- Mientras el tenant está suspendido no se aceptan nuevas aclaraciones ni ajustes; las aclaraciones abiertas conservan su estado y se pueden tramitar al reactivar.

## 5. Retención y respaldo

- Conservación mínima: "por lo menos, durante el último año y un año después de que se extinga la relación laboral" **[LEGAL: STPS Octava]**.
- Respaldo: copia de seguridad para recuperar la información ante falla, pérdida o alteración **[LEGAL: STPS Segunda XIII; Séptima III]**.

**[DISEÑO: D7]**
- Configuración por empleador con mínimos legales (spec 01 `employers`).
- Suspender o archivar un tenant nunca borra ni acorta la conservación de sus registros; la política de retención (D7) sigue aplicando igual (spec 00 §2.1).
- Al dar de baja (`terminated_on`), se calcula `retention_eligible_at = terminated_on + retention_after_termination_months`. Para personas activas, los registros con más de `retention_active_months` se marcan en reportes como "fuera del mínimo de conservación activa", sin borrarse.
- Acción al vencer: **diferida**; por defecto conservar y marcar elegibilidad. No hay borrado automático.
- **Respaldos [DISEÑO: D8]:** `docker-compose.yml` incluye un servicio/tarea opcional de `pg_dump` programado; en producción el operador debe programar respaldos y probar restauraciones. Procedimiento documentado en `docs/operacion/respaldos.md` (a crear en el hito 7). Restaurar un respaldo no debe romper la cadena: tras restaurar se ejecuta `verify-chain`.
