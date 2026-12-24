# AGENTS.md — Reglas para agentes de código (Khronos)

Este repositorio implementa **Khronos**, un **Registro Electrónico de la Jornada Laboral** sujeto a la Ley Federal del Trabajo y a las Disposiciones de la STPS. Estas reglas aplican a cualquier agente (y persona) que trabaje aquí.

## 1. Fuente de verdad legal

- La normativa oficial está en `docs/normativa/`:
  - `lft-2026-05-01.txt` — Decreto de reforma a la LFT (DOF 1 de mayo de 2026, edición vespertina).
  - `stps-2026-12-16.txt` — Disposiciones de carácter general de la STPS (DOF 16 de diciembre de 2026).
  - `matriz-cumplimiento.md` — trazabilidad norma → requisito.
- **No inventes** artículos, fracciones, plazos, cifras ni obligaciones. Si citas una regla, indica su fuente (artículo/fracción de la LFT o Disposición y fracción de la STPS) y verifica contra los textos.
- **No modifiques** los archivos `.txt` de `docs/normativa/`; son copias exactas de los textos oficiales.
- **Separa siempre** la *obligación legal literal* de la *decisión de ingeniería*. Por ejemplo, la inalterabilidad y la trazabilidad son obligación (Disposición Segunda VII, Séptima III, Novena); un ledger append-only o una cadena de hashes SHA-256 son medios técnicos para cumplirla, no un mandato de la norma. Los specs marcan cada regla con **[LEGAL]**, **[DISEÑO]** o **[SUPUESTO]**.
- Si la norma es ambigua, no la resuelvas por tu cuenta: usa el supuesto explícito documentado en el spec o regístralo en `docs/decisiones-pendientes.md`.
- La interpretación de lo no previsto en las Disposiciones corresponde a la STPS (Disposición Décima Segunda).

## 2. Decisiones cerradas (D1–D9)

Ver `docs/decisiones-pendientes.md`. Resumen: producto **Khronos**; backend **Go + PostgreSQL** (chi + Huma v2, pgx/v5 + sqlc, goose); multi-tenant con `employer_id` + RLS; **Svelte 5 + Vite + TypeScript** para el web admin; **Flutter** (Android, iOS, Web) para empleados y kiosco; hash chain SHA-256 + firma y checksum de exportaciones + sellado de tiempo; aclaraciones 15 días configurables; retención 1 + 1 año por defecto; imagen Docker portable; monorepo modular.

## 3. Estructura del monorepo

```text
contracts/openapi.json   # OpenAPI 3.1 generado por Huma v2: fuente única del contrato
backend/                 # Go: cmd/khronos, internal/{org,ledger,compliance,disputes,exports,platform}, db/{migrations,queries}
web-admin/               # Svelte 5 + Vite + TypeScript
app/                     # Flutter (Android, iOS, Web)
docs/                    # normativa, decisiones, specs
Dockerfile, docker-compose.yml, Makefile
```

Base de datos (obligatoria): [`docs/base-de-datos.md`](docs/base-de-datos.md). Es el esquema canónico de las 27 tablas, sincronizado con el spec 01; las migraciones goose y las consultas sqlc deben cumplirlo. Si difiere del spec 01, manda el spec 01 y ambos se actualizan en el mismo cambio.

Tablero de progreso multi-agente: [`docs/progreso.md`](docs/progreso.md) — consúltalo antes de iniciar trabajo y actualízalo al cerrar cada entregable.

Especificaciones: `docs/specs/00-dominio-y-cumplimiento.md`, `01-modelo-datos-y-ledger.md`, `02-api-y-autenticacion.md`, `03-clientes-y-modalidades.md`, `04-portal-aclaraciones-y-exportacion.md`, `05-pruebas-e-invariantes.md`. Léelas antes de implementar.

## 4. Reglas por proyecto

### `backend/` (Go)
- Router `chi/v5` + `Huma v2`; acceso a datos con `pgx/v5` + `sqlc` (SQL explícito, sin ORM); migraciones `goose`.
- Toda petición de tenant abre transacción y fija `app.current_scope = 'tenant'` y `app.current_employer_id` con `set_config(..., true)` a partir del token. Las peticiones `/v1/platform/...` de `super_admin` fijan `app.current_scope = 'platform'`; los datos de tenant siempre exigen un `employer_id` concreto, también para `super_admin`. La conexión de la API usa un rol sin `BYPASSRLS` y que no es dueño de las tablas.
- Las consultas filtran además por `employer_id` (defensa en profundidad).
- La hora oficial de los eventos la asigna el reloj del servidor (`internal/platform`), nunca el cliente.
- Errores en RFC 9457 `application/problem+json`.
- Al cambiar endpoints, regenera `contracts/openapi.json` con `make openapi`.

