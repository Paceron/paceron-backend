# Tasks

Cada tarea es una unidad atómica, verificable por separado, y un commit lógico. No avanzar a la
siguiente hasta que la anterior está completa y verificada. Fuente: las tareas de backend del plan
de implementación de `paceron-frontend`
(`docs/superpowers/plans/2026-11-21-multi-assignment-per-day.md`), que numera 2 a 19 e intercala
frontend — acá solo van los ítems de este repo, con la numeración de ese plan entre paréntesis
para trazabilidad.

**Regla de verde, distinta de la convención general del repo:** este change rompe contrato a
propósito (§5 de la spec de diseño del frontend prohíbe código muerto de compatibilidad), así que
`go test ./...` en verde **no es gate de cada tarea individual** — lo es por **rebanada**. Las
tareas 1, 2, 4 y 6 de abajo (2, 3, 9, 13 y 16 del plan original) pueden cerrar con la suite
completa en rojo, siempre que **compilen** y sus propios tests nuevos pasen. Los gates de verde
total son las tareas 3, 5, 7 y 8 de abajo (equivalentes a 4, 10, 14 y 17 del plan original —
rebanadas A+B, C, D+E y F+G respectivamente).

## 1. Migración SQL y modelos (Tarea 2 del plan)

- [x] 1.1 Escribir en `cmd/api/daos/daos_indexes_test.go` dos casos nuevos: uno que afirma que
  **no** existe un índice único sobre `group_assignments (group_id, date)`, y uno que afirma que
  existe `idx_group_assignments_group_date` conteniendo `(group_id, date)`. Actualizar el caso
  existente `idx_group_calendar_days_source_plan_id` al nombre de tabla nuevo.
- [x] 1.2 Correr `go test ./cmd/api/daos/ -run TestIndexes -v` y confirmar que falla (la tabla
  `group_assignments` no existe todavía).
- [x] 1.3 Escribir `scripts/migrate_multi_assignment.sql`, en este orden exacto (`AutoMigrate` no
  hace ninguno de estos pasos): `DELETE ... WHERE kind = 'rest'` en `group_calendar_days` y
  `plan_days`; `ALTER TABLE ... RENAME COLUMN` de `presencial_time_from`/`presencial_time_to`/
  `presencial_location` a `time_from`/`time_to`/`location` (solo renombre, el tipo sigue siendo
  `timestamptz`); `ALTER TABLE ... RENAME TO` de `group_calendar_days`→`group_assignments` y
  `plan_days`→`plan_activities`; `DROP INDEX IF EXISTS idx_group_calendar_day_group_date`;
  confirmar con `\d group_assignments` si `kind` es un enum de Postgres o un `text` con validación
  en Go antes de decidir si hace falta un `ALTER TYPE` para sacar `rest`. Los campos
  `default_time_from`/`default_time_to`/`default_location` de `plan_activities` conservan su
  nombre.
- [x] 1.4 Renombrar `cmd/api/domains/dbs/group_calendar_day.go`→`group_assignment.go` y
  `plan_day.go`→`plan_activity.go`. Sacar el `uniqueIndex` compuesto de `GroupID`/`Date`, agregar
  `index:idx_group_assignments_group_date` no único, agregar `Position int`
  (`gorm:"column:position;not null;default:1"`). Renombrar los tres campos de horario
  conservando el comentario del caveat de UTC (llamar `.UTC()` antes de leer `Hour()`/`Minute()`),
  que sigue aplicando palabra por palabra. Agregar `DayCount int`
  (`gorm:"column:day_count;not null;default:7"`) a `cmd/api/domains/dbs/training_plan.go`.
  También renombrar las referencias a la tabla/modelo viejo en los 10 DAOs no-calendario que la
  mencionan (dashboard, leaderboard, achievements, KPIs del home del entrenador, asistencia,
  comparación de actividades) — es cambio de nombre, no de lógica, pero sin él el repo no
  compila.
