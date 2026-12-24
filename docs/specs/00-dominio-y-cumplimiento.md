# Spec 00 — Dominio y cumplimiento

**Proyecto:** Khronos — Registro Electrónico de la Jornada Laboral (México 2027)
**Estado:** listo para implementación (decisiones D1–D9 cerradas, más el modo Super Admin registrado en D3; ver [`../decisiones-pendientes.md`](../decisiones-pendientes.md))
**Fuentes legales:** [`../normativa/lft-2026-05-01.txt`](../normativa/lft-2026-05-01.txt), [`../normativa/stps-2026-12-16.txt`](../normativa/stps-2026-12-16.txt), [`../normativa/matriz-cumplimiento.md`](../normativa/matriz-cumplimiento.md)

## 0. Convenciones de este paquete de specs

- **LFT** = Decreto de reforma a la Ley Federal del Trabajo (DOF 1 de mayo de 2026, edición vespertina). **STPS** = Disposiciones de carácter general de la STPS (DOF 16 de diciembre de 2026).
- Cada regla se marca con su origen:
  - **[LEGAL: …]** — obligación que proviene de la norma; se cita el artículo/fracción o la Disposición/fracción exacta.
  - **[DISEÑO: …]** — decisión técnica de Khronos (incluye las decisiones D1–D9). No es exigida literalmente por la norma, que es neutral tecnológicamente (STPS Segunda X).
  - **[SUPUESTO]** — interpretación de diseño que la norma no resuelve. Si cambia, se actualiza aquí y en las pruebas del [spec 05](05-pruebas-e-invariantes.md).
- Nombres de tablas, columnas, campos JSON y rutas se escriben en inglés `snake_case` / REST, idénticos en los seis specs.
- Identificadores de dominio en inglés: `employer` (persona empleadora / patrón), `workplace` (centro de trabajo), `employee` (persona trabajadora).

Índice del paquete:

| Spec | Contenido |
|---|---|
| `00-dominio-y-cumplimiento.md` | Este documento: dominio, jerarquía con modo Super Admin, datos obligatorios, reglas LFT, alcance, incidencias, acuerdos, retención y aclaraciones |
| [`01-modelo-datos-y-ledger.md`](01-modelo-datos-y-ledger.md) | Esquema PostgreSQL, RLS, ledger append-only, cadena de hashes, sellado de tiempo, zonas horarias |
| [`02-api-y-autenticacion.md`](02-api-y-autenticacion.md) | API `/v1` con chi + Huma v2, autenticación, RBAC, contratos de endpoints |
| [`03-clientes-y-modalidades.md`](03-clientes-y-modalidades.md) | `web-admin/` (Svelte 5) y `app/` (Flutter), modalidades, offline, reloj del dispositivo, biometría local |
| [`04-portal-aclaraciones-y-exportacion.md`](04-portal-aclaraciones-y-exportacion.md) | Consulta del trabajador, aclaraciones, documentos electrónicos STPS, retención |
| [`05-pruebas-e-invariantes.md`](05-pruebas-e-invariantes.md) | Invariantes, pruebas automatizadas e hitos de implementación |

## 1. Alcance del producto

Khronos permite a las personas empleadoras en México **registrar de manera electrónica la jornada laboral de cada persona trabajadora, incluyendo el horario de inicio y finalización**, y **proporcionarlo a la autoridad cuando se le requiera** **[LEGAL: LFT art. 132 XXXIV, párr. 1; STPS Tercera, segundo párrafo]**. No hay envío periódico a la autoridad: la entrega ocurre solo a requerimiento.

Khronos es un monorepo con tres proyectos independientes (`backend/`, `web-admin/`, `app/`) **[DISEÑO: D9]** sobre backend Go + PostgreSQL **[DISEÑO: D2]**, multi-tenant **[DISEÑO: D3]**.

## 2. Jerarquía y entidades del dominio

Jerarquía de 4 niveles **[DISEÑO: D3]**:

```
Plataforma (super_admin) → Tenant / Empleador (employer) → Centro de trabajo (workplace) → Persona trabajadora (employee)
```

El nivel **Plataforma** lo opera el rol `super_admin`, que crea y administra los tenants (`employers`) y, desde cada tenant, la jerarquía completa hacia abajo (detalle en §2.1). La entidad `workplace` existe porque la norma define "centro de trabajo" (STPS Segunda II) y la excepción de microempresas se mide por centro de trabajo, "centros de trabajo que empleen de 1 a 10 personas trabajadoras" (STPS Quinta I).

