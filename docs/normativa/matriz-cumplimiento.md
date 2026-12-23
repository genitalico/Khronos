# Matriz de cumplimiento

Trazabilidad entre la normativa oficial y los requisitos del software. Fuentes: [`lft-2026-05-01.txt`](lft-2026-05-01.txt) y [`stps-2026-12-16.txt`](stps-2026-12-16.txt).

Convenciones:

- **LFT** = Decreto de reforma a la Ley Federal del Trabajo (DOF 1 de mayo de 2026, edición vespertina).
- **STPS** = Disposiciones de carácter general de la STPS (DOF 16 de diciembre de 2026).
- Las citas entre comillas son literales de los textos oficiales.
- Las columnas "Requisito de software" son **interpretaciones de diseño** derivadas de la norma; cuando algo no lo exige literalmente la norma, se indica en la sección [Obligaciones legales vs. decisiones de ingeniería](#obligaciones-legales-literales-vs-decisiones-de-ingeniería).

---

## 1. Obligación de registro y valor probatorio

| Fuente | Texto / contenido | Requisito de software |
|---|---|---|
| LFT art. 132, fracc. XXXIV, párr. 1 | "Registrar de manera electrónica la jornada laboral de cada persona trabajadora, incluyendo el horario de inicio y finalización; así como proporcionarlo a la autoridad cuando se le requiera." | Registrar inicio y fin de jornada por persona trabajadora; exportar/entregar el registro a la autoridad **solo cuando lo requiera** (también STPS Tercera). No hay envío periódico. |
| LFT art. 132, fracc. XXXIV, párr. 2 | La STPS expedirá las disposiciones de carácter general que determinen ámbito de aplicación y excepción. | El alcance se determina por las Disposiciones STPS. |
| LFT art. 132, fracc. XXXIV, párr. 3 | "El contenido del registro electrónico hará prueba plena si se acredita que fue acordado entre la persona trabajadora y empleadora." | Guardar evidencia del acuerdo (ver STPS Décima Primera I: adecuación de contratos). El valor probatorio depende de acreditar el **acuerdo**, no de un aviso de privacidad. |
| LFT art. 994, fracc. IV Bis | "De 250 a 5000 Unidades de Medida y Actualización, a la persona empleadora obligada que incumpla con lo dispuesto por la fracción XXXIV del artículo 132 de esta Ley." | Motivación de negocio; no genera requisito funcional directo. |
| LFT Transitorio Primero | El Decreto entra en vigor el 1 de mayo de 2026. | — |
| LFT Transitorio Quinto | Las disposiciones de carácter general entran en vigor a partir del 1 de enero de 2027. | — |
| LFT Transitorio Séptimo | La reducción de jornada no implica disminución de sueldos, salarios o prestaciones. | Si el sistema calcula pagos, no reducir salario por la reducción de jornada. |

## 2. Jornada ordinaria, horas extra y descansos (LFT)

Estas reglas impactan el cálculo de horas ordinarias, extraordinarias y alertas de los resúmenes de jornada.

### 2.1 Jornada ordinaria semanal (art. 59 + Transitorio Segundo LFT)

| Año (desde el 1 de enero) | Jornada laboral semanal (h) |
|---|---|
| 2026 | 48 |
| 2027 | 46 |
| 2028 | 44 |
| 2029 | 42 |
| 2030 | 40 |

- Art. 61: jornada diaria de **8 h diurna, 7 h nocturna y 7.5 h mixta**.
- Art. 58, segundo párrafo: la jornada "podrá ser distribuida de común acuerdo por las personas empleadoras y trabajadoras".

### 2.2 Horas extra al 100 % (art. 66 + Transitorio Cuarto LFT)

| Año (desde el 1 de enero) | Horas extras semanales |
|---|---|
| 2026 | 9 |
| 2027 | 9 |
| 2028 | 10 |
| 2029 | 11 |
| 2030 | 12 |

Art. 66, segundo párrafo: "El trabajo extraordinario no excederá de doce horas en una semana, las cuales podrán distribuirse en hasta cuatro horas diarias, en un máximo de cuatro días en ese periodo." → Distribución: **hasta 4 h diarias** y **máximo 4 días** en la semana.

### 2.3 Horas extra al 200 % y tope diario (art. 68 LFT)

- "La prolongación del tiempo extraordinario que supere lo establecido en el artículo 66 de esta Ley, no podrá ser mayor de cuatro horas a la semana y obliga a la persona empleadora a pagar un doscientos por ciento más..." → **máximo 4 h semanales al 200 %**.
- "La suma de las jornadas ordinaria y extraordinaria, en ningún caso podrá ser mayor a doce horas diarias." → **tope duro diario de 12 h**.

### 2.4 Descanso y prima dominical

- Art. 69: "Por cada seis días de trabajo se deberá otorgar, por lo menos, un día de descanso con goce de salario íntegro."
- Art. 71, segundo párrafo: "Las personas que laboren en domingo tendrán derecho a una prima adicional de un veinticinco por ciento, por lo menos, sobre el salario de los días ordinarios de trabajo."

### 2.5 Requisitos de software derivados

| Requisito | Fuente |
|---|---|
| Calcular horas ordinarias y extraordinarias por día y por semana, con límites parametrizados por año de vigencia. | Arts. 59, 66, 68; Transitorios Segundo y Cuarto |
| Clasificar horas extra en tramo al 100 % (dentro del límite del art. 66) y al 200 % (excedente, hasta 4 h/sem). | Arts. 66 y 68 |
| Detectar y señalar: extras > 4 h en un día, extras en más de 4 días de la semana, suma ordinaria + extraordinaria > 12 h en un día. | Arts. 66 y 68 |
| Considerar tipo de jornada (diurna, nocturna, mixta) y distribución acordada. | Arts. 58 y 61 |
| Registrar días de descanso y trabajo en domingo (para prima dominical). | Arts. 69 y 71; STPS Cuarta I ("en su caso, periodos de descanso") |

## 3. Calendario de obligatoriedad por tamaño (STPS Transitorio Segundo)

| Fecha | Tamaño de empresa |
|---|---|
| 1 de mayo de 2027 | Grandes (a partir de 251 personas trabajadoras) |
| 1 de enero de 2029 | Medianas (a partir de 51 a 250 personas trabajadoras) |
| 1 de enero de 2030 | Pequeñas (a partir de 11 a 50 personas trabajadoras) |

- Microempresas, "centros de trabajo que empleen de 1 a 10 personas trabajadoras": exceptuadas (STPS Quinta I).
- Las Disposiciones entran en vigor el 1 de enero de 2027 (STPS Transitorio Primero).
- Nota: el calendario habla de "Tamaño de Empresa", mientras que la excepción de microempresas se define por **centro de trabajo** (STPS Segunda II y Quinta I). Cómo se mide el tamaño en empresas con varios centros es un supuesto a documentar.

## 4. Exenciones (STPS Quinta, 15 fracciones)

| Fracc. | Exceptuados |
|---|---|
| I | Micro empresas, es decir centros de trabajo que empleen de 1 a 10 personas trabajadoras. |
| II | Trabajo de los buques (Capítulo III, Título Sexto de la Ley). |
| III | Trabajo de las tripulaciones aeronáuticas (Capítulo IV, Título Sexto). |
| IV | Trabajo ferrocarrilero (Capítulo V, Título Sexto). |
| V | Trabajo de autotransporte (Capítulo VI, Título Sexto). |
| VI | Maniobras de servicio público (Capítulo VII, Título Sexto). |
| VII | Deportistas profesionales (Capítulo X, Título Sexto). |
| VIII | Artistas, intérpretes o ejecutantes (Capítulo XI, Título Sexto), así como productores y directores de producción ejecutiva. |
| IX | Trabajo a domicilio (Capítulo XII, Título Sexto). |
| X | Trabajadoras del Hogar (Capítulo XIII, Título Sexto). |
| XI | Industria familiar (Capítulo XV, Título Sexto). |
| XII | Desarrollos mineros en las etapas de prospección y preparación. |
| XIII | Trabajo en plataformas marítimas. |
| XIV | Agentes de comercio, de seguros, vendedores, viajantes, propagandistas, impulsores o promotores de ventas y otros semejantes, que realicen sus actividades fuera del domicilio de la persona empleadora. |
| XV | Personas trabajadoras de confianza (art. 9 LFT) y categorías de Director, Gerente, Administrador, Contralor, Auditor, Subdirector, Jefe o Encargado de Departamento y Supervisores de área, "en función que gozan de autonomía efectiva para organizar, distribuir, interrumpir y reanudar su tiempo de trabajo". |

- Las excepciones "no modifica[n] las obligaciones de observar sus límites, descansos, tiempo extraordinario, conservación documental o cualquier otra prevista en la Ley".
- "Las personas empleadoras exceptuadas podrán adoptar voluntariamente un sistema electrónico de registro de jornada." → El sistema debe permitir registrar a personas exceptuadas de forma voluntaria y marcar el motivo de excepción.

## 5. Datos mínimos obligatorios (STPS Cuarta)

"El registro electrónico de la Jornada Laboral deberá recabar la información que permita identificar:"

| Fracc. | Datos | Requisito de software |
|---|---|---|
| I | "Fecha, hora de inicio y de finalización de la jornada laboral, horas ordinarias, horas extraordinarias, incidencias y, en su caso, periodos de descanso." | Eventos de entrada/salida; cálculo de horas ordinarias/extraordinarias; incidencias; periodos de descanso cuando aplique. |
| II | "Nombre de la persona empleadora o razón social, según su naturaleza jurídica, Registro Federal de Contribuyentes o registro patronal." | Datos de la persona empleadora en el registro y en las exportaciones. |
| III | "Nombre de la persona trabajadora, Clave Única de Registro de Población, puesto o categoría." | Datos de la persona trabajadora en el registro y en las exportaciones. |

## 6. Incidencias: catálogo abierto (STPS Segunda VIII)

"Incidencia: Hecho que impide o afecta el registro ordinario en una o más ocasiones, **incluyendo** fallas técnicas, omisiones de marcación, corrección de inconsistencias, inasistencias justificadas, periodo vacacional, incapacidades, comisiones de trabajo, **entre otras**."

- El catálogo es **enunciativo, no limitativo**: modelarlo como catálogo configurable/extensible por persona empleadora, con al menos los siete tipos mencionados.

## 7. Consulta y aclaración (STPS Sexta)

"La persona trabajadora podrá consultar sus registros y podrá solicitar la aclaración o corrección de inconsistencias. Esta solicitud de aclaración la podrá realizar dentro de los 15 días siguientes contados a partir de la fecha en que se haya realizado el registro que pretenda aclarar o corregir de acuerdo con el contrato individual de trabajo, el contrato colectivo de trabajo o el reglamento interior de trabajo."

| Aspecto | Qué dice la norma | Requisito de software |
|---|---|---|
| Consulta | La persona trabajadora podrá consultar sus registros. | Portal/consulta individual para la persona trabajadora. |
| Plazo | "15 días siguientes"; no precisa si son naturales o hábiles. | Plazo configurable por persona empleadora (ver D6). |
| Procedimiento | Remite al contrato individual, colectivo o reglamento interior. | Flujo de aclaración configurable; toda corrección como ajuste trazable. |
| Fuera de plazo | No ordena bloquear solicitudes fuera de plazo. | Comportamiento configurable; no asumir bloqueo como obligación legal. |

## 8. Elementos mínimos del sistema (STPS Séptima)

"La Autoridad Laboral respetará la Neutralidad Tecnológica; sin embargo, deberá contar, por lo menos, con los siguientes elementos:"

| Fracc. | Elemento | Requisito de software |
|---|---|---|
| I | "Funcionalidades que permitan el registro de la identificación de cada persona trabajadora en una base de datos, incorporando de manera automática la fecha y hora exacta de cada evento." | Persistencia en base de datos; timestamp asignado por el sistema, no por el usuario. |
| II | Identificación individual: a) lectores de datos biométricos; b) tarjetas o credenciales electrónicas; c) certificados digitales; d) dispositivos móviles; e) códigos de verificación; f) bitácoras digitales, o g) cualquier otro mecanismo equivalente. | Autenticación por mecanismos **previamente autorizados** (Segunda VI); diseño que admita varios mecanismos. |
| III | "Configuraciones de respaldo o conservación e integridad de la información que garanticen la inalterabilidad y la trazabilidad de los registros." | Respaldos; registros inalterables con historial de modificaciones (ver Segunda VII y XIII). |
| IV | Medidas de seguridad administrativas, físicas y técnicas conforme a la LFPDPPP. | Control de acceso, cifrado, bitácoras de acceso, políticas. |
| V | "documentos electrónicos en formato Notación de Objeto de JavaScript (.JSON) o de texto plano en valores separados por comas (.CSV) y formato de documento portátil (.PDF)" para exportación. | Exportación en **.JSON o .CSV** y en **.PDF**. |
| VI | "Mecanismos de registro alternativo que permitan el registro continuo de la jornada laboral ante fallas de conectividad, interrupciones en el suministro de energía eléctrica, imposibilidad de la persona trabajadora o cualquier otra incidencia". Los registros alternativos "deberán incorporarse al sistema de registro electrónico tan pronto como se restablezcan las condiciones de operación, preservando su integridad, trazabilidad y evidencia de la fecha y hora en que fueron originalmente generados." | Modo contingencia/offline; al sincronizar, conservar la hora original de generación y marcar el origen alternativo. |