- [x] 1.5 Correr la migración (`psql $DATABASE_URL -f scripts/migrate_multi_assignment.sql`),
  levantar el backend para que `AutoMigrate` agregue `position`/`day_count`, y aplicar el
  backfill: `position` por `(group_id, date)` ordenando por `time_from NULLS FIRST, id`;
  `position` en `plan_activities` todo en 1; `day_count` por `max(sequence_no)` de cada plan
  (mínimo 2).
- [x] 1.6 Correr `go test ./cmd/api/daos/ -run TestIndexes -v` (debe pasar) y `go test ./... 2>&1
  | tail -30`. **Esperado: la mayoría de la suite falla** — nadie compila todavía contra los
  nombres nuevos (eso lo resuelven las tareas 2 y 3 de abajo). No intentar arreglarlo acá. El gate
  de esta tarea es que el test de índices pase y el binario compile.
- [x] 1.7 Commit: `refactor(calendar): drop one-per-day uniqueness and rename models`.

## 2. Servicio de asignaciones por id (Tarea 3 del plan)

- [x] 2.1 Renombrar `cmd/api/daos/group_calendar_day_dao.go`→`group_assignment_dao.go` (y sus
  `_test.go`). Implementar `GetByID`, `MaxPosition`, `DeleteByID`; `GetRange` suma `ORDER BY date,
  time_from NULLS FIRST, position`. **Además (ruling del controller, no estaba en el plan):**
  `UpsertMany`→`InsertMany` sin `ON CONFLICT` y `Upsert`→`UpdateByID` (por id). El conflict target
  `(group_id, date)` murió con el unique de la Tarea 1, así que todo `stamp`/`bulk` respondía
  `SQLSTATE 42P10`; los call sites pasaron a borrar-y-insertar (un solo DELETE por lote, para no
  meter un término lineal por fecha). Con el unique ya no existe colisión posible en el
  corrimiento: se fueron la pasada de estacionamiento del `UpdateDatesForShiftBatch`, el guard de
  destino ocupado del `Shift` y el mapeo de `duplicate key` a `ErrCalendarShiftCollision`. La
  semántica definitiva de `bulk`/`stamp force` sigue siendo de la tarea 8.
- [x] 2.2 En `cmd/api/services/calendar_service.go`: `CreateAssignment`, `UpdateAssignment`,
  `DeleteAssignment`, `ClearDay` (hereda el cuerpo de `DeleteDay`, que se elimina junto con
  `UpsertDay`/`upsertDayMock`). `CreateAssignment` resuelve `Position` con `MaxPosition + 1` y
  reusa `buildRow`/`instantiateSession` tal cual. `UpdateAssignment` carga la fila con `GetByID`,
  saca el `groupID` de ahí para el guard de autorización (la ruta nueva no lo lleva), y conserva
  el guard de día cerrado con la firma actual de `isCalendarDayClosed`.
- [x] 2.3 Escribir en `cmd/api/services/calendar_service_multi_test.go`:
  `TestCreateAssignment_TresEnElMismoDia`, `TestCreateAssignment_NoPisaLasExistentes`,
  `TestUpdateAssignment_SoloLaSuya`, `TestUpdateAssignment_OtroGrupo_403`,
  `TestUpdateAssignment_IDInexistente_404`, `TestDeleteAssignment_DejaLasOtras`,
  `TestClearDay_BorraTodas`, `TestGetRange_OrdenaSinHorarioPrimero`. Los tres de la ruling de
  2.1 (`TestStamp_NoTira42P10`, `TestBulk_NoTira42P10`, `TestShift_NoTira42P10`) y el del orden
  van contra la DB de test real, en `calendar_service_multi_db_test.go`: un mock de DAO no puede
  producir un error de Postgres ni probar un `ORDER BY`.
