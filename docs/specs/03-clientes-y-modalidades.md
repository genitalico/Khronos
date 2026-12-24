# Spec 03 — Clientes y modalidades

**Proyecto:** Khronos · Depende de: [spec 00](00-dominio-y-cumplimiento.md), [spec 01](01-modelo-datos-y-ledger.md), [spec 02](02-api-y-autenticacion.md)

Convenciones de origen: **[LEGAL]**, **[DISEÑO]**, **[SUPUESTO]** (ver spec 00, sección 0).

## 1. Clientes del MVP

**[DISEÑO: D4]**

| Cliente | Carpeta | Tecnología | Usuarios |
|---|---|---|---|
| Panel Web Admin (incluye Modo Super Admin) | `web-admin/` | Svelte 5 + Vite + TypeScript | `super_admin`, `employer_admin`, `hr_reviewer`, `supervisor` |
| App del empleado y kiosco | `app/` | Flutter (Android, iOS, Web) | `employee`, `kiosk_device` |

Ambos consumen la misma API `/v1` mediante clientes generados desde `contracts/openapi.json` (spec 02 §7). El sistema debe cubrir captura de entrada y salida, generación de incidencias y consulta **[LEGAL: STPS Décima Primera III]**, y la consulta por la persona trabajadora **[LEGAL: STPS Sexta]**.

## 2. Panel Web Admin (`web-admin/`)

### 2.1 Arquitectura

**[DISEÑO]**
- Svelte 5 con *runes* (`$state`, `$derived`, `$effect`, `$props`), TypeScript estricto, Vite.
- SPA estática (`adapter-static` si se usa SvelteKit, o `vite build` directo). El resultado `web-admin/dist/` se embebe en el binario Go con `embed.FS` y se sirve en `/` **[DISEÑO: D8]**. Las rutas de la SPA caen a `index.html`; `/v1/*` va a la API.
- Estado de sesión: access token en memoria; refresh token en cookie `HttpOnly; Secure; SameSite=Strict` emitida por el backend para el admin web **[DISEÑO]** (alternativa aceptable: refresh en memoria con re-login).
- Textos de interfaz en español; formato de fechas y horas en la zona del centro de trabajo mostrado, indicando la zona.
- Accesibilidad básica: navegación por teclado, contraste, etiquetas en formularios.

### 2.2 Pantallas MVP

| Pantalla | Ruta SPA | Funciones | Roles |
|---|---|---|---|
| Inicio de sesión | `/login` | Correo + contraseña; passkey opcional | todos |
| Tablero | `/` | Alertas abiertas, aclaraciones pendientes, eventos `requires_review`, estado de la cadena | admin, RH, supervisor |
| Empleador | `/configuracion` | Datos legales (Cuarta II), retención (D7), política de aclaraciones (D6), feriados, geolocalización | `employer_admin` |
| Centros de trabajo | `/centros` | Alta/edición, zona horaria IANA, `offline_enabled`, tolerancia de reloj, tamaño | `employer_admin` |
| Personas trabajadoras | `/personas` | Alta/edición/baja lógica, CURP, puesto, política de jornada, modalidad, exención y modo voluntario, evidencias de acuerdo, capacitación | admin, RH |
| Políticas de jornada | `/jornadas/politicas` | Tipo de jornada, minutos ordinarios, distribución semanal | `employer_admin` |
| Catálogo de incidencias | `/incidencias/catalogo` | Ver tipos del sistema, agregar/desactivar propios | `employer_admin` |
| Jornadas | `/jornadas` | Tabla por persona y día: inicio, fin, descansos, ordinarias, extra 100 %, extra 200 %, alertas; filtros por centro, persona, rango, alerta, `requires_review` | admin, RH, supervisor |
| Detalle de jornada | `/jornadas/:employee/:date` | Línea de tiempo de eventos originales, ajustes e incidencias, con actor y hora | admin, RH, supervisor |
| Revisión offline | `/revision` | Eventos con `requires_review`: motivo, hora reportada vs estimada vs registrada; registrar incidencia o ajuste | admin, RH |
| Incidencias | `/incidencias` | Listado y alta | admin, RH, supervisor |
| Bandeja de aclaraciones | `/aclaraciones` | Lista por estado, tomar, aprobar (genera ajuste), rechazar, autorizar fuera de plazo | aprobadores D6 |
| Exportaciones STPS | `/exportaciones` | Generar lote por persona(s) y rango, elegir formatos, descargar PDF/JSON/CSV, manifiesto y firma | admin, RH |
| Verificador de cadena | `/auditoria/cadena` | Ejecutar `verify-chain`, ver sellos de tiempo | admin, RH |
| Bitácora | `/auditoria/bitacora` | `audit_log` con filtros | `employer_admin` |
| Dispositivos | `/dispositivos` | Registrar kioscos, revocar dispositivos | `employer_admin` |