Definiciones relacionadas (Segunda):

- IV. **Disponibilidad:** información accesible cuando la requieran las personas trabajadoras o la autoridad laboral.
- V. **Documento electrónico:** "Archivo digital generado por el sistema que contiene datos individualizados, exportable y en formato legible."
- VII. **Inalterabilidad:** los datos "no puedan ser borrados o manipulados, asegurando la integridad de la información original y de su historial."
- XI. **Registro alternativo:** mecanismo temporal cuando no sea posible usar el sistema electrónico.
- XII. **Registro electrónico:** "Conjunto de datos generados automáticamente por el sistema..."

## 9. Conservación (STPS Octava)

"La información contenida en el Registro Electrónico deberá resguardarse por lo menos, durante el último año y un año después de que se extinga la relación laboral."

- Mínimo: **último año** (relación vigente) + **1 año después de la baja**.
- No hay borrado físico de eventos antes de vencer el plazo de conservación aplicable.

## 10. Características de los documentos electrónicos (STPS Novena)

| Atributo | Texto | Requisito de software |
|---|---|---|
| **Autenticidad** | "El documento electrónico tendrá que reflejar su origen y la identidad de la persona emisora, así como su vinculación con el sistema de registro de la jornada." | Las exportaciones identifican emisor, sistema y origen. |
| **Integridad** | "Deberán mantenerse completos e inalterables desde su generación y cualquier modificación o actualización posterior deberá quedar debidamente registrada, conservando su trazabilidad de forma que sea posible identificar los cambios realizados." | Documentos completos; historial de cambios identificable. |
| **Confidencialidad** | "Protección contra consultas, uso o divulgación por personas no autorizadas, de conformidad con la normatividad aplicable en materia de protección de datos personales y seguridad de la información." | Control de acceso a consultas y exportaciones. |
| **No repudio** | "Garantía en que la generación, modificación, validación o cualquier otra acción realizada sobre un registro electrónico pueda ser atribuida de manera verificable a la persona que la efectuó, impidiendo que ésta pueda desconocer posteriormente su intervención." | Cada acción queda atribuida a un actor autenticado (persona, dispositivo o proceso) de forma verificable. |