- [x] 2.4 Correr `go test ./cmd/api/services/ -v 2>&1 | tail -20`. Los tests nuevos de 2.3 deben
  pasar. Portar al nombre nuevo (mecánico, no de aserciones) los ~20 archivos
  `calendar_service_*_test.go` que llamaban a `UpsertDay`/`DeleteDay`. **Gate de esta tarea: los
  tests nuevos pasan y el paquete `services` compila** — el resto de `go test ./...` puede seguir
  en rojo hasta la Tarea 3 de abajo (ver regla de verde del encabezado).
- [x] 2.5 Commit: `feat(calendar): address assignments by id instead of by date`.

## 3. Rutas, DTOs y controller — gate de verde A+B (Tarea 4 del plan)

- [x] 3.1 En `cmd/api/domains/calendar/calendar_day_request.go`: `Date *string`
  (`json:"date"`, `"YYYY-MM-DD"`, obligatorio en el `POST`, ignorado en el `PUT`); renombrar
  `PresencialTimeFrom`/`PresencialTimeTo`/`PresencialLocation` a `TimeFrom`/`TimeTo`/`Location`
  con tags `time_from`/`time_to`/`location`. Mismo renombre en `calendar_day_response.go`, que
  además suma `Position int` (`json:"position"`).
- [x] 3.2 En `cmd/api/controllers/calendar_controller.go`: handlers `PostAssignment`,
  `PutAssignment`, `DeleteAssignment`, `ClearDay`, todos con errores vía `respondCatalogError`
  (`{"message": ...}`, nunca el `apierror.APIError` del resto del backend). En
  `cmd/api/app/url_mappings.go:168-182`: `POST /api/v1/groups/:id/calendar`,
  `PUT`/`DELETE /api/v1/groups/:id/calendar/assignments/:assignmentId`,
  `DELETE /api/v1/groups/:id/calendar/:date` (se conserva). El `PUT /groups/:id/calendar/:date`
  viejo se elimina. **Orden de registro importa**: `calendar/assignments/:assignmentId` antes de
  `calendar/:date`, si no Gin matchea `assignments` como fecha.
- [x] 3.3 Escribir en `cmd/api/controllers/calendar_controller_multi_test.go`:
  `TestPostAssignment_201`, `TestPostAssignment_SinDate_400`, `TestPutAssignment_IDNoNumerico_400`,
  `TestDeleteAssignment_204`, `TestDeleteDay_204`, `TestRutaViejaPutPorFecha_404`.
- [x] 3.4 Correr `go test ./... 2>&1 | tail -10` — **gate de verde total de la rebanada A+B**: toda
  la suite tiene que pasar, no solo los paquetes tocados. Regenerar Swagger
  (`swag init -g cmd/api/main.go -o cmd/api/docs`).
- [x] 3.5 Verificar a mano contra el backend local: tres `POST` sobre la misma fecha conviven y el
  `GET` del rango las devuelve ordenadas con `position` 1..3.
- [x] 3.6 Commit: `feat(calendar): add id-addressed assignment routes`.

## 4. Sin `rest`, `plan_activities` y `day_count` (Tarea 9 del plan)

- [x] 4.1 Sacar `rest` de `GroupAssignmentKind` y `PlanActivityKind` (`cmd/api/domains/
  constants/`) y de `validateDayFields` — la tabla de combinación de campos por `kind` pierde su
  fila `rest`. Reemplazar `calendarRequestFromPlanDay` por `calendarRequestFromPlanActivity`
  (`calendar_service.go:522`). El DAO de `plan_activities` ordena por `sequence_no, position`.
  También correr de nuevo el `DELETE ... WHERE kind = 'rest'` de la Tarea 1 como red de
  seguridad, antes de sacar el valor del enum — por si quedó alguna fila sembrada entre tareas.