| Entidad (tabla) | Qué representa | Atributos clave | Origen |
|---|---|---|---|
| `employer` (`employers`) | Tenant: persona empleadora o razón social | `legal_name`, `rfc`, `employer_registration` (registro patronal), `status` (`ACTIVE`/`SUSPENDED`/`ARCHIVED`) | Datos: **[LEGAL: STPS Cuarta II]** ("Nombre de la persona empleadora o razón social, según su naturaleza jurídica, Registro Federal de Contribuyentes o registro patronal"). Multi-tenant: **[DISEÑO: D3]** |
| `workplace` (`workplaces`) | Centro de trabajo **[LEGAL: STPS Segunda II]** | `name`, `timezone` (IANA), `offline_enabled`, `size_band` | Zona horaria y política offline: **[DISEÑO]** |
| `employee` (`employees`) | Persona trabajadora | `full_name`, `curp`, `position` (puesto o categoría), `workplace_id`, `hired_on`, `terminated_on` | Datos: **[LEGAL: STPS Cuarta III]** ("Nombre de la persona trabajadora, Clave Única de Registro de Población, puesto o categoría") |
| `shift_policy` (`shift_policies`) | Tipo y distribución de jornada de una persona trabajadora o grupo | `shift_kind` (`DAY`/`NIGHT`/`MIXED`), `daily_ordinary_minutes`, `weekly_distribution`, `business_day_cutoff` | Tipo de jornada: **[LEGAL: LFT art. 61]**; distribución: **[LEGAL: LFT art. 58, segundo párrafo]**; modelo concreto: **[DISEÑO]** |
| `incident_type` (`incident_types`) | Tipo del catálogo de incidencias | `code`, `name`, `is_system`, `active` | Catálogo abierto: **[LEGAL: STPS Segunda VIII]**; extensibilidad por tenant: **[DISEÑO]** |
| `agreement_evidence` (`employee_agreements`) | Evidencia del acuerdo o contrato sobre el uso del sistema | `kind`, `signed_on`, `document_sha256`, `storage_ref` | **[LEGAL: LFT art. 132 XXXIV, párr. 3; STPS Décima Primera I]**; formato: **[DISEÑO]** |

Entidades operativas (definidas en el [spec 01](01-modelo-datos-y-ledger.md)): `attendance_events` (ledger), `attendance_adjustments`, `incidents`, `disputes`, `dispute_events`, `workday_summaries`, `export_batches`, `export_signatures`, `audit_log`, `idempotency_keys`, `platform_audit_log`.

Identidades: `users` guarda tanto las cuentas de plataforma (rol `super_admin`, sin `employer_id`) como las cuentas de cada tenant (`employer_admin`, `hr_reviewer`, `supervisor`, `employee`) (spec 01 §4.2).

### 2.1 Modo Super Admin (plataforma)

**[DISEÑO: D3]** El **modo Super Admin** es el nivel superior de la jerarquía. Lo ejerce una cuenta con rol `super_admin`, que **no pertenece a ningún tenant**. La norma no define roles de administración de plataforma; este modo es una decisión de diseño para operar Khronos como servicio multi-tenant.

Responsabilidades:

| # | Responsabilidad | Detalle |
|---|---|---|
| 1 | Alta de tenants | Crear `employers` con sus datos fiscales/legales (`legal_name`, `rfc` o `employer_registration`, STPS Cuarta II), configuración inicial (retención D7, política de aclaraciones D6, geolocalización) y estado inicial `ACTIVE`. Al crear el tenant se siembran sus catálogos base y su `ledger_heads` |
| 2 | Administradores iniciales del tenant | Dar de alta / invitar al primer `employer_admin` (*bootstrap* de la cuenta del tenant) y activar o desactivar `employer_admin`. A partir de ahí, el `employer_admin` administra su jerarquía hacia abajo (centros de trabajo, personas, cuentas) |
| 3 | Métricas operativas por tenant | Consultar conteos por tenant: centros de trabajo, personas trabajadoras activas, estado del tenant, último evento registrado y estado de retención. Solo agregados: no se exponen nombres, CURP ni registros de jornada |
| 4 | Suspender y reactivar tenants | Cambiar `employers.status` entre `ACTIVE`, `SUSPENDED` y `ARCHIVED`, siempre con motivo |
| 5 | Soporte de solo lectura (opcional) | Entrar en vista de soporte acotada a **un** tenant, con motivo obligatorio y registro auditable |
| 6 | Auditoría de plataforma | Consultar `platform_audit_log` |