Las alertas de topes LFT mostradas son las de spec 00 §4.6: `DAILY_12H_LIMIT_EXCEEDED`, `OVERTIME_DAILY_DISTRIBUTION_EXCEEDED`, `OVERTIME_DAYS_EXCEEDED`, `OVERTIME_WEEKLY_LIMIT_EXCEEDED`, `WEEKLY_REST_MISSING`. Las alertas **no** bloquean el registro **[DISEÑO]**.

### 2.3 Modo Super Admin en `web-admin/`

**[DISEÑO: D3, D4]** El mismo proyecto `web-admin/` (Svelte 5) incluye el **Modo Super Admin** bajo rutas `/platform/...`, separadas del panel operativo de cada tenant (rutas del panel de tenant, §2.2). Solo el rol `super_admin` puede entrar; si un rol de tenant navega a `/platform/...`, la SPA lo redirige a su panel y la API responde `403` (spec 02 §4.5). Tras iniciar sesión, `super_admin` llega a `/platform/tenants`.

| Pantalla | Ruta SPA | Funciones | Roles |
|---|---|---|---|
| Consola de Tenants | `/platform/tenants` | Lista paginada con búsqueda por RFC o razón social y filtro por estado (`ACTIVE`, `SUSPENDED`, `ARCHIVED`); indicadores de estado con color y texto | `super_admin` |
| Alta guiada de tenant | `/platform/tenants/nuevo` | Asistente: 1) datos fiscales/legales (`legal_name`, RFC o registro patronal), 2) configuración inicial (retención D7, geolocalización), 3) primer `employer_admin` (correo de invitación, opcional), 4) resumen y confirmación → `POST /v1/platform/employers` | `super_admin` |
| Detalle de tenant | `/platform/tenants/:employer` | Datos, estado, motivo y fecha del último cambio de estado, contadores operativos agregados (centros, personas activas, administradores activos, último registro, retención); acciones suspender / reactivar / archivar con **motivo obligatorio** y confirmación explícita | `super_admin` |
| Administradores del tenant | `/platform/tenants/:employer/admins` | Listar, invitar/crear y activar/desactivar `employer_admin` | `super_admin` |
| Vista de soporte | `/platform/tenants/:employer/soporte` | Solo lectura de los datos del tenant, tras capturar motivo obligatorio; permite generar/descargar la exportación de cumplimiento STPS | `super_admin` |
| Bitácora de plataforma | `/platform/auditoria` | Visor de `platform_audit_log` con filtros por actor, acción, tenant y rango de fechas | `super_admin` |

Indicadores visuales:
- Una **barra superior distintiva** (color propio y etiqueta "Modo Super Admin · Plataforma") visible en todas las rutas `/platform/...`.
- En la vista de soporte, una **franja persistente** "Soporte de solo lectura · Tenant: <razón social> · Motivo: <motivo>" con botón "Salir de soporte" y tiempo restante de la sesión de soporte.
- En el panel del tenant, si el tenant está `SUSPENDED` o `ARCHIVED`, un aviso visible indica el estado y que la operación de escritura está bloqueada pero la consulta y exportación siguen disponibles.
- La consola no muestra datos personales de personas trabajadoras; solo contadores agregados.