- [x] 4.2 Escribir en `cmd/api/services/training_plan_service_test.go`:
  `TestValidateKind_RestRechazado`, `TestPlanActivity_DosEnElMismoSequenceNo`,
  `TestPlanActivity_SequenceNoConHuecos`, `TestDayCount_NoSeDerivaDeLasFilas` (plan con
  `day_count: 7` y actividades solo hasta `sequence_no: 5` debe leerse con `day_count: 7`, no 5 —
  es el bug que la columna existe para evitar), `TestDayCount_FueraDeRango_422`,
  `TestSequenceNoMayorQueDayCount_422`. Sumado además `TestCalendarService_Stamp_
  EmptySlotProducesNoPhantomRow` (`calendar_service_test.go`) contra Postgres real, para la
  pregunta de la fila fantasma.
- [x] 4.3 Correr `go test ./cmd/api/services/ -run "TestValidateKind_Rest|TestPlanActivity|
  TestDayCount|TestSequenceNo" -v`. Los tests nuevos deben pasar. Portar los tests que sembraban
  `kind: "rest"` a "sin fila" en este paso. **Gate: tests nuevos en verde, paquete compila** —
  `go test ./...` completo puede seguir en rojo (ver regla de verde). **Actualización al cerrar
  la tarea: el paquete completo (`go test ./...`) terminó en verde total**, no solo el gate
  mínimo — el implementador original dejó ~30 tests de `cmd/api/services`/`controllers`/
  `scripts/*` sin portar (seguían con `kind: "rest"` contra validación real) y un bug real en
  el cálculo del ancla de reloj de `full_verify.go`/`full_cleanup.go` (asumía que `dates[0]`
  era siempre `sequence_no 1`, ya no cierto sin `rest`); todo corregido antes de cerrar.
- [x] 4.4 Commit: `feat(catalog): remove rest kind and allow several activities per plan day`.

## 5. `days` anidado en el contrato de planes — gate de verde C (Tarea 10 del plan)

- [x] 5.1 En `cmd/api/domains/trainingplan/` (request y response): `day_count int`
  (`json:"day_count" binding:"required"`) y `days []PlanDaySlot`, donde `PlanDaySlot` es
  `{SequenceNo int json:"sequence_no"; Activities []PlanActivityPayload json:"activities"}`.
  `PlanActivityPayload` lleva `position`, `kind`, `other_name`, `session_id`,
  `default_presencial`, `default_time_from`, `default_time_to`, `default_location`.
- [x] 5.2 Escribir en `cmd/api/controllers/training_plan_controller_test.go`:
  `TestPostPlan_DaysAnidado_201` (body textual de D12 de `design.md`), `TestGetPlan_
  DevuelveSlotsVacios` (un día vacío devuelve `{"sequence_no": N, "activities": []}` o se omite —
  el test acepta ambas formas, pero `day_count` tiene que seguir siendo el mandado), `TestPutPlan_
  ReemplazaTodo`.
- [x] 5.3 Implementar en `cmd/api/services/training_plan_service.go` y
  `cmd/api/controllers/training_plan_controller.go`. Correr `go test ./cmd/api/controllers/ -run
  TestPostPlan -v` hasta verde.
- [x] 5.4 Verificar que el stamp sigue funcionando: `go test ./cmd/api/services/ -run TestStamp
  -v`. El stamp recorre `(sequence_no, position)` y genera N asignaciones por fecha; un
  `sequence_no` sin actividades genera cero y no cuenta como conflicto.
- [x] 5.5 Correr `go test ./... 2>&1 | tail -20` — **gate de verde total de la rebanada C**.
  Regenerar Swagger.
- [x] 5.6 Commit: `feat(catalog): nest plan activities under day slots`.

## 6. Horario y presencialidad desacoplados (Tarea 13 del plan)

