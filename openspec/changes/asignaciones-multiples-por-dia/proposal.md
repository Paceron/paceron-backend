# Proposal

## Objetivo

Hoy un grupo tiene **una sola** actividad por día: `group_calendar_days` tiene
`UNIQUE(group_id, date)`, y un día de un plan del catálogo (`plan_days`) es uno solo por
`sequence_no`. Un entrenador que reparte contenido por momento del día (fuerza a la mañana,
cardio a la tarde) no puede representarlo — no es un caso de borde, es cómo trabaja cualquier
plan con más de un estímulo diario.

Este change levanta esa restricción de uno-por-día en el calendario de grupo y en el plan del
catálogo: una fecha de un grupo pasa a admitir N asignaciones, y un día de un plan pasa a admitir
N actividades. Junto con eso, dos cambios que vienen pegados al mismo pedido: el valor `rest` del
enum deja de existir (un día sin filas **es** un día de descanso, no hace falta una fila que lo
diga) y el horario (`time_from`/`time_to`) deja de ser exclusivo de las asignaciones presenciales
— una asíncrona puede opcionalmente llevar una ventana horaria sugerida.

## Alcance

- **Modelo de datos.** `group_calendar_days` se renombra a `group_assignments`: se elimina
  `UNIQUE(group_id, date)`, se agrega `position` (orden entre asignaciones sin horario del mismo
  día) y se renombran `presencial_time_from`/`presencial_time_to`/`presencial_location` a
  `time_from`/`time_to`/`location` (mismo tipo, sin cambio de semántica de almacenamiento).
  `plan_days` se renombra a `plan_activities`: `sequence_no` deja de ser único por plan, se agrega
  `position` e `id` propio. `training_plans` gana `day_count`, autoritativo y no derivado de las
  filas.
- **`rest` se elimina** de los dos enums (`GroupAssignmentKind`, `PlanActivityKind`) y de la base,
  vía `DELETE` explícito antes de migrar. Un día/slot sin filas es el único representante de
  "descanso".
- **Rutas direccionadas por id de asignación**, no por fecha: `POST /groups/{id}/calendar` crea,
  `PUT`/`DELETE /groups/{id}/calendar/assignments/{assignmentId}` edita/borra una. La ruta por
  fecha (`DELETE /groups/{id}/calendar/{date}`) se conserva solo para vaciar el día completo.
- **Horario desacoplado de `is_presencial`**: `time_from`/`time_to` válidos para cualquier `kind`
  y cualquier valor de `is_presencial` (deben venir los dos juntos o ninguno, `time_to > time_from`
  estricto). `is_presencial` deja de estar gateado por `kind='training'` — una actividad `other`
  también puede ser presencial.
- **Colisión presencial intra-grupo, nueva y bloqueante**: dos asignaciones presenciales del mismo
  grupo y la misma fecha no pueden superponerse en horario (intervalos medio abiertos
  `[from, to)`). Rechazo `409` sin `force` que lo salve. Las asíncronas nunca colisionan, ni entre
  sí ni con una presencial. `kind='cancelled'` nunca participa.
- **`presencial_collision` para el corredor**: `GET /users/{id}/member-calendar` suma el mismo
  campo que `administered-calendar` ya devuelve, para avisar (sin bloquear) cuando dos grupos
  distintos de un mismo corredor tienen presenciales que se superponen.
- **`bulk` pasa a ser aditivo** (agrega una asignación a cada fecha, no pisa lo que ya está) y
  `force` del `stamp` se precisa como "vaciar el día y escribir el del plan" — nunca fusionar. Un
  `sequence_no` vacío en el plan no cuenta como conflicto y no vacía esa fecha del grupo.
- **Planes del catálogo**: el shape de `days` pasa a ser anidado (`{sequence_no, activities: []}`)
  en vez de plano, con `day_count` mandado por el cliente y validado server-side.

## No alcance

- **No se cambia la regla de día cerrado.** Sigue siendo "cerrado solo si la fecha es
  estrictamente anterior a hoy en hora de referencia del producto" (Gap 39 / PR #133). Lo único
  que cambia es la granularidad sobre la que se evalúa: por asignación en vez de por día, porque
  ahora puede haber varias por fecha. `isCalendarDayClosed` conserva firma e implementación.
- **No se agrega colisión bloqueante entre equipos distintos.** El caso cross-equipo con dueños
  distintos sigue sin chequearse al escribir — se resuelve solo del lado de la lectura
  (`presencial_collision`), porque el entrenador de un equipo no tiene visibilidad del calendario
  de otro y bloquear le daría a uno poder de veto sobre la agenda del otro.
- **No se agrega recurrencia** ("todos los martes a las 18"). Eso sigue siendo `bulk` sobre fechas
  elegidas a mano.
- **No se toca el módulo de sesión en vivo, feedback, asistencia ni dashboard.** Todos cuelgan de
  `session_instance_id`, que sigue viviendo en la asignación — no en el día — y no se enteran de
  este cambio.
- **No se agrega auditoría ni versión histórica de asignaciones.** Editar o borrar sigue siendo
  destructivo, igual que hoy.
- **No se migran datos de producción con ventana de downtime coordinada.** No hay datos reales
  todavía en este dominio; si eso cambia antes de implementar, revisar el plan de migración antes
  de ejecutar el `DELETE`/`RENAME`.

## Métrica de éxito

Un grupo puede tener dos asignaciones presenciales el mismo día en horarios que no se
superponen, y el intento de superponerlas devuelve `409`.

Además:

- `GET /groups/{id}/calendar?from&to` puede devolver varias entradas con la misma `date`.
- `rest` no existe más en ningún enum ni en ninguna fila de `group_assignments`/`plan_activities`.
- `go test ./...` en verde al cierre de cada rebanada (A+B, C, D+E, F+G — ver `tasks.md`).