## 11. Datos biométricos y aviso de privacidad (STPS Décima)

- Se pueden usar datos biométricos "siempre y cuando sean los estrictamente necesarios", como datos personales sensibles conforme a la LFPDPPP; prohibido su uso para fines distintos.
- "Previo a su utilización, la persona empleadora deberá informar a la persona trabajadora, a través del aviso de privacidad..."
- Requisito: si se usan biométricos, minimizar los datos (preferir plantillas, no imágenes), restringir finalidad y registrar que se entregó el aviso de privacidad antes de usarlos. El aviso de privacidad de la Décima se refiere al uso de **datos biométricos**; no es lo que otorga valor probatorio (eso es el acuerdo del art. 132 XXXIV).

## 12. Implementación (STPS Décima Primera)

| Fracc. | Texto | Implicación |
|---|---|---|
| I | Adecuar contratos de trabajo y, en su caso, colectivos, "para incorporar la obligación del uso de un sistema de registro electrónico de asistencia... y definir la forma de su implementación." | Registrar la evidencia del acuerdo/contrato por persona trabajadora (relacionado con el valor probatorio). |
| II | "En los esquemas de jornada híbrida, el sistema deberá permitir registrar tanto las jornadas presenciales como las realizadas bajo la modalidad de teletrabajo, conservando la información correspondiente de manera integral." | Registrar modalidad (presencial / teletrabajo) de forma integral. |
| III | Capacitar a todas las personas trabajadoras para "capturar su entrada y salida, generar incidencias y consultar la información respectiva." | Obligación de la empresa; el sistema debe cubrir esas tres funciones y facilitar la capacitación. |