- [x] 6.1 En `calendar_service.go` (`validateDayFields:452`, `buildRow:493`): aceptar
  `time_from`/`time_to` con cualquier `kind` y cualquier `is_presencial`, y aceptar
  `is_presencial` con `kind: 'other'`. Al escribir y leer `TimeFrom`/`TimeTo` sigue valiendo el
  caveat de UTC del modelo. **Verificado al cerrar Task 19 (documentación): ya shippeado en el
  commit `b9c78b6`** (`validateDayFields` valida el par completo/ninguno antes de mirar
  `is_presencial`; `buildRow` guarda el horario si vino, sin gatear por `is_presencial`) — el
  checkbox había quedado sin tildar al cerrar esa tarea, confirmado con `git show b9c78b6 --
  cmd/api/services/calendar_service.go`.
- [x] 6.2 Escribir en `calendar_service_multi_test.go`: `TestHorario_AsincronaConVentana_OK`,
  `TestHorario_OtraActividadPresencial_OK`, **`TestHorario_SoloDesde_422`** y
  **`TestHorario_SoloHasta_422`** (Review Focus 3 del plan), `TestHorario_HastaIgualADesde_422`,
  `TestHorario_PresencialSinHorario_422`, `TestHorario_PresencialSinUbicacion_422`,
  `TestHorario_AsincronaSinVentana_OK`. **Verificado al cerrar Task 19: los tests viven en
  `cmd/api/services/calendar_service_multi_test.go` dentro del mismo commit `b9c78b6`** (149
  líneas agregadas a ese archivo en ese commit).
- [x] 6.3 Correr `go test ./cmd/api/services/ -run TestHorario -v`. **Gate: estos tests en verde,
  paquete compila** — `go test ./...` completo puede seguir en rojo hasta la Tarea 7 de abajo.
  **No re-corrido en Task 19** (regla de seguridad: sin DB local, ver report de esa tarea) — el
  gate de verde total de la rebanada F+G (8.8) ya corrió toda la suite en verde después de este
  commit, lo que implica transitivamente que este test pasaba.
- [x] 6.4 Commit: `feat(calendar): decouple time window from presencial flag` — `b9c78b6`.

## 7. Colisión presencial intra-grupo — gate de verde D+E (Tarea 14 del plan)

- [x] 7.1 En `calendar_service.go` (`findPresencialCollisions:181`,
  `detectPresencialCollisions:315`): sumar las colisiones del **mismo** grupo y mismo día al
  resultado, excluyendo la propia fila por `id`. Reusar `presencialRangesOverlap` y
  `classifyPresencialConflicts` tal cual — no duplicar el predicado. El `409` sale con
  `newCalendarPresencialCollisionError(conflicts)`, que ya mapea al shape `{message, conflicts}`
  por `respondCatalogError`. **Verificado al cerrar Task 19: shippeado en el commit `705e54a`**
  (`git show 705e54a -- cmd/api/services/calendar_service.go` — `findPresencialCollisions` pasa a
  excluir por `excludeGroupID: nil` en vez de acotar al grupo propio, y los call sites de
  escritura individual pasan su propio `id` a excluir).
- [x] 7.2 Escribir en `cmd/api/services/calendar_service_intragroup_test.go`:
  `TestIntraGrupo_Solapan_409`, `TestIntraGrupo_BordesSeTocan_OK`, **`TestIntraGrupo_
  Contenida_409`** (08:00–12:00 y 09:00–10:00, Review Focus 2 del plan), **`TestIntraGrupo_
  PutDeSiMisma_OK`** (editar la ubicación de una presencial sin tocar el horario no debe devolver
  `409` — Review Focus 1, el más caro: si falla, toda edición de una presencial queda
  bloqueada), `TestIntraGrupo_UnaAsincrona_OK`, `TestIntraGrupo_Cancelada_OK`,
  `TestIntraGrupo_OtraActividadPresencial_409` (el chequeo mira `is_presencial`, no `kind`),
  `TestIntraGrupo_Bulk_TodoONada`. **Verificado al cerrar Task 19: el archivo
  `calendar_service_intragroup_test.go` (288 líneas) se crea en ese mismo commit `705e54a`.**
