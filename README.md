# Registro Electrónico de la Jornada Laboral (México 2027)

Sistema para que las personas empleadoras en México registren electrónicamente la jornada laboral de cada persona trabajadora, conforme a la reforma de la Ley Federal del Trabajo en materia de reducción de la jornada laboral y a las disposiciones de la Secretaría del Trabajo y Previsión Social (STPS).

> **Estado:** documentación base y normativa. Todavía no hay código; primero se definirán la tecnología y las decisiones abiertas (ver [`docs/decisiones-pendientes.md`](docs/decisiones-pendientes.md)) y después se redactarán los specs.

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

## Estructura del repositorio

```
.
├── README.md
├── AGENTS.md                     # Reglas para agentes de código
├── .gitignore
└── docs/
    ├── normativa/
    │   ├── README.md             # Índice de fuentes oficiales del DOF
    │   ├── lft-2026-05-01.txt    # Texto del Decreto LFT (DOF 01/05/2026, vespertina)
    │   ├── stps-2026-12-16.txt   # Texto de las Disposiciones STPS (DOF 16/12/2026)
    │   └── matriz-cumplimiento.md# Trazabilidad norma → requisito
    ├── decisiones-pendientes.md  # Decisiones D1..Dn por acordar antes de los specs
    └── specs/                    # Specs técnicos (pendientes)
```

## Specs planeados

Se redactarán en `docs/specs/` una vez cerradas las decisiones pendientes. Ruta prevista (nombres tentativos, tomados de la propuesta inicial):

| Spec | Contenido previsto |
|---|---|
| `00-dominio-y-cumplimiento.md` | Reglas LFT/STPS, alcance y exenciones, límites de jornada y horas extra, retención, ventana de aclaración |
| `01-modelo-de-datos.md` | Registro de eventos, correcciones/ajustes, catálogo de incidencias, resúmenes de jornada |
| `02-api-y-autenticacion.md` | Endpoints, idempotencia, roles y permisos, mecanismos de autenticación, sincronización offline |
| `03-modalidades-y-contingencia.md` | Presencial, híbrido/teletrabajo, kiosco/biométrico, registro alternativo y sincronización posterior |
| `04-portal-empleado-y-aclaraciones.md` | Consulta por la persona trabajadora, aclaraciones, exportación .JSON/.CSV y .PDF |
| `05-pruebas-e-invariantes.md` | Inmutabilidad, trazabilidad, zonas horarias y cambios de horario, casos borde de jornada |

## Próximos pasos

1. Definir con Galileo las decisiones de [`docs/decisiones-pendientes.md`](docs/decisiones-pendientes.md): nombre y namespace en GitLab, stack y base de datos, multi-tenant, clientes, integridad/no repudio, aclaraciones, retención y despliegue.
2. Redactar los specs `docs/specs/00` a `05` sobre la [matriz de cumplimiento](docs/normativa/matriz-cumplimiento.md).
3. Implementar primero el modelo de datos y las pruebas de invariantes, antes de exponer API o interfaces.