## 13. Otros

- STPS Tercera: alcance obligatorio salvo excepciones de la Quinta; entrega a la autoridad **cuando le sea requerido**.
- STPS Décima Segunda: lo no previsto y la interpretación corresponden a la STPS.

---

## Obligaciones legales literales vs. decisiones de ingeniería

### Obligaciones legales literales (exigidas por la norma)

- Registrar electrónicamente la jornada, incluyendo inicio y finalización, y entregarlo a la autoridad cuando lo requiera (LFT 132 XXXIV).
- Datos mínimos de la Cuarta (fecha, horas de inicio/fin, ordinarias, extraordinarias, incidencias, descansos; empleador con RFC o registro patronal; trabajador con CURP y puesto).
- Fecha y hora de cada evento incorporada **de manera automática** (Séptima I).
- Inalterabilidad y trazabilidad de los registros y su historial (Segunda VII, Séptima III, Novena Integridad).
- Respaldo / conservación (Segunda XIII, Séptima III).
- Disponibilidad (Segunda IV).
- Seguridad de datos personales conforme a la LFPDPPP (Séptima IV); biométricos solo si necesarios y con aviso de privacidad previo (Décima).
- Exportación en .JSON o .CSV y en .PDF (Séptima V).
- Registro alternativo ante contingencias, incorporado después preservando integridad, trazabilidad y evidencia de la hora original (Séptima VI).
- Consulta por la persona trabajadora y aclaraciones dentro de 15 días siguientes (Sexta).
- Conservación mínima: último año + 1 año después de la baja (Octava).
- Documentos electrónicos con autenticidad, integridad, confidencialidad y no repudio (Novena).
- Registro integral de jornadas presenciales y de teletrabajo (Décima Primera II).
- Límites de jornada ordinaria, horas extra y tope de 12 h diarias, descansos y prima dominical (LFT arts. 58, 59, 61, 66, 68, 69, 71 y transitorios).