- [x] 7.3 Correr `go test ./cmd/api/services/ -run TestIntraGrupo -v` hasta verde. **No
  re-corrido en Task 19** (sin DB local, por seguridad) — mismo razonamiento transitivo que 6.3:
  el gate de verde total de 8.8 corre después y pasa.
- [x] 7.4 Correr `go test ./... 2>&1 | tail -10` — **gate de verde total de la rebanada D+E**
  (D13 de arriba también entra en este gate, por eso el chunk 6 podía quedar en rojo). **Mismo
  criterio que 7.3** — no re-corrido en Task 19, cubierto transitivamente por 8.8.
- [x] 7.5 Commit: `feat(calendar): reject overlapping presencial assignments in a group` —
  `705e54a`.

## 8. `presencial_collision` del corredor, orden de banners, `bulk`/`stamp` — gate de verde F+G (Tareas 16 y 17 del plan)

- [x] 8.1 En `calendar_service.go` (`MemberCalendar`, línea real `:2522` tras los commits previos
  — la `:2194` del plan quedó desactualizada): poblar `AggregateCalendarDayResponse.
  PresencialCollision` también ahí. **Corrección sobre el plan**: no se reusa
  `detectPresencialCollisions` (ese es el guard de ESCRITURA — abre transacción y dispara
  queries). Se replica el patrón en memoria de `AdministeredCalendar`, extraído a dos helpers
  compartidos (`groupPresencialByDate`, `collisionsByDayID`) para no duplicar la lógica entre los
  dos call sites — cero queries extra, mismas 3 queries que ya hacía `MemberCalendar`
  (confirmado por `TestCalendarService_MemberCalendar_GroupTeamSingleQuery`, que sigue en verde).
  De paso se corrigió un bug de regresión en el filtro de candidatos de `AdministeredCalendar`
  (miraba `kind == training` en vez de `is_presencial`, contradiciendo §7.2 de la spec) — ver
  `TestCalendarService_AdministeredCalendar_OtherKindIsCandidate`.
- [x] 8.2 En `NextSession`/`FindNextForGroupsByKinds` (línea real `:320` del DAO) y
  `NextPresencialSession`/`FindNextPresencialForGroups` (línea real `:342` del DAO): ordenar por
  `date, time_from NULLS FIRST, position, id`. El `ORDER BY` va en el DAO
  (`group_assignment_dao.go`), no ordenando en memoria después del fetch.
- [x] 8.3 Escrito en `cmd/api/services/calendar_service_member_collision_test.go`:
  `TestMemberCalendar_ColisionCrossTeam` (`type: "cross_team"`), `TestMemberCalendar_
  SinColision_Ausente`, `TestMemberCalendar_NoBloquea` (responde `200`, nunca `409` — es aviso de
  lectura, no guard de escritura), `TestMemberCalendar_MismoGrupo_NoCuenta` (la Tarea 7 ya lo
  impide al escribir, así que no se reporta), `TestNextSession_SinHorarioPrimero`,
  `TestNextPresencialSession_PrimeraDelDia`. Sumado además `TestMemberCalendar_OtherEsCandidato`
  y, en `calendar_service_administered_test.go`,
  `TestCalendarService_AdministeredCalendar_OtherKindIsCandidate` (regresión del bug de 8.1).
