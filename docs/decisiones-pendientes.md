# Decisiones pendientes

Decisiones acordadas con Galileo para los specs `docs/specs/00` a `05`. Cada decisión registra su contexto, la decisión y su estado. **D1–D9 están resueltas.**

| ID | Decisión | Estado |
|---|---|---|
| D1 | Nombre del proyecto/repo y namespace en GitLab | Resuelta (Khronos; repo actual `grokbot/registro-jornada-laboral`) |
| D2 | Stack backend y base de datos | Resuelta (Go + chi + Huma v2 + PostgreSQL + pgx/v5 + sqlc + goose) |
| D3 | Arquitectura multi-tenant y modelo de centros de trabajo | Resuelta (multi-tenant con `employer_id` + RLS; modo Super Admin para administrar tenants) |
| D4 | Frontend / clientes del MVP | Resuelta (Svelte 5 + Vite + TS para Admin; Flutter Android/iOS/Web para Empleados/Kiosco) |
| D5 | Estrategia de no repudio e integridad | Resuelta (hash chain + firma + sellado de tiempo) |
| D6 | Política por defecto de la ventana de aclaraciones | Resuelta (15 días por defecto, configurable) |
| D7 | Política por defecto de retención | Resuelta (mínimo legal 1+1 año; acción al vencer después) |
| D8 | Despliegue y operación | Resuelta (imagen Docker portable) |
| D9 | Estructura del repositorio | Resuelta (monorepo modular con `backend/`, `web-admin/`, `app/`, `contracts/`) |

---

## D1. Nombre definitivo del proyecto/repo y namespace en GitLab

- **Decisión (2026-12-23):** el proyecto se llama **Khronos**.
- **Repositorio actual:** `grokbot/registro-jornada-laboral` en `gitlab.80bits.com` (renombrable a `grokbot/khronos` en GitLab cuando se desee).

## D2. Stack backend y base de datos

- **Decisión (2026-12-23):** **Go (Golang) + PostgreSQL**.
  - **API HTTP / contrato:** `go-chi/chi/v5` + `Huma v2` (validación declarativa por structs, errores RFC 9457 y OpenAPI 3.1 automático para generar tipos/clientes en Svelte 5 y Flutter).
  - **Acceso a datos y migraciones:** `pgx/v5` + `sqlc` (SQL tipado en compilación, sin ORM mágico, ideal para ledger append-only y RLS) + `goose` para migraciones.

## D3. Arquitectura multi-tenant y modelo de centros de trabajo

- **Decisión (2026-12-23):** **Multi-tenant desde el día 1** (aunque inicialmente opere con un solo empleador).
- **Aislamiento y jerarquía:** base de datos compartida en PostgreSQL con `employer_id` obligatorio y Row-Level Security (RLS); jerarquía `empleador → centro de trabajo → trabajador` para soportar exenciones y conteo por centro de trabajo (STPS Segunda II y Quinta I).
- **Modo Super Admin (2026-12-23, solicitado por Galileo):** se agrega el nivel **Plataforma** por encima de los tenants. Jerarquía completa de 4 niveles: `Plataforma (super_admin) → Tenant / Empleador (employer) → Centro de trabajo (workplace) → Persona trabajadora (employee)`.
  - El rol se llama `super_admin` en todos los specs (sustituye a la denominación anterior de rol de plataforma).
  - `super_admin` da de alta tenants con sus datos y estado (`ACTIVE`, `SUSPENDED`, `ARCHIVED`), crea/invita/desactiva sus `employer_admin`, consulta métricas agregadas por tenant, suspende o reactiva tenants y puede entrar en soporte de solo lectura sobre un tenant con motivo obligatorio.
  - Un tenant suspendido bloquea nuevos fichajes y la operación normal, pero conserva intactos sus registros y permite la exportación de cumplimiento STPS.
  - Toda acción de `super_admin` queda en `platform_audit_log` (append-only). Ni `super_admin` puede modificar o borrar el ledger ni las bitácoras.
  - Detalle en specs 00 §2.1, 01 §2.1/§4.6/§4.7, 02 §4.5, 03 §2.3, 04 §4.6 y 05 §1.9.

## D4. Frontend / clientes del MVP

- **Decisión (2026-12-23):** arquitectura de dos clientes sobre la misma API REST OpenAPI 3.1 en Go:
  - **Panel Web Admin (RH / persona empleadora):** **Svelte 5 + Vite + TypeScript** (compilado a estáticos servibles dentro de la misma imagen Docker).
  - **App del Empleado y Kiosco:** **Flutter** compilado para **Android, iOS y Web** (reloj monotónico del OS, biometría local sin guardar biométricos en servidor y cola offline con abstracción SQLite en móvil / IndexedDB en Web).

## D5. Estrategia de no repudio e integridad

- **Contexto:** la norma exige inalterabilidad, trazabilidad, autenticidad y no repudio (STPS Segunda VII, Séptima III, Novena), sin imponer una técnica.
- **Decisión (2026-12-23):** **Combinación completa:**
  - Cadena de hashes SHA-256 entre eventos en el ledger (`prev_hash` / `event_hash`).
  - Firma digital en exportaciones (`PDF`, `JSON`, `CSV`) y checksum verificable.
  - Sellado de tiempo (timestamping verificable).

## D6. Política por defecto de la ventana de aclaraciones

- **Contexto:** la STPS Sexta dice "15 días siguientes" sin precisar naturales o hábiles, remite el procedimiento al contrato individual, colectivo o reglamento interior, y no ordena bloquear solicitudes fuera de plazo.
- **Decisión (2026-12-23):** **15 días por defecto, configurable por persona empleadora** (incluyendo días naturales vs hábiles, roles de aprobación RH/supervisor y comportamiento para solicitudes fuera de plazo).

## D7. Política por defecto de retención

- **Contexto:** mínimo legal "por lo menos, durante el último año y un año después de que se extinga la relación laboral" (STPS Octava).
- **Decisión (2026-12-23):** **1 año activo (+ 1 año tras la baja para cubrir el mínimo legal de la STPS Octava) por defecto**, configurable por empleador. La política de qué hacer al vencer el plazo (conservar, archivar en frío, anonimizar o depurar) se definirá en una fase posterior.

## D8. Despliegue y operación

- **Decisión (2026-12-23):** **Imagen Docker portable** (más `docker-compose.yml` para desarrollo/operación local) desplegable en cualquier plataforma que soporte contenedores (VPS, Azure Container Apps, etc.), considerando respaldos (STPS Séptima III) y disponibilidad (Segunda IV).

## D9. Estructura del repositorio

- **Decisión (2026-12-23):** **monorepo modular**: un solo repositorio Git con tres proyectos independientes (`backend/`, `web-admin/`, `app/`), más `contracts/` (`openapi.json` generado por Huma v2 como fuente única del contrato) y `docs/`.
- **Backend:** monolito modular en Go (`internal/org`, `internal/ledger`, `internal/compliance`, `internal/disputes`, `internal/exports`, `internal/platform`; `db/migrations` con goose y `db/queries` con sqlc), sin microservicios.
- **Entrega:** el `Dockerfile` multi-stage compila `web-admin/` a estáticos y el binario de `backend/` en una sola imagen (D8).
