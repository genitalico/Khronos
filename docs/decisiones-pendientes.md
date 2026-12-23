# Decisiones pendientes

Decisiones por acordar con Galileo antes de redactar los specs `docs/specs/00` a `05`. Cada decisión registra opciones, recomendación inicial (si la hay) y estado.

| ID | Decisión | Estado |
|---|---|---|
| D1 | Nombre del proyecto/repo y namespace en GitLab | Pendiente |
| D2 | Stack backend y base de datos | Resuelta (Go + PostgreSQL) |
| D3 | Arquitectura multi-tenant y modelo de centros de trabajo | Resuelta (multi-tenant con `employer_id` + RLS) |
| D4 | Frontend / clientes del MVP | Parcial (Web Admin + PWA; falta stack front) |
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

- **Opciones consideradas:** C# / .NET 10 + PostgreSQL, Go + PostgreSQL, TypeScript (Node.js) + PostgreSQL.
- **Consideraciones:** soporte transaccional fuerte, restricciones a nivel de base de datos para impedir `UPDATE`/`DELETE` sobre eventos, manejo de zonas horarias, generación de PDF.
- **Decisión (2026-12-23):** **Go (Golang) + PostgreSQL** como stack base de backend.

## D3. Arquitectura multi-tenant y modelo de centros de trabajo

- **Decisión (2026-12-23):** **Multi-tenant desde el día 1** (aunque inicialmente opere con un solo empleador).
- **Aislamiento y jerarquía:** base de datos compartida en PostgreSQL con `employer_id` obligatorio y Row-Level Security (RLS); jerarquía `empleador → centro de trabajo → trabajador` para soportar exenciones y conteo por centro de trabajo (STPS Segunda II y Quinta I).

## D4. Frontend / clientes del MVP

- **Opciones consideradas:** Web Admin (RH), Portal/PWA del empleado, Kiosco PWA/tablet offline, App móvil nativa, integraciones con relojes checadores.
- **Decisión parcial (2026-12-23):** **Web Admin + PWA** para empleados (fichaje, consulta y aclaraciones; extensible a modo kiosco offline). App móvil nativa queda para una fase posterior sobre la misma API REST.
- **Pendiente dentro de D4:** elegir la tecnología/framework del frontend PWA (por ejemplo React/Vite + TypeScript, Next.js, Vue/Nuxt, SvelteKit, o Go + templ/HTMX si se busca simplicidad).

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
