# Khronos — Registro Electrónico de la Jornada Laboral (México 2027)

**Khronos** es el sistema para que las personas empleadoras en México registren electrónicamente la jornada laboral de cada persona trabajadora, conforme a la reforma de la Ley Federal del Trabajo en materia de reducción de la jornada laboral y a las disposiciones de la Secretaría del Trabajo y Previsión Social (STPS).

> **Estado:** Hito 1 (esquema PostgreSQL, migraciones `goose`, `sqlc`, RLS, triggers `append-only`, `bootstrap-super-admin` y pruebas de integración) completado. Consulta el avance vivo en [`docs/progreso.md`](docs/progreso.md).

## Marco legal resumido

| Norma | Publicación | Qué establece |
|---|---|---|
| Decreto por el que se reforman, adicionan y derogan diversas disposiciones de la Ley Federal del Trabajo, en materia de reducción de la jornada laboral | DOF, viernes 1 de mayo de 2026, edición vespertina | Agrega la fracción XXXIV al art. 132 (obligación de registrar de manera electrónica la jornada laboral, incluyendo horario de inicio y finalización, y proporcionarlo a la autoridad cuando lo requiera) y la fracción IV Bis al art. 994 (multa de 250 a 5,000 UMA). Además reforma los límites de jornada ordinaria, horas extra y descansos. |
| Disposiciones de carácter general que determinan el ámbito de aplicación y excepción del Registro Electrónico de la Jornada Laboral | DOF, 16 de diciembre de 2026 (nota 5807804) | 12 disposiciones: datos mínimos del registro, excepciones, consulta y aclaración, elementos mínimos del sistema, conservación, características de los documentos electrónicos, datos biométricos e implementación. |

Fechas clave:

- Las Disposiciones de la STPS entran en vigor el **1 de enero de 2027**.
- Obligatoriedad escalonada según el tamaño (Transitorio Segundo de las Disposiciones):
  - **1 de mayo de 2027:** grandes, a partir de 251 personas trabajadoras.
  - **1 de enero de 2029:** medianas, de 51 a 250 personas trabajadoras.
  - **1 de enero de 2030:** pequeñas, de 11 a 50 personas trabajadoras.
  - Microempresas (centros de trabajo de 1 a 10 personas trabajadoras): exceptuadas.
- Reducción gradual de la jornada ordinaria semanal: 48 h (2026) → 46 h (2027) → 44 h (2028) → 42 h (2029) → 40 h (2030).

El detalle, artículo por artículo, con la separación entre obligación legal y decisión técnica, está en [`docs/normativa/matriz-cumplimiento.md`](docs/normativa/matriz-cumplimiento.md).

## Decisiones de arquitectura (D1–D9)

Detalle en [`docs/decisiones-pendientes.md`](docs/decisiones-pendientes.md).

| ID | Decisión |
|---|---|
| D1 | Producto **Khronos** (repositorio actual `grokbot/registro-jornada-laboral`) |
| D2 | Backend **Go + PostgreSQL**: `chi/v5` + `Huma v2` (OpenAPI 3.1, validación, RFC 9457), `pgx/v5` + `sqlc`, `goose` |
| D3 | Multi-tenant desde el día 1: BD compartida con `employer_id` + Row-Level Security; jerarquía `Plataforma (super_admin) → employer → workplace → employee` con modo Super Admin para administrar tenants |
| D4 | **Web Admin** en Svelte 5 + Vite + TypeScript; **app del empleado y kiosco** en Flutter (Android, iOS, Web) |
| D5 | Cadena de hashes SHA-256 + firma digital y checksum en exportaciones + sellado de tiempo |
| D6 | Aclaraciones: 15 días por defecto, configurable por empleador |
| D7 | Retención por defecto: 1 año activo + 1 año tras la baja; acción al vencer diferida |
| D8 | Imagen Docker portable + `docker-compose.yml` con PostgreSQL |
| D9 | Monorepo con `backend/`, `web-admin/`, `app/`, `contracts/` y `docs/`; backend monolito modular |

## Estructura del repositorio

Estructura objetivo (las carpetas de código se crean durante la implementación):