- [x] 8.4 En `calendar_service.go` (línea real `Stamp:1621`/`Bulk:1845` tras los commits
  previos — la `Bulk:1526`/`Stamp:1312` del plan quedó desactualizada; `detectPresencialCollisions`
  en `:439`, `findPresencialCollisions` en `:198`): `Bulk` agrega una asignación por fecha sin
  borrar nada — un `training` sin `session_id` ya NO hereda la instancia de una fila existente
  (la candidata es siempre nueva, la existente queda en pie; copiar la instancia dejaría dos filas
  compartiendo un `session_instance_id`), así que entra siempre a la lista de 422, tenga o no
  contenido previo esa fecha. `kind: cancelled` en `bulk` se rechaza siempre (cancelar es por id,
  no por lote). `Stamp` con `force: true` sigue vaciando el día y escribiendo el del plan; un
  `sequence_no` sin actividades no genera filas, no cuenta como conflicto y no vacía ese día (esto
  ya valía por construcción desde la Tarea 5, confirmado con test, no tocado). **Corrección sobre
  el plan:** el guard de colisión presencial de `Stamp` ahora SÍ usa `excludeDayIDs` cuando
  `force: true` (los ids de las filas que el propio `force` está por borrar) — sin esto,
  re-estampar el mismo plan sobre las mismas fechas con `force` chocaba contra exactamente lo que
  `force` autoriza a sobreescribir. `Bulk` mantiene `excludeDayIDs: nil`, pero por una razón
  distinta de la que tenía antes (aditivo: una fila existente que se superpone es colisión
  intra-grupo genuina, no hay fila propia que auto-excluir porque la candidata siempre es nueva).
  `conflicts`/`closed` de `Stamp` se dedupean por fecha (antes repetían la misma fecha N veces
  cuando un `sequence_no` tenía N actividades).
- [x] 8.5 Escrito en `cmd/api/services/calendar_service_bulk_additive_test.go`:
  `TestBulk_Agrega_NoPisa`, `TestBulk_NoVaciaNada`, `TestStampForce_VaciaYReemplaza`,
  `TestStampSinForce_Conflicto_409`, `TestStamp_SequenceNoVacio_NoLimpia`, `TestStamp_
  SequenceNoVacio_NoEsConflicto`. **Sumado sobre el plan:** `TestStampForce_
  NoColisionaConLoQueReemplaza` (séptimo test, mandado por el controller) — re-estampar el mismo
  plan presencial sobre las mismas fechas con `force` no debe 409 contra lo que reemplaza. El
  cambio de semántica de `bulk` también rompió 8 tests preexistentes que codificaban el reemplazo
  viejo (`TestCalendarService_Bulk_FechasDuplicadasEscribenUna`, `TestReferencia_
  BulkSinSessionIDConservaPorFecha`→reescrito como `...VaSiempreA422_YaNoHeredaInstancia`,
  `TestReferencia_BulkFechaSinInstanciaRechazaLote`→reescrito como `...RechazaLoteCompleto`, y
  otros 5) — se corrigieron para afirmar la semántica nueva, no se borraron.
- [x] 8.6 `cmd/api/scripts/seed_dashboard.go`/`seed_runner1.go`/`delete_training_data.go` como
  archivos sueltos ya no existen — son paquetes (`cmd/api/scripts/seed_dashboard/`,
  `seed_runner1/`, `delete_training_data/`) desde la Tarea 1, y el renombre de tabla ya estaba
  hecho (`go build`/`go vet` ya estaban limpios antes de esta tarea). Lo que quedaba —generar un
  día con 3 asignaciones y uno con una cancelada, visible en el demo— se hizo en los dos: en
  `seed_dashboard` (`full_calendar.go#ensureFullMultiAssignmentDay`, vía `Bulk` aditivo real sobre
  la fecha que `full_21_days` ya dejaba con 1 training, backfillenado `source_plan_id` para no
  romper la idempotencia de `stampFullPlan`; el día cancelado ya existía de antes,
  `cancelFullFutureTraining`) y en `seed_runner1` (`apply.go#ensureMultiAssignmentAndCancelledDays`,
  escritura directa vía GORM —mismo patrón que `ensureCalendarDay`— sobre 2 fechas FUERA de la
  ventana de 30 días del fixture, porque `ensureCalendarDay`/`inspectPrimaryCalendar` siguen
  asumiendo una sola fila por fecha DENTRO de esa ventana y relajar esa asunción ahí era un cambio
  más grande, sin cobertura de test previa). `seed_runner1` no tenía ningún test de integración
  contra DB real para su pipeline de aplicación (`applyFixtures`); se agregó
  `apply_multiassignment_test.go` con 2 tests nuevos contra la DB de test real, primeros de ese
  tipo en el paquete.