Estados del tenant (`employers.status`) **[DISEÑO]**:

| Estado | Efecto |
|---|---|
| `ACTIVE` | Operación normal |
| `SUSPENDED` | Bloquea **nuevos fichajes en línea** y la **operación normal de escritura** del tenant (altas/ediciones de configuración, personas, centros, incidencias, aclaraciones, ajustes, usuarios, dispositivos). Conserva intactos todos sus registros históricos y permite la **exportación de cumplimiento STPS** (por roles del tenant con permiso de exportación, o por `super_admin` en vista de soporte). Los **registros alternativos capturados offline antes de la suspensión** se incorporan al sincronizar, marcados `requires_review` con `TENANT_SUSPENDED_SYNC`, porque no se puede descartar un registro **[LEGAL: STPS Séptima VI; Segunda VII]** **[SUPUESTO]** |
| `ARCHIVED` | Igual que `SUSPENDED`, y además las cuentas del tenant no pueden iniciar sesión; solo `super_admin` puede consultar métricas y generar la exportación de cumplimiento. Nada se borra |

Fundamento de conservación y entrega en tenants suspendidos o archivados: el registro debe resguardarse por lo menos durante el último año y un año después de extinguida la relación laboral **[LEGAL: STPS Octava]**, y proporcionarse a la autoridad cuando lo requiera **[LEGAL: STPS Tercera, segundo párrafo; LFT art. 132 XXXIV, párr. 1]**. Una suspensión comercial o administrativa del tenant **nunca** puede traducirse en borrar, ocultar o impedir la exportación de sus registros.

**Límite duro no negociable:** ni siquiera `super_admin` puede ejecutar `UPDATE` o `DELETE` sobre `attendance_events`, `attendance_adjustments`, `dispute_events`, `audit_log` ni `platform_audit_log` **[LEGAL: STPS Segunda VII]** implementado con triggers y permisos de BD que aplican a todos los roles **[DISEÑO]** (spec 01 §3). `super_admin` tampoco mezcla datos operativos de varios tenants en una misma consulta (spec 01 §2.1).

## 3. Datos obligatorios del registro (STPS Cuarta)

"El registro electrónico de la Jornada Laboral deberá recabar la información que permita identificar:" **[LEGAL: STPS Cuarta]**

| Fracc. | Dato legal | Dónde vive en Khronos |
|---|---|---|
| I | "Fecha, hora de inicio y de finalización de la jornada laboral, horas ordinarias, horas extraordinarias, incidencias y, en su caso, periodos de descanso." | `attendance_events` (inicio/fin, descansos), `workday_summaries` (fecha, ordinarias, extraordinarias), `incidents` |
| II | "Nombre de la persona empleadora o razón social, según su naturaleza jurídica, Registro Federal de Contribuyentes o registro patronal." | `employers` |
| III | "Nombre de la persona trabajadora, Clave Única de Registro de Población, puesto o categoría." | `employees` |

Reglas de validación **[DISEÑO]**:
- `employers`: `legal_name` obligatorio y **al menos uno** de `rfc` o `employer_registration`.
- `employees`: `full_name`, `curp` y `position` obligatorios. `curp` se valida con el formato de 18 caracteres (expresión regular de estructura); no se consulta RENAPO en el MVP.
- Los documentos exportables incluyen todos estos datos (ver [spec 04](04-portal-aclaraciones-y-exportacion.md)).

Otros requisitos transversales:
- La fecha y hora de cada evento se incorpora **de manera automática** **[LEGAL: STPS Séptima I]**. En Khronos la asigna el servidor **[DISEÑO]** (ver spec 01, sección de tiempo).
- Los datos de entrada, salida y el registro de sus modificaciones no pueden borrarse ni manipularse **[LEGAL: STPS Segunda VII]**. Khronos lo implementa con un ledger append-only **[DISEÑO]**.

## 4. Reglas de cálculo de jornada (LFT)

Las reglas se aplican **por persona trabajadora**. Los límites semanales dependen del **año** en que cae la semana, contado desde el 1 de enero **[LEGAL: LFT Transitorios Segundo y Cuarto]**.

### 4.1 Jornada ordinaria semanal