La app Flutter (`app/`) no tiene modo Super Admin. Si el tenant está suspendido, la pantalla de fichaje muestra el aviso correspondiente al recibir `403 TENANT_SUSPENDED`; los elementos ya encolados offline se sincronizan y quedan marcados para revisión (spec 02 §1.1.1).

## 3. App del empleado y kiosco (`app/`)

### 3.1 Arquitectura

**[DISEÑO: D4]**
- Flutter con una sola base de código para Android, iOS y Web.
- Capas: presentación → casos de uso → repositorios (API generada + almacenamiento local).
- Almacenamiento local de la cola offline mediante una abstracción `OfflineQueueStore` implementada con **SQLite en Android/iOS** e **IndexedDB en Web** (p. ej. `drift`, que soporta ambos).
- Reloj: abstracción `DeviceClock` con `wallClockUtc()` y `monotonicMs()` (monotónico solo confiable en Android/iOS).
- Compilación Web: puede servirse desde el mismo binario Go en `/app/` **[DISEÑO: D8]**.

### 3.2 Modalidades

**[LEGAL: STPS Décima Primera II]** "En los esquemas de jornada híbrida, el sistema deberá permitir registrar tanto las jornadas presenciales como las realizadas bajo la modalidad de teletrabajo, conservando la información correspondiente de manera integral."

**[DISEÑO]**
- Cada evento guarda `modality` (`ONSITE` | `REMOTE`). La persona elige la modalidad al fichar si su `work_modality` es `HYBRID`; si es `ONSITE` o `REMOTE`, se propone esa y puede cambiarla.
- Todos los eventos, de cualquier modalidad, van al mismo ledger y a los mismos resúmenes y exportaciones.
- **Modo kiosco** (tablet fija en el centro de trabajo): sesión de dispositivo `kiosk_device`; la persona se identifica con número de empleado + PIN o QR personal; registra con botones grandes Entrada / Salida / Inicio de descanso / Fin de descanso; siempre `modality = ONSITE`; vuelve a pantalla de espera tras cada fichaje. El kiosco también tiene cola offline.

### 3.3 Pantallas MVP de la persona trabajadora

| Pantalla | Funciones |
|---|---|
| Activación / inicio de sesión | Canje de invitación, login, registro del dispositivo |
| Fichar | Estado actual (dentro/fuera), botón de acción siguiente, modalidad, hora del servidor mostrada, confirmación con hora oficial |
| Mis registros | Lista por día con inicio, fin, descansos, ordinarias, extras, incidencias, ajustes y marcas de revisión (STPS Sexta) |
| Incidencias | Crear incidencia con tipo del catálogo y descripción |
| Aclaraciones | Abrir aclaración sobre un registro, ver estado e historial, cancelar |
| Pendientes de sincronizar | Cola offline con estado de cada elemento |
| Ajustes | Dispositivo, bloqueo local con biometría, cerrar sesión |

### 3.4 Cola offline (registro alternativo)

**[LEGAL: STPS Séptima VI]** mecanismos de registro alternativo ante fallas de conectividad, energía u otras incidencias; se incorporan "tan pronto como se restablezcan las condiciones de operación, preservando su integridad, trazabilidad y evidencia de la fecha y hora en que fueron originalmente generados."

**[DISEÑO]** Registro local en `OfflineQueueStore`:

| Campo | Descripción |
|---|---|
| `idempotency_key` | UUID generado localmente al capturar; nunca cambia en reintentos |
| `device_seq` | Consecutivo local creciente |
| `event_type`, `modality` | Capturados |
| `employee_ref` | Solo kiosco |
| `client_reported_at_utc` | Reloj de pared del dispositivo al capturar |
| `client_monotonic_ms` | Monotónico al capturar (móvil) |
| `client_anchor_server_utc`, `client_anchor_monotonic_ms` | Último anclaje con el servidor |
| `monotonic_valid` | `false` si el dispositivo se reinició desde el anclaje |
| `boot_id` | Identificador de arranque cuando el SO lo expone |
| `status` | `PENDING`, `SENDING`, `SYNCED`, `CONFLICT`, `REJECTED` |

