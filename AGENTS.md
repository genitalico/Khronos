# AGENTS.md — Reglas para agentes de código

Este repositorio implementa un **Registro Electrónico de la Jornada Laboral** sujeto a la Ley Federal del Trabajo y a las Disposiciones de la STPS. Estas reglas aplican a cualquier agente (y persona) que trabaje aquí.

## 1. Fuente de verdad legal

- La normativa oficial está en `docs/normativa/`:
  - `lft-2026-05-01.txt` — Decreto de reforma a la LFT (DOF 1 de mayo de 2026, edición vespertina).
  - `stps-2026-12-16.txt` — Disposiciones de carácter general de la STPS (DOF 16 de diciembre de 2026).
  - `matriz-cumplimiento.md` — trazabilidad norma → requisito.
- **No inventes** artículos, fracciones, plazos, cifras ni obligaciones. Si citas una regla, indica su fuente (artículo/fracción de la LFT o Disposición y fracción de la STPS) y verifica contra los textos.
- **No modifiques** los archivos `.txt` de `docs/normativa/`; son copias exactas de los textos oficiales.
- **Separa siempre** la *obligación legal literal* de la *decisión de ingeniería*. Por ejemplo, la inalterabilidad y la trazabilidad son obligación (Disposición Segunda VII, Séptima III, Novena); un ledger append-only o una cadena de hashes SHA-256 son medios técnicos para cumplirla, no un mandato de la norma.
- Si la norma es ambigua (por ejemplo, si los "15 días siguientes" de la Disposición Sexta son naturales o hábiles), no la resuelvas por tu cuenta: regístrala en `docs/decisiones-pendientes.md` o como supuesto explícito en el spec correspondiente.
- La interpretación de lo no previsto en las Disposiciones corresponde a la STPS (Disposición Décima Segunda).

## 2. Invariantes no negociables

Derivan de la inalterabilidad, la trazabilidad y el no repudio exigidos por la norma:

1. **Sin `DELETE` ni `UPDATE` destructivo sobre los eventos de asistencia.** Un evento registrado no se borra ni se sobrescribe.
2. **Las correcciones son nuevos registros trazables.** Toda modificación o ajuste referencia el registro original, conserva el valor anterior, el motivo, quién lo hizo y cuándo.
3. **Timestamps automáticos y no editables.** La fecha y hora de cada evento la asigna el sistema (Disposición Séptima I); el cliente no puede fijarla como hora oficial. En registros alternativos/offline se conserva además la evidencia de la fecha y hora en que se generaron originalmente (Séptima VI).
4. **No repudio.** Toda generación, modificación, validación o acción sobre un registro debe poder atribuirse de manera verificable a quien la efectuó (Disposición Novena).
5. **Aislamiento por tenant / persona empleadora.** Ninguna consulta o exportación puede mezclar datos de distintas personas empleadoras ni exponer datos de una persona trabajadora a otra no autorizada.

Cualquier cambio que toque estas invariantes requiere actualizar el spec correspondiente y las pruebas que las verifican.

## 3. Documentación

- Documentación, specs, commits y comentarios en **español**, salvo identificadores de código.
- Antes de redactar specs o código, revisa `docs/decisiones-pendientes.md`; no des por cerrada una decisión abierta.
- Si un requisito cambia, actualiza la matriz de cumplimiento y el spec afectado en el mismo cambio.
- No agregues al repo archivos grandes o temporales (PDFs, HTML descargados, volcados) salvo que se pida explícitamente.

## 4. Pruebas

- Las invariantes de la sección 2 deben tener pruebas automatizadas.
- Cubre los casos de jornada y horas extra por año (tablas 2026–2030), el tope de 12 h diarias, la sincronización de registros offline y las zonas horarias / cambios de horario.
- No des por terminado un cambio si las pruebas fallan o no se ejecutaron; repórtalo.

## 5. Seguridad y datos personales

- **Nunca** imprimas, registres en logs ni commitees secretos (tokens, contraseñas, llaves privadas, cadenas de conexión con credenciales). Usa variables de entorno o archivos ignorados por git (por ejemplo `.env`).
- Los datos de asistencia, CURP, RFC y sobre todo los **datos biométricos** (datos personales sensibles, Disposición Décima) son datos personales: no los uses en pruebas, ejemplos o logs con datos reales.
- No hagas `push`, no crees repositorios remotos ni cambies configuración compartida sin instrucción explícita.