**[LEGAL: LFT art. 59 + Transitorio Segundo]**

| Año (desde el 1 de enero) | Jornada ordinaria semanal máxima (h) |
|---|---|
| 2026 | 48 |
| 2027 | 46 |
| 2028 | 44 |
| 2029 | 42 |
| 2030 y posteriores | 40 |

**[SUPUESTO]** A partir de 2030 se mantiene 40 h, porque el Transitorio Segundo termina en 2030 y el art. 59 fija 40 h.

### 4.2 Jornada diaria y distribución

- Jornada diaria: **8 h diurna, 7 h nocturna y 7.5 h mixta** **[LEGAL: LFT art. 61]**.
- La jornada "podrá ser distribuida de común acuerdo por las personas empleadoras y trabajadoras" **[LEGAL: LFT art. 58, segundo párrafo]**.

**[DISEÑO]** `shift_policies` permite configurar por persona trabajadora (o por plantilla del empleador):
- `shift_kind`: `DAY`, `NIGHT`, `MIXED`. Los textos del repo no definen los rangos horarios de cada tipo; no se infieren en el motor.
- `daily_ordinary_minutes`: jornada ordinaria diaria pactada (por defecto 480 / 420 / 450 minutos según `shift_kind`).
- `weekly_distribution`: minutos ordinarios pactados por día de la semana (para distribuciones desiguales, p. ej. jornadas comprimidas). Si es nulo, se usa `daily_ordinary_minutes` en los días laborables pactados.

### 4.3 Horas extraordinarias al 100 %

**[LEGAL: LFT art. 66 + Transitorio Cuarto]** Tope semanal de horas extra pagadas al 100 %:

| Año (desde el 1 de enero) | Horas extra semanales al 100 % |
|---|---|
| 2026 | 9 |
| 2027 | 9 |
| 2028 | 10 |
| 2029 | 11 |
| 2030 y posteriores | 12 |

Distribución: "podrán distribuirse en hasta cuatro horas diarias, en un máximo de cuatro días en ese periodo" **[LEGAL: LFT art. 66, segundo párrafo]**.

### 4.4 Horas extraordinarias al 200 % y tope diario

- La prolongación que supere lo del art. 66 "no podrá ser mayor de cuatro horas a la semana" y se paga "un doscientos por ciento más" **[LEGAL: LFT art. 68, segundo párrafo]**.
- "La suma de las jornadas ordinaria y extraordinaria, en ningún caso podrá ser mayor a doce horas diarias." **[LEGAL: LFT art. 68, tercer párrafo]** → **tope duro de 12 h diarias**.

### 4.5 Descanso semanal y prima dominical

- "Por cada seis días de trabajo se deberá otorgar, por lo menos, un día de descanso con goce de salario íntegro." **[LEGAL: LFT art. 69]**
- Quien labore en domingo tiene "una prima adicional de un veinticinco por ciento, por lo menos" **[LEGAL: LFT art. 71, segundo párrafo]**.

### 4.6 Algoritmo de clasificación (decisión de diseño)

**[DISEÑO]** El motor de cumplimiento (`internal/compliance`) es una función pura y determinista que recibe los eventos efectivos de una semana (eventos originales + ajustes aprobados, ver spec 01) y produce `workday_summaries`.

1. **Semana de cálculo** **[SUPUESTO]**: de lunes 00:00 a domingo 24:00 en la zona horaria del `workplace`. La norma no define el inicio de semana.
2. **Día laboral** (`work_date`) **[SUPUESTO]**: fecha local del inicio de la jornada (`CLOCK_IN`). Un turno nocturno que cruza medianoche pertenece al día en que inició. Si la política define `business_day_cutoff`, una jornada iniciada antes de esa hora local se atribuye al día anterior.
3. **Tiempo trabajado del día** = tiempo entre entradas y salidas menos periodos de descanso registrados (`BREAK_START`/`BREAK_END`). Si no hay descansos registrados, no se descuenta ninguno.
4. **Ordinarias del día** = min(tiempo trabajado, `daily_ordinary_minutes` efectivo). El resto es **extraordinario del día**. Si la persona tiene `weekly_distribution`, las ordinarias de la semana se limitan además al máximo semanal del año (4.1) y a la suma de la distribución pactada.
5. **Clasificación semanal de extras**, recorriendo los días en orden cronológico:
   - Las horas extra de días que exceden **4 h** en el día, o que caen en un **quinto día o posterior con extras** en la semana, se marcan con alerta `OVERTIME_DAILY_DISTRIBUTION_EXCEEDED` / `OVERTIME_DAYS_EXCEEDED` (art. 66). **[SUPUESTO]** Esas horas se clasifican dentro del tramo semanal que les corresponda por orden, y se señalan; la norma no dice cómo pagarlas.
   - Las horas extra, en orden, llenan primero el cupo semanal al 100 % del año (4.3) → `overtime_100_minutes`.
   - Lo que exceda ese cupo va al tramo al 200 % → `overtime_200_minutes`, hasta 4 h semanales.
   - Lo que exceda el tramo al 200 % se registra como `overtime_beyond_200_minutes` con alerta `OVERTIME_WEEKLY_LIMIT_EXCEEDED`. **[SUPUESTO]** La norma no describe ese caso; Khronos lo registra y alerta sin ocultarlo.