Sincronización:
- Se dispara al recuperar conectividad, al abrir la app, tras cada fichaje en línea y periódicamente.
- Envía lotes en orden `device_seq` a `POST /v1/attendance/batch-sync`.
- Reintentos con espera exponencial y jitter (1 s, 2 s, 4 s, … hasta 5 min).
- `ACCEPTED` o `DUPLICATE` → `SYNCED` (se conserva localmente hasta confirmación visual; se purga después de 30 días **[DISEÑO]**).
- `CONFLICT` / `REJECTED` → se muestra a la persona y a RH; nunca se borra en silencio.
- Fichaje en línea con fallo de red → se guarda en la cola con la hora de captura.

### 3.5 Detección de manipulación de hora

**[DISEÑO]** La norma no regula el reloj del dispositivo; exige hora automática del sistema **[LEGAL: STPS Séptima I]** y evidencia de la hora original en registros alternativos **[LEGAL: STPS Séptima VI]**.

1. **En línea:** la hora oficial la pone el servidor; cambiar la hora del teléfono no tiene efecto.
2. **Anclaje:** cada respuesta de fichaje, `batch-sync` o `GET /v1/time` entrega `server_time_utc`. La app guarda `{server_time_utc, monotonic_ms, boot_id}` como anclaje.
3. **Captura offline en Android/iOS:** se guarda el monotónico. El servidor estima la hora real con el anclaje (spec 01 §8). El monotónico no cambia si la persona modifica la hora en Ajustes.
4. **Reinicios:** tras reiniciar, el monotónico se reinicia; `monotonic_valid = false` si cambió `boot_id` o si el monotónico actual es menor que el del anclaje.
5. **Web:** el navegador no ofrece un monotónico persistente entre recargas ni acceso al ajuste de hora automática; se usa `performance.now()` solo dentro de la misma sesión de página. Sin anclaje válido → `NO_MONOTONIC_ANCHOR` y `requires_review`.
6. **Servidor:** valida futuro, orden, `device_seq` y tolerancia; marca `clock_tampered` y `requires_review` (spec 01 §8).
7. **Política por centro de trabajo:** `workplaces.offline_enabled` (por defecto `true`) y `clock_skew_tolerance_seconds` (por defecto 120). En tablets kiosco de la empresa se recomienda bloquear ajustes con gestión de dispositivos (MDM), fuera del alcance del software.
8. RH ve en "Revisión offline" la hora reportada, la estimada y la registrada, y decide si registra una incidencia o ajuste; la marca no altera el evento.

### 3.6 Biometría local

**[DISEÑO: D4]**
- La app puede pedir biometría local (Face ID / huella / bloqueo del dispositivo) para abrir la app o confirmar un fichaje, usando las APIs del sistema operativo.
- El dato biométrico **nunca** sale del dispositivo ni se envía o almacena en el servidor; al servidor llega solo la autenticación de la cuenta/dispositivo.
- Así, el MVP no trata datos biométricos en el sentido de la Disposición Décima **[LEGAL: STPS Décima]**.
- Si en una fase posterior se requieren biométricos en servidor (p. ej. lectores), se implementa como módulo optativo: datos mínimos (plantillas, no imágenes), finalidad restringida y registro de que se entregó el aviso de privacidad antes de usarlos **[LEGAL: STPS Décima]**.

### 3.7 Geolocalización

**[DISEÑO]** La norma no exige geolocalización. Está **desactivada por defecto** (`employers.geolocation_enabled = false`). Si se activa, la app pide permiso al usuario, envía coordenadas solo en el fichaje y la interfaz informa su uso. Implica datos personales adicionales.

## 4. Servir los clientes

**[DISEÑO: D8]** Imagen Docker multi-stage: etapa Node compila `web-admin/`; etapa Go compila el backend con los estáticos embebidos; etapa Flutter opcional compila `app/` para Web. Imagen final sin Node ni Flutter. Detalle en hito 7 del [spec 05](05-pruebas-e-invariantes.md).
