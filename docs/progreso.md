# Tablero de progreso multi-agente — Khronos

Este archivo es la fuente de verdad compartida del avance de implementación de **Khronos** entre agentes y sesiones.

## Cómo colaborar entre agentes

1. **Sincroniza primero:** ejecuta `git pull origin main` antes de empezar y revisa este archivo (`docs/progreso.md`) para conocer el estado real del repositorio.
2. **Toma un ítem listo:** elige un entregable en `[ ]` cuyos prerequisitos ya estén en `[x]`. Márcalo `[-]` si trabajas en una rama/PR, o `[x]` anotando su hash de commit corto una vez verificado (`make build` + `make test` + `make test-integration`).
3. **Commits limpios y sincronizados:** cada commit debe compilar y pasar sus pruebas; cualquier cambio de esquema o contrato debe mantener sincronizados [`docs/base-de-datos.md`](base-de-datos.md), `docs/specs/` y `contracts/openapi.json`.

Convención de estados: `[x]` completado y verificado · `[-]` en progreso · `[ ]` pendiente.

## Checklist de hitos (H0–H6)

| Hito | ID | Estado | Módulo | Entregable | Spec / Base | Commit / Notas |
|---|---|---|---|---|---|---|
| **H0** | `H0.1` | `[x]` | `docs/normativa/` | Normativa oficial DOF (LFT 2026 + STPS 2026), matriz de cumplimiento y decisiones D1–D9 | `docs/normativa/`, `docs/decisiones-pendientes.md` | `fff1c8d`..`c7ae884` |
| **H0** | `H0.2` | `[x]` | `docs/specs/` | Especificaciones técnicas 00–05, monorepo modular y Modo Super Admin (`super_admin`) | `docs/specs/00`–`05` | `f89408f`, `f372ce1` |
| **H0** | `H0.3` | `[x]` | `docs/` | Esquema canónico de BD: 27 tablas, 286 columnas, diagrama ER, triggers `append-only` y RLS | `docs/base-de-datos.md`, spec 01 | `46146c0` |
| **H1** | `H1.1` | `[x]` | `backend/`, `Makefile` | Módulo Go, `Makefile` (17 targets), `compose.yaml`, servidor `chi/v5` + `Huma v2` (`/healthz`, `/readyz`, `contracts/openapi.json`) | Spec 02, `AGENTS.md` | `31cc71c` |
| **H1** | `H1.2` | `[x]` | `backend/migrations/` | 7 migraciones `goose` (27 tablas, 286 columnas), triggers `append-only` en 7 tablas, protección en `employers`, RLS forzado y permisos de roles | `docs/base-de-datos.md`, spec 01 | `41154b1` |
| **H1** | `H1.3` | `[x]` | `backend/internal/db/`, `auth/` | Configuración `sqlc`, helpers de transacción RLS (`WithPlatformTx`, `WithTenantTx`, `WithSupportReadOnlyTx`), Argon2id y CLI `bootstrap-super-admin` | Spec 01 §2/§4.7, spec 02 | `654269c` |
| **H1** | `H1.4` | `[x]` | `backend/internal/db/`, `httpapi/` | Pruebas de integración PostgreSQL con rol sin `BYPASSRLS` (`khronos_app`): 27 tablas, `INV-*`, `RLS-*`, `bootstrap-super-admin` y `/readyz` | Spec 05 §1.1, §1.4 | `078c5e0` |
| **H2** | `H2.1` | `[x]` | `backend/internal/auth/`, `httpapi/`, `platform/clock/` | Autenticación JWT EdDSA (Ed25519) + refresh rotativo con detección de reuso, `/v1/auth/{login,refresh,logout,me}`, `/v1/time`, middleware RBAC y ciclo de vida de tenant (`ACTIVE`/`SUSPENDED`/`ARCHIVED`) | Spec 02 §1.1.1, §2 | `5f3e641` |
| **H2** | `H2.2` | `[x]` | `backend/internal/httpapi/`, `db/queries/` | API `/v1/platform/*` para `super_admin`: alta de tenants con semillas atómicas, filtros/paginación por cursor, métricas sin PII, transiciones de estado con motivo, gestión de `employer_admin`, `platform_audit_log` y sesiones de soporte de solo lectura | Spec 02 §4.5, spec 05 (`SA-01`..`SA-17`) | `2da966a` |
| **H2** | `H2.3` | `[x]` | `backend/internal/httpapi/`, `db/queries/` | CRUD organizacional multi-tenant con RLS, RBAC y `audit_log`: `employer`, `workplaces`, `shift_policies`, `employees`, `employee_agreements`, `devices`, `incident_types`, `holidays`, `employer_dispute_policies`, `users` y `user_scopes` + `contracts/openapi.json` | Spec 02 §4.1, spec 05 (`SUS-02`) | `b1e9553` |
| **H3** | `H3.1` | `[ ]` | `backend/internal/ledger/` | Ingesta de fichajes (`POST /v1/attendance/events`, `batch-sync`), cadena SHA-256 (`ledger_heads FOR UPDATE`), `hash_vectors.json`, idempotencia y soporte offline (`TENANT_SUSPENDED_SYNC`) | Spec 01 §5/§8, spec 02 §3/§4.2, spec 05 (`HASH-*`, `IDEMP-*`, `OFF-*`, `TIME-*`) | Pendiente |
| **H3** | `H3.2` | `[ ]` | `backend/internal/compliance/` | Motor de reglas LFT 2026–2030 (48→40 h, extras 100 %/200 %, tope 12 h, prima dominical) y proyección determinista `workday_summaries` | Spec 00, spec 01 §4.4, spec 05 (`LFT-*`) | Pendiente |
| **H3** | `H3.3` | `[ ]` | `backend/internal/disputes/` | Incidencias, aclaraciones (ventana configurable 15 días D6, historial `dispute_events`) y ajustes trazables encadenados (`attendance_adjustments`) | Spec 02 §4.3, spec 04, spec 05 (`DIS-*`) | Pendiente |
| **H4** | `H4.1` | `[ ]` | `backend/internal/exports/` | Exportaciones de cumplimiento STPS (`.json`, `.csv`, `.pdf` por trabajador) con manifiesto canónico y firma Ed25519 | Spec 04, spec 05 (`EXP-*`) | Pendiente |
| **H4** | `H4.2` | `[ ]` | `backend/internal/exports/`, `platform/` | Sellado de tiempo periódico (`LOCAL_ED25519` / RFC 3161), política de retención D7 y verificación pública de cadena y firmas | Spec 01 §6, spec 04, spec 05 (`RET-*`) | Pendiente |
| **H4** | `H4.3` | `[ ]` | `contracts/` | Generación automatizada de clientes tipados TS (`web-admin`) y Dart (`app`) desde `contracts/openapi.json` | Spec 02 §7, D9 | Pendiente |
| **H5** | `H5.1` | `[ ]` | `web-admin/` | Panel Web Admin (Svelte 5 + Vite + TypeScript): esqueleto, login y pantallas `/platform/*` de Modo Super Admin | Spec 03 §2.3, spec 02 §7 | Pendiente |
| **H5** | `H5.2` | `[ ]` | `web-admin/` | Panel de empleador/RH: organización, personas, jornadas, bandeja de aclaraciones, incidencias y exportaciones STPS | Spec 03 §2.2, spec 04 | Pendiente |
| **H5** | `H5.3` | `[ ]` | `app/` | App Flutter (Android, iOS, Web) para empleados y kiosco: cola offline, reloj monotónico, biometría local y portal de aclaraciones | Spec 03 §3–§6, spec 04 | Pendiente |
| **H6** | `H6.1` | `[ ]` | `Dockerfile`, `compose.yaml`, `e2e/` | Imagen Docker multi-stage (estáticos embebidos + binario Go), CI/checks, pruebas e2e completas y guía de despliegue | Spec 05 §3 (Hito 7), D8 | Pendiente |