6. **Tope diario de 12 h**: si ordinarias + extraordinarias del día > 720 minutos → alerta `DAILY_12H_LIMIT_EXCEEDED`.
7. **Descanso semanal**: si hay más de 6 días consecutivos con trabajo sin un día de descanso → alerta `WEEKLY_REST_MISSING`.
8. **Domingo**: si `work_date` es domingo y hubo trabajo → `sunday_worked = true` y minutos trabajados en domingo, para la prima del 25 %. Khronos no calcula montos de nómina en el MVP.

**Modo de aplicación de los topes [DISEÑO]:** el registro **nunca se rechaza** por exceder un tope: la norma exige documentar la jornada y sus límites; ocultar o impedir el registro de tiempo efectivamente trabajado iría contra la trazabilidad. Los excesos generan **alertas** visibles para RH y en los documentos exportables. Una configuración `enforcement_mode` (`ALERT` por defecto) queda reservada para fases posteriores.

Toda hora se guarda en minutos enteros; los cálculos usan instantes UTC y solo convierten a hora local para determinar fecha y día de la semana (spec 01, sección de zonas horarias).

## 5. Calendario de obligatoriedad y exenciones

### 5.1 Calendario

**[LEGAL: STPS Transitorio Segundo]**

| Fecha | Tamaño de empresa |
|---|---|
| 1 de mayo de 2027 | Grandes (a partir de 251 personas trabajadoras) |
| 1 de enero de 2029 | Medianas (a partir de 51 a 250 personas trabajadoras) |
| 1 de enero de 2030 | Pequeñas (a partir de 11 a 50 personas trabajadoras) |

Las Disposiciones entran en vigor el 1 de enero de 2027 **[LEGAL: STPS Transitorio Primero]**.

**[SUPUESTO]** El calendario habla de "Tamaño de Empresa", mientras que la excepción de microempresas se define por centro de trabajo. Khronos guarda `workplaces.size_band` (`MICRO`, `SMALL`, `MEDIUM`, `LARGE`) y `employers.size_band` como datos informativos; **no** activa ni desactiva el registro automáticamente según la fecha.

### 5.2 Exenciones (STPS Quinta, 15 fracciones)

**[LEGAL: STPS Quinta]**

| Fracc. | Código `exemption_code` | Exceptuados |
|---|---|---|
| I | `MICRO_WORKPLACE` | Micro empresas (centros de trabajo de 1 a 10 personas trabajadoras) |
| II | `VESSELS` | Trabajo de los buques (Cap. III, Título Sexto LFT) |
| III | `AIR_CREW` | Tripulaciones aeronáuticas (Cap. IV) |
| IV | `RAILWAY` | Trabajo ferrocarrilero (Cap. V) |
| V | `ROAD_TRANSPORT` | Trabajo de autotransporte (Cap. VI) |
| VI | `PUBLIC_MANEUVERS` | Maniobras de servicio público (Cap. VII) |
| VII | `PROFESSIONAL_ATHLETES` | Deportistas profesionales (Cap. X) |
| VIII | `ARTISTS` | Artistas, intérpretes o ejecutantes (Cap. XI), productores y directores de producción ejecutiva |
| IX | `HOME_WORK` | Trabajo a domicilio (Cap. XII) |
| X | `DOMESTIC_WORKERS` | Trabajadoras del Hogar (Cap. XIII) |
| XI | `FAMILY_INDUSTRY` | Industria familiar (Cap. XV) |
| XII | `MINING_PROSPECTING` | Desarrollos mineros en prospección y preparación |
| XIII | `OFFSHORE_PLATFORMS` | Trabajo en plataformas marítimas |
| XIV | `FIELD_SALES` | Agentes de comercio, seguros, vendedores, viajantes, propagandistas, impulsores o promotores de ventas y semejantes que trabajan fuera del domicilio de la persona empleadora |
| XV | `TRUST_POSITION` | Personas trabajadoras de confianza (art. 9 LFT) y Director, Gerente, Administrador, Contralor, Auditor, Subdirector, Jefe o Encargado de Departamento y Supervisores de área con autonomía efectiva |