### `contracts/openapi.json`
- Fuente única del contrato entre backend y clientes. **No se edita a mano.**
- Un cambio de API incluye en el mismo commit el OpenAPI regenerado y los clientes regenerados.

### `web-admin/` (Svelte 5)
- Svelte 5 con runes, Vite y TypeScript estricto; compila a estáticos servidos por el binario Go.
- Usa el cliente TypeScript generado desde `contracts/openapi.json`.

### `app/` (Flutter)
- Android, iOS y Web; cola offline detrás de una abstracción (SQLite en móvil, IndexedDB en Web).
- Genera `Idempotency-Key` local al capturar y lo conserva en reintentos.
- Biometría solo local: ningún dato biométrico se envía ni se guarda en el servidor.
- Usa el cliente Dart generado desde `contracts/openapi.json`.

## 5. Invariantes no negociables

Derivan de la inalterabilidad, la trazabilidad y el no repudio exigidos por la norma:

1. **Sin `DELETE` ni `UPDATE` destructivo sobre los eventos de asistencia.** Un evento registrado no se borra ni se sobrescribe.
2. **Las correcciones son nuevos registros trazables.** Toda modificación o ajuste referencia el registro original, conserva el valor anterior, el motivo, quién lo hizo y cuándo.
3. **Timestamps automáticos y no editables.** La fecha y hora de cada evento la asigna el sistema (Disposición Séptima I); el cliente no puede fijarla como hora oficial. En registros alternativos/offline se conserva además la evidencia de la fecha y hora en que se generaron originalmente (Séptima VI).
4. **No repudio.** Toda generación, modificación, validación o acción sobre un registro debe poder atribuirse de manera verificable a quien la efectuó (Disposición Novena).
5. **Aislamiento por tenant / persona empleadora.** Ninguna consulta o exportación puede mezclar datos de distintas personas empleadoras ni exponer datos de una persona trabajadora a otra no autorizada.
6. **Cadena de hashes íntegra.** Cada evento y ajuste se encadena por empleador; `verify-chain` debe pasar siempre.
7. **Los topes de jornada generan alertas, no borran ni ocultan registros.**

Cualquier cambio que toque estas invariantes requiere actualizar el spec correspondiente y las pruebas que las verifican.

## 6. Orden de implementación

Sigue los hitos del spec 05: **1)** esquema + RLS + ledger + hash chain + pruebas de invariantes; **2)** motor LFT + resúmenes; **3)** API Huma + OpenAPI; **4)** aclaraciones + exportaciones firmadas; **5)** `web-admin/`; **6)** `app/` Flutter + offline; **7)** Docker multi-stage + e2e. Primero ledger, RLS y pruebas de invariantes; después API e interfaces.

## 7. Documentación

- Documentación, specs, commits y comentarios en **español**, salvo identificadores de código.
- Si un requisito cambia, actualiza la matriz de cumplimiento y el spec afectado en el mismo cambio.
- No agregues al repo archivos grandes o temporales (PDFs, HTML descargados, volcados) salvo que se pida explícitamente.

## 8. Pruebas

- Las invariantes de la sección 5 deben tener pruebas automatizadas (spec 05).
- Cubre los casos de jornada y horas extra por año (tablas 2026–2030), el tope de 12 h diarias, la sincronización de registros offline y las zonas horarias / cambios de horario.
- No des por terminado un cambio si las pruebas fallan o no se ejecutaron; repórtalo.

## 9. Seguridad y datos personales

- **Nunca** imprimas, registres en logs ni commitees secretos (tokens, contraseñas, llaves privadas de firma, cadenas de conexión con credenciales). Usa variables de entorno o archivos ignorados por git (por ejemplo `.env`).
- Los datos de asistencia, CURP, RFC y sobre todo los **datos biométricos** (datos personales sensibles, Disposición Décima) son datos personales: no los uses en pruebas, ejemplos o logs con datos reales.
- No hagas `push`, no crees repositorios remotos ni cambies configuración compartida sin instrucción explícita.