- [x] 8.7 **Corrección sobre el plan:** `make demo-reset` está prohibido para este agente (escribe
  sobre la base local real del usuario) — la verificación del día de 3 asignaciones y el cancelado
  se hizo con tests contra la DB de test sancionada (puerto 5433), no contra el demo real:
  `TestFullSeederSeedCatalogCalendar_SeedsCalendarAndAPIContracts` (seed_dashboard, asserts
  explícitos sobre el día hoy-2 con 3 asignaciones) y `TestEnsureMultiAssignmentAndCancelledDays_*`
  (seed_runner1). `go test ./cmd/api/services/ -run "TestMemberCalendar|TestNextSession|
  TestNextPresencial|TestBulk_|TestStamp" -v` → verde.
- [x] 8.8 `go test ./... 2>&1 | tail -10` → verde, 29 paquetes con test, 0 fallos — **gate de verde
  total de la rebanada F+G**, la última del backend.
- [x] 8.9 Commits: `feat(calendar): flag member collisions and order banners by time` (Tarea 16,
  ya mergeado antes de esta tarea) y `feat(calendar): make bulk additive and clarify stamp force`
  (esta tarea) + un commit aparte para el trabajo de seed scripts (8.6), como en el plan original.

## 9. Documentación de cierre (parte de backend de la Tarea 19 del plan)

- [x] 9.1 Enmendar `docs/CATALOGO_Y_CALENDARIO.md`: §3.3 (`plan_days`→`plan_activities`,
  `sequence_no` sin unicidad, `position`), §3.4 (`group_calendar_days`→`group_assignments`, sin
  `UNIQUE(group_id, date)`, sin `idx_group_calendar_day_group_date`, con `position`, horario
  renombrado), §4 (tabla de enums — la referencia a "§3.6" de este tasks.md apuntaba a un número
  de sección que no existe en el doc; el enum está en §4 "Constants/enums", los dos sin `rest`),
  §6.4 (la fila `rest` se va), §6.5 (rutas por id de asignación), §7 y §8 (stamp e instanciación
  con N por fecha). Hecho — ver commit de esta tarea.
- [x] 9.2 Confirmado en `AGENTS.md` que la excepción de herramienta (§0 del header de ese archivo,
  ya aplicada desde 2026-11-21) sigue vigente, sin cambios. Agregado el quirk operativo que salió
  de la migración: `AutoMigrate` no renombra columnas/tablas (ni toca constraints/enums), y `kind`
  es `text` en Postgres, no un enum nativo — confirmado leyendo `scripts/migrate_multi_
  assignment.sql` (comentario de verificación contra `\d group_calendar_days`), así que no hizo
  falta ningún `ALTER TYPE` para sacar `rest`. Espejado también en `CLAUDE.md` (mismo contenido de
  fondo que `AGENTS.md`, por convención del header de ese archivo).
- [x] 9.3 El frontend no tiene canal de aviso directo desde este repo (ver Ruling E19.3 de Task 19
  del lado frontend) — se satisface en escritura: el cierre del Gap 45 en
  `docs/BACKEND_API_GAPS.md` (repo `paceron-frontend`) nombra, item por item (45.A–45.G), el/los
  commits de este repo que lo cierran, para que se pueda verificar sin releer esta spec completa.
  Mismo criterio de `AGENTS.md` §8 ("si algo del rework afecta al frontend, avisar
  explícitamente") — la rebanada F+G (8.8) ya corrió `go test ./...` en verde total, 29 paquetes,
  0 fallos, así que el contrato nuevo documentado en esta tarea está disponible y probado.