Reglas:
- La excepción es "única y exclusivamente" de la obligación de registrar electrónicamente y **no modifica** los límites, descansos, tiempo extraordinario ni conservación documental **[LEGAL: STPS Quinta, penúltimo párrafo]**.
- Las personas empleadoras exceptuadas **podrán adoptar voluntariamente** un sistema electrónico **[LEGAL: STPS Quinta, último párrafo]**.

**[DISEÑO]** `employees` tiene `exemption_code` (nulo si no aplica) y `registration_mode` (`MANDATORY` | `VOLUNTARY_EXEMPT`). Una persona `VOLUNTARY_EXEMPT` puede registrarse y consultar igual que las demás; el motor de cumplimiento **sí** evalúa sus límites de jornada. La excepción se marca a nivel `employee` (fracciones II–XV) o se deriva de `workplaces.size_band = MICRO` (fracción I).

## 6. Catálogo de incidencias

**[LEGAL: STPS Segunda VIII]** "Incidencia: Hecho que impide o afecta el registro ordinario en una o más ocasiones, **incluyendo** fallas técnicas, omisiones de marcación, corrección de inconsistencias, inasistencias justificadas, periodo vacacional, incapacidades, comisiones de trabajo, **entre otras**." El catálogo es enunciativo.

**[DISEÑO]** Catálogo base del sistema (`is_system = true`), sembrado por empleador:

| Código | Nombre |
|---|---|
| `TECHNICAL_FAILURE` | Falla técnica |
| `MISSED_CLOCK` | Omisión de marcación |
| `INCONSISTENCY_CORRECTION` | Corrección de inconsistencias |
| `JUSTIFIED_ABSENCE` | Inasistencia justificada |
| `VACATION` | Periodo vacacional |
| `DISABILITY` | Incapacidad |
| `WORK_COMMISSION` | Comisión de trabajo |

Cada empleador puede agregar tipos propios (extensibilidad por tenant). Los tipos del sistema no se eliminan; se pueden desactivar los propios. Una incidencia puede referenciar un evento, un día laboral o un rango de fechas, y se incluye en los documentos exportables (Cuarta I).

## 7. Acuerdo, capacitación y datos biométricos

### 7.1 Evidencia de acuerdo

- "El contenido del registro electrónico hará prueba plena si se acredita que fue acordado entre la persona trabajadora y empleadora." **[LEGAL: LFT art. 132 XXXIV, párr. 3]**
- Cada empresa debe adecuar contratos individuales y, en su caso, colectivos para incorporar el uso del sistema y definir su implementación **[LEGAL: STPS Décima Primera I]**.

**[DISEÑO]** `employee_agreements` guarda por persona trabajadora (o por contrato colectivo referenciado) el tipo de documento, fecha, versión, hash SHA-256 del archivo y referencia de almacenamiento. Khronos **no** determina valor probatorio; solo conserva la evidencia.

### 7.2 Capacitación

Las personas trabajadoras deben ser capacitadas para "capturar su entrada y salida, generar incidencias y consultar la información respectiva" **[LEGAL: STPS Décima Primera III]**. **[DISEÑO]** El producto cubre esas tres funciones en la app; opcionalmente `employees.trained_on` registra la fecha de capacitación como evidencia administrativa.

### 7.3 Datos biométricos

- Los biométricos pueden usarse si son estrictamente necesarios; son datos personales sensibles y requieren aviso de privacidad previo **[LEGAL: STPS Décima]**.
- Los lectores biométricos son uno de los mecanismos de identificación posibles, no obligatorio **[LEGAL: STPS Séptima II a)]**.

