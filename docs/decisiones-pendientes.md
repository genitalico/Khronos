# Decisiones pendientes

Decisiones por acordar con Galileo antes de redactar los specs `docs/specs/00` a `05`. Cada decisión registra opciones, recomendación inicial (si la hay) y estado.

| ID | Decisión | Estado |
|---|---|---|
| D1 | Nombre del proyecto/repo y namespace en GitLab | Pendiente |
| D2 | Stack backend y base de datos | Resuelta (Go + chi + Huma v2 + PostgreSQL + pgx/v5 + sqlc + goose) |
| D3 | Arquitectura multi-tenant y modelo de centros de trabajo | Resuelta (multi-tenant con `employer_id` + RLS) |
| D4 | Frontend / clientes del MVP | Resuelta (Svelte 5 + Vite + TS para Admin; Flutter Android/iOS/Web para Empleados/Kiosco) |
| D5 | Estrategia de no repudio e integridad | Resuelta (hash chain + firma + sellado de tiempo) |
| D6 | Política por defecto de la ventana de aclaraciones | Resuelta (15 días por defecto, configurable) |
| D7 | Política por defecto de retención | Resuelta (mínimo legal 1+1 año; acción al vencer después) |
| D8 | Despliegue y operación | Resuelta (imagen Docker portable) |

---

## D1. Nombre definitivo del proyecto/repo y namespace en GitLab

- **Contexto:** el repo local se llama provisionalmente `registro-jornada-laboral`; el remoto previsto es `grokbot/registro-jornada-laboral`.
- **Opciones de namespace:** `grokbot/` (donde está `cochis-pedidos-bot`) o `genitalico/` (namespace personal de Galileo).
- **Opciones de nombre:** `registro-jornada-laboral`, otro nombre comercial/producto.
- **Decisión:** pendiente.

## D2. Stack backend y base de datos

- **Decisión (2026-12-23):** **Go (Golang) + PostgreSQL**.
  - **API HTTP / contrato:** `go-chi/chi/v5` + `Huma v2` (validación declarativa por structs, errores RFC 9457 y OpenAPI 3.1 automático para generar tipos/clientes en Svelte 5 y Flutter).
  - **Acceso a datos y migraciones:** `pgx/v5` + `sqlc` (SQL tipado en compilación, sin ORM mágico, ideal para ledger append-only y RLS) + `goose` para migraciones.

## D3. Arquitectura multi-tenant y modelo de centros de trabajo

- **Decisión (2026-12-23):** **Multi-tenant desde el día 1** (aunque inicialmente opere con un solo empleador).
- **Aislamiento y jerarquía:** base de datos compartida en PostgreSQL con `employer_id` obligatorio y Row-Level Security (RLS); jerarquía `empleador → centro de trabajo → trabajador` para soportar exenciones y conteo por centro de trabajo (STPS Segunda II y Quinta I).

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