```text
khronos/
├── README.md
├── AGENTS.md                     # Reglas para agentes de código
├── .gitignore
├── docs/
│   ├── normativa/
│   │   ├── README.md             # Índice de fuentes oficiales del DOF
│   │   ├── lft-2026-05-01.txt    # Texto del Decreto LFT (DOF 01/05/2026, vespertina)
│   │   ├── stps-2026-12-16.txt   # Texto de las Disposiciones STPS (DOF 16/12/2026)
│   │   └── matriz-cumplimiento.md# Trazabilidad norma → requisito
│   ├── decisiones-pendientes.md  # Decisiones D1–D9 (resueltas)
│   ├── base-de-datos.md          # Esquema canónico de BD (base obligatoria)
│   ├── progreso.md               # Tablero de progreso multi-agente (H0–H6)
│   └── specs/                    # Specs técnicos 00–05
├── contracts/
│   └── openapi.json              # OpenAPI 3.1 generado por Huma v2 (fuente única del contrato)
├── backend/                      # Go (chi + Huma v2 + pgx/v5 + sqlc + goose)
│   ├── cmd/khronos/              # Binario único: API /v1 + estáticos de web-admin (y app web)
│   ├── internal/
│   │   ├── org/                  # Empleadores, centros de trabajo, trabajadores, RBAC, RLS
│   │   ├── ledger/               # Eventos append-only, hash chain SHA-256, idempotencia, batch-sync
│   │   ├── compliance/           # Reglas LFT/STPS (jornada 46→40 h, extras 100 %/200 %, tope 12 h)
│   │   ├── disputes/             # Aclaraciones y ajustes trazables
│   │   ├── exports/              # PDF, JSON, CSV + firma digital y sellado de tiempo
│   │   └── platform/             # Postgres, auth, middlewares, reloj, config
│   └── db/
│       ├── migrations/           # goose (triggers anti-UPDATE/DELETE, políticas RLS)
│       └── queries/              # sqlc
├── web-admin/                    # Svelte 5 + Vite + TypeScript (panel admin RH)
├── app/                          # Flutter (Android, iOS y Web: empleados y kiosco offline)
├── Dockerfile                    # Multi-stage: compila web-admin + backend Go en 1 imagen
├── docker-compose.yml            # khronos + PostgreSQL
└── Makefile                      # test, sqlc, openapi, gen-clients, up/down
```

## Base de datos

[`docs/base-de-datos.md`](docs/base-de-datos.md) es la **base obligatoria del esquema de base de datos**: resume las 27 tablas (agrupadas en 5 dominios), el diagrama entidad–relación, el diccionario tabla por tabla y las reglas de RLS, append-only y cadena de hashes, sincronizado con el [spec 01](docs/specs/01-modelo-datos-y-ledger.md). Las migraciones goose y las consultas sqlc deben cumplirlo; si difiere del spec 01, manda el spec 01 y ambos se corrigen en el mismo cambio.

## Specs

| Spec | Contenido |
|---|---|
| [`docs/specs/00-dominio-y-cumplimiento.md`](docs/specs/00-dominio-y-cumplimiento.md) | Entidades del dominio, datos obligatorios (STPS Cuarta), reglas LFT 2026–2030, calendario y exenciones, incidencias, acuerdos, retención y aclaraciones |
| [`docs/specs/01-modelo-datos-y-ledger.md`](docs/specs/01-modelo-datos-y-ledger.md) | Esquema PostgreSQL, RLS, ledger append-only, cadena de hashes SHA-256, sellado de tiempo, zonas horarias |
| [`docs/specs/02-api-y-autenticacion.md`](docs/specs/02-api-y-autenticacion.md) | API `/v1` con chi + Huma v2, autenticación, RBAC, idempotencia, endpoints, clientes generados |
| [`docs/specs/03-clientes-y-modalidades.md`](docs/specs/03-clientes-y-modalidades.md) | Web admin (Svelte 5, incluye Modo Super Admin), app Flutter, modalidades, kiosco, cola offline, manipulación de reloj, biometría local |
| [`docs/specs/04-portal-aclaraciones-y-exportacion.md`](docs/specs/04-portal-aclaraciones-y-exportacion.md) | Consulta del trabajador, aclaraciones y ventana configurable, documentos STPS firmados, retención y respaldo |
| [`docs/specs/05-pruebas-e-invariantes.md`](docs/specs/05-pruebas-e-invariantes.md) | Invariantes, pruebas automatizadas por capa e hitos de implementación |

## Próximos pasos

1. Hito 1: esquema PostgreSQL + RLS + ledger append-only + cadena de hashes + pruebas de invariantes.
2. Continuar con los hitos 2 a 7 del [spec 05](docs/specs/05-pruebas-e-invariantes.md).