**[DISEÑO: D4]** En el MVP Khronos **no recibe ni guarda datos biométricos en el servidor**. La app Flutter puede usar la biometría **local** del dispositivo (Face ID / huella) solo para desbloquear la app o confirmar la identidad ante el sistema operativo; al servidor solo llega el resultado de la autenticación de la cuenta. Si en el futuro un cliente requiere biométricos en servidor, será un módulo optativo con registro del aviso de privacidad previo (spec 03).

## 8. Retención

- "La información contenida en el Registro Electrónico deberá resguardarse por lo menos, durante el último año y un año después de que se extinga la relación laboral." **[LEGAL: STPS Octava]**
- Respaldo y conservación que garanticen inalterabilidad y trazabilidad **[LEGAL: STPS Séptima III; Segunda XIII]**.

**[DISEÑO: D7]**
- Por defecto: **1 año activo** (relación vigente) **+ 1 año después de la baja** (`employees.terminated_on + 1 año`).
- Configurable por empleador hacia arriba: `employers.retention_active_months` (por defecto 12) y `retention_after_termination_months` (por defecto 12). Nunca por debajo del mínimo legal: la API rechaza valores menores.
- **Acción al vencer: diferida.** Por defecto Khronos **conserva** los datos y los marca como elegibles para la política futura (`retention_eligible_at`). No hay borrado automático, archivado en frío ni anonimización en el MVP.
- Ningún proceso de retención puede ejecutar `DELETE` sobre `attendance_events`, `attendance_adjustments` ni su historial (spec 01).

## 9. Consulta y aclaraciones

**[LEGAL: STPS Sexta]** "La persona trabajadora podrá consultar sus registros y podrá solicitar la aclaración o corrección de inconsistencias. Esta solicitud de aclaración la podrá realizar dentro de los 15 días siguientes contados a partir de la fecha en que se haya realizado el registro que pretenda aclarar o corregir de acuerdo con el contrato individual de trabajo, el contrato colectivo de trabajo o el reglamento interior de trabajo."

La norma **no** precisa si los 15 días son naturales o hábiles, remite el procedimiento al contrato o reglamento y **no** ordena bloquear solicitudes fuera de plazo.

**[DISEÑO: D6]** Política por empleador (`employer_dispute_policies`):

| Parámetro | Valores | Por defecto |
|---|---|---|
| `window_days` | entero ≥ 1 | 15 |
| `day_count` | `CALENDAR` (naturales) / `BUSINESS` (hábiles) | `CALENDAR` **[SUPUESTO]** |
| `approver_roles` | subconjunto de `hr_reviewer`, `supervisor`, `employer_admin` | `hr_reviewer`, `employer_admin` |
| `late_policy` | `ALLOW_FLAGGED` (acepta y marca fuera de plazo) / `REQUIRE_ADMIN_OVERRIDE` (requiere permiso especial) / `REJECT` | `ALLOW_FLAGGED` |

Días hábiles **[SUPUESTO]**: lunes a viernes, excluyendo los días de descanso obligatorio del calendario `holidays` del empleador. Detalle de estados y flujo en el [spec 04](04-portal-aclaraciones-y-exportacion.md).

Toda corrección derivada de una aclaración es un **ajuste nuevo trazable** que referencia el evento original, sin modificarlo **[LEGAL: STPS Segunda VII, Novena Integridad]** implementado con `attendance_adjustments` **[DISEÑO]**.

## 10. Resumen de trazabilidad

| Tema | Fuente legal | Spec |
|---|---|---|
| Datos mínimos | STPS Cuarta | 00, 01, 04 |
| Timestamp automático | STPS Séptima I | 01, 02 |
| Inalterabilidad y trazabilidad | STPS Segunda VII, Séptima III, Novena | 01, 05 |
| Identificación con mecanismos autorizados | STPS Segunda VI, Séptima II | 02, 03 |
| Registro alternativo / offline | STPS Séptima VI | 01, 02, 03 |
| Exportación JSON/CSV y PDF | STPS Séptima V | 04 |
| Autenticidad, integridad, confidencialidad, no repudio | STPS Novena | 01, 04 |
| Consulta y aclaración | STPS Sexta | 04 |
| Conservación | STPS Octava | 00 (§2.1 tenants suspendidos), 01, 04 |
| Modo Super Admin y jerarquía de plataforma | Diseño (D3) | 00, 01, 02, 03, 05 |
| Presencial y teletrabajo | STPS Décima Primera II | 03 |
| Límites de jornada | LFT arts. 58, 59, 61, 66, 68, 69, 71 y transitorios | 00, 01, 05 |
