# Decisiones pendientes

Decisiones por acordar con Galileo antes de redactar los specs `docs/specs/00` a `05`. Cada decisión registra opciones, recomendación inicial (si la hay) y estado.

| ID | Decisión | Estado |
|---|---|---|
| D1 | Nombre del proyecto/repo y namespace en GitLab | Pendiente |
| D2 | Stack backend y base de datos | Resuelta (Go + PostgreSQL) |
| D3 | Arquitectura multi-tenant y modelo de centros de trabajo | Pendiente |
| D4 | Frontend / clientes del MVP | Parcial (Web Admin + PWA; falta stack front) |
| D5 | Estrategia de no repudio e integridad | Pendiente |
| D6 | Política por defecto de la ventana de aclaraciones | Pendiente |
| D7 | Política por defecto de retención | Pendiente |
| D8 | Despliegue y operación | Pendiente |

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

- **Opciones de aislamiento:**
  - Base de datos compartida con `employer_id` (y Row-Level Security en PostgreSQL).
  - Esquema por tenant.
  - Base de datos por tenant.
- **Centros de trabajo:** la STPS define "centro de trabajo" (Segunda II), exceptúa microempresas por centro de trabajo (Quinta I) y el calendario habla de "tamaño de empresa". Definir la jerarquía persona empleadora → centro de trabajo → persona trabajadora, y dónde se registra el tamaño y las excepciones.
- **Decisión:** pendiente.

## D4. Frontend / clientes del MVP

- **Opciones consideradas:** Web Admin (RH), Portal/PWA del empleado, Kiosco PWA/tablet offline, App móvil nativa, integraciones con relojes checadores.
- **Decisión parcial (2026-12-23):** **Web Admin + PWA** para empleados (fichaje, consulta y aclaraciones; extensible a modo kiosco offline). App móvil nativa queda para una fase posterior sobre la misma API REST.
- **Pendiente dentro de D4:** elegir la tecnología/framework del frontend PWA (por ejemplo React/Vite + TypeScript, Next.js, Vue/Nuxt, SvelteKit, o Go + templ/HTMX si se busca simplicidad).

## D5. Estrategia de no repudio e integridad

- **Contexto:** la norma exige inalterabilidad, trazabilidad, autenticidad y no repudio (STPS Segunda VII, Séptima III, Novena), sin imponer una técnica.
- **Opciones:**
  - Cadena de hashes SHA-256 entre eventos.
  - Firma digital de exportaciones (PDF/JSON/CSV).
  - Sellado de tiempo.
  - Combinación de las anteriores.
- **Decisión:** pendiente.

## D6. Política por defecto de la ventana de aclaraciones

- **Contexto:** la STPS Sexta dice "15 días siguientes" sin precisar naturales o hábiles, remite el procedimiento al contrato individual, colectivo o reglamento interior, y no ordena bloquear solicitudes fuera de plazo.
- **Preguntas:**
  - ¿15 días naturales o hábiles por defecto?
  - ¿Flujo de aprobación (quién revisa y resuelve)?
  - ¿Qué pasa después de los 15 días: se permite con marca de "fuera de plazo", se requiere autorización especial o se rechaza?
- **Decisión:** pendiente (configurable por persona empleadora en cualquier caso).

## D7. Política por defecto de retención

- **Contexto:** mínimo legal "por lo menos, durante el último año y un año después de que se extinga la relación laboral" (STPS Octava). Otras normas pueden exigir plazos mayores (por ejemplo 5 años por el Código Fiscal de la Federación).
- **Preguntas:** ¿mínimo legal 1 + 1 año o 5 años por defecto? ¿Archivado en frío después de cierto plazo? ¿Qué hacer al vencer el plazo (anonimizar, conservar, eliminar según política)?
- **Decisión:** pendiente.

## D8. Despliegue y operación

- **Opciones:** Docker Compose en VPS propio, Azure Container Apps, otro.
- **Consideraciones:** respaldos (STPS Séptima III), disponibilidad (Segunda IV), monitoreo, costo.
- **Decisión:** pendiente.