### Decisiones de ingeniería recomendadas (no exigidas literalmente)

Estas técnicas ayudan a cumplir inalterabilidad, trazabilidad, integridad y no repudio, pero la norma **no las menciona** (es neutral tecnológicamente, Segunda X):

| Técnica | Para qué sirve | Estado |
|---|---|---|
| Ledger *append-only* de eventos | Cumplir inalterabilidad: correcciones como nuevos registros | Recomendada |
| Cadena de hashes SHA-256 entre eventos | Detectar alteraciones | Recomendada (D5) |
| Identificadores UUID v7 | Orden temporal e idempotencia | Recomendada |
| Encabezado `Idempotency-Key` | Evitar duplicados en reintentos | Recomendada |
| Endpoint `batch-sync` para registros offline | Incorporar registros alternativos | Recomendada |
| Sincronización de reloj con NTP | Hora exacta confiable del servidor | Recomendada |
| Geolocalización | Evidencia adicional de ubicación | Opcional; implica datos personales adicionales |
| Firma digital / sellado de tiempo en exportaciones | Reforzar autenticidad y no repudio de documentos | Recomendada (D5) |
| Retención configurable, p. ej. 5 años por el Código Fiscal de la Federación, con archivado en frío | Cubrir obligaciones de conservación de otras normas | Configurable (D7); el mínimo legal es el de la Octava |
