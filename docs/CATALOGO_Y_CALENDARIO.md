# Catálogo de entrenamiento y calendario de grupos

Documento de referencia completo del dominio **catálogo** (`Exercise`, `Session`, `TrainingPlan`) y **calendario** (`GroupAssignment`, hasta 2026-11-24 `GroupCalendarDay`). Cubre modelo de datos, reglas de validación, guards de autorización, endpoints y el mecanismo de instanciación al asignar contenido. Fuente de verdad: el código en `cmd/api/domains/dbs`, `cmd/api/services`, `cmd/api/controllers` — este doc lo resume y explica, no lo reemplaza.

Origen de las specs: `openspec/changes/catalogo-planes-entrenamiento/`, `openspec/changes/calendario-asignacion-grupos/`, (mecanismo vigente de instanciación) `openspec/changes/asignacion-por-instanciacion/`, (colisión presencial + banners + calendario agregado) `openspec/changes/colisiones-presenciales-y-calendario-agregado/` y (N asignaciones por día, sin `rest`, horario desacoplado, colisión intra-grupo) `openspec/changes/asignaciones-multiples-por-dia/` (`design.md`/`specs/*/spec.md` tienen el detalle de decisión con Given/When/Then; acá va la síntesis operativa).

## 1. Relación entre entidades

```
Exercise (catálogo, reusable) ──┐
                                 ├─< SessionExercise >── Session (catálogo, reusable)
                                 │        (rol: warmup/main/cooldown)
                                 │
Session ──< PlanActivity >── TrainingPlan (template reusable, días 1..day_count,
              (N por sequence_no,          day_count autoritativo del cliente)
               no único)
                                  │
                                  │  POST /groups/{id}/calendar/stamp
                                  │  (o POST/PUT por id de asignación)
                                  ▼
                         GroupAssignment ──> SessionInstance ──< SessionExerciseInstance >── ExerciseInstance
                         (calendario REAL de un grupo,      (copias congeladas, inmutables,
                          N filas por (group_id, date),      separadas del catálogo:
                          cada una direccionada por su id)   `session_instances`/
                                                             `session_exercise_instances`/
                                                             `exercise_instances`)
```

Puntos clave de esta jerarquía:

- **`Exercise` y `Session` son catálogo reusable de un entrenador (`owner_id`)**, no atado a ningún plan ni calendario. Un mismo `Exercise` puede estar en N `Session`; una misma `Session` puede estar en N `PlanActivity` de N planes distintos, y estampada en N asignaciones de calendario de N grupos distintos.
- **`TrainingPlan` es un template** — sus `PlanActivity` dicen "día 3 = training con `Session` X, presencial a las 18:00" pero no tiene fecha real; un `sequence_no` puede tener varias actividades o ninguna. Estampar (`stamp`) es lo que traduce ese template a fechas concretas en `GroupAssignment`.
- **`GroupAssignment` es la única entidad con fecha real.** Es dispersa: si no hay fila para `(group_id, date)`, ese día está vacío (descanso, sin fila `rest`). Puede haber **N** filas para la misma `(group_id, date)` — ya no hay `UNIQUE` sobre ese par. Copia físicamente `kind`, `is_presencial`, `time_from`, `time_to`, `location` al momento del stamp (ver §8); el contenido de entrenamiento no lo referencia **ni lo copia en columnas propias** — apunta a `session_instance_id`, una copia congelada creada en el momento de la asignación (ver §8).

## 2. Dónde "viven" los ejercicios de una sesión (aclaración habitual)

Pregunta recurrente: *cuando guardo una sesión, ¿los ejercicios quedan embebidos ahí o siguen viviendo en el catálogo?*

- `Session` **no tiene un array embebido de ejercicios.** Es una tabla propia (`sessions`) sin columna de ejercicios.
- La relación vive en una tabla intermedia dedicada: **`session_exercises`** (`SessionExercise`), con `session_id`, `exercise_id`, `role`, `repeat_count`, `rest_minutes`. Es decir, cada combinación "este ejercicio va en esta sesión con este rol" es una fila propia — el `Exercise` original en `exercises` no se copia ni se mueve, solo se referencia por `exercise_id`.
- El **`PUT /sessions/{id}` reemplaza el set de `SessionExercise` completo**, no hace un patch fila por fila: borra todas las filas de esa sesión y crea exactamente las del array recibido, en el orden dado (`SessionExerciseDao.ReplaceForSession`, transaccional). Si mandás una lista distinta, las filas viejas desaparecen y aparecen las nuevas — pero el `Exercise` catalogado (`exercises`) nunca se toca por este PUT.
- El borrado de un `Exercise` es **lógico** (`deleted_at`), justamente para que una `Session` que ya lo referencia (vía `SessionExercise.exercise_id`) siga resolviendo el detalle completo en `GET /sessions/{id}` aunque ese ejercicio ya no aparezca en `GET /exercises?owner_id=...` (dejó de listarse para catálogo nuevo, pero no rompe lo ya armado).
- Un `Exercise` **no exige combinación de campos por `kind`** (`kind`, `intensity`, `muscle_group`, `minutes`, `distance_m`, `speed_kph` son todos independientes entre sí, todos opcionales salvo `kind`) — sí se valida que cada valor (si viene) pertenezca a su enum.
- Al **clonar una sesión** (`POST /sessions/{id}/clone`) se hace copia profunda de sus `SessionExercise` (mismos `exercise_id`, mismo `role`/`repeat_count`/`rest_minutes`) apuntando al `Session` nuevo — los `Exercise` referenciados siguen siendo los mismos, no se clonan.

En síntesis: **el ejercicio vive una sola vez en `exercises`; cada sesión que lo usa agrega una fila en `session_exercises` que apunta a él por ID.** Editar la sesión nunca edita el ejercicio catalogado, y borrar/editar el ejercicio catalogado no rompe sesiones que ya lo referencian (salvo que sea un borrado físico, que no existe para `Exercise`).

**Editar un `Exercise` que ya está asignado a un día de calendario no pisa el historial** — bajo el modelo de instanciación (§8), un día asignado usa copias congeladas (`ExerciseInstance`), nunca referencias vivas al catálogo. Editar o borrar el `Exercise` original no cambia nada de lo ya asignado. (Antes de la instanciación, esto era un gap real: editar el ejercicio pegaba en vivo incluso sobre días ya pasados.)

## 3. Modelo de datos

### 3.1 `exercises` (`Exercise`)

| Columna | Tipo | Notas |
|---|---|---|
| `id` | PK | |
| `owner_id` | not null | entrenador dueño |
| `name` | not null | |
| `description` | nullable | |
| `kind` | not null | enum `ExerciseKind` |
| `intensity` | nullable | enum `ExerciseIntensity` |
| `minutes` | nullable | int |
| `distance_m` | nullable | int |
| `speed_kph` | nullable | `numeric(4,1)` |
| `muscle_group` | nullable | enum `MuscleGroup` |
| `video_url` | nullable | sin endpoint de escritura propio hoy (queda para foto/video futuro) |
| `deleted_at` | nullable | **soft delete** |
| `created_at`/`updated_at` | | |

Sin reglas cruzadas entre campos — cualquier combinación de opcionales es válida mientras cada uno (si viene) sea un valor válido de su enum.

### 3.2 `sessions` (`Session`) + `session_exercises` (`SessionExercise`)

`sessions`: `id`, `owner_id`, `name`, `description`, `deleted_at` (**soft delete**), timestamps. Sin columna de ejercicios (ver §2).

`session_exercises`: `id`, `session_id` (not null), `exercise_id` (not null), `role` (enum `SessionExerciseRole`: `warmup`/`main`/`cooldown`), `repeat_count` (default 1), `rest_minutes` (default 0). Sin columna de orden explícito — el `id` autoincremental desempata el orden de inserción, que es el orden recibido en el request.

### 3.3 `training_plans` (`TrainingPlan`) + `plan_activities` (`PlanActivity`, hasta 2026-11-24 `plan_days`/`PlanDay`)

`training_plans`: `id`, `owner_id`, `name`, `description`, `day_count` (`bigint` — Go `int`, ver nota de tipo abajo; rango válido 2..31), timestamps. **Sin `deleted_at` — borrado físico** (única entidad del dominio catálogo con delete físico; decisión explícita, ver D1 en `catalogo-planes-entrenamiento/design.md`). `day_count` es **autoritativo, mandado por el cliente, nunca derivado de las filas** (change `asignaciones-multiples-por-dia`, D del §7.5 de su design): con `sequence_no` ya no único, un plan de 7 días con el día 7 vacío no tiene fila `sequence_no=7` y se "acortaría" solo a 6 si se derivara.

`plan_activities`: `id` (propio — hasta el rename, la fila se direccionaba por `(plan_id, sequence_no)`), `plan_id`, `sequence_no` (1..`day_count`, **ya no único por plan: puede repetirse y tener huecos**), `position` (`bigint`, orden dentro del slot), `kind` (enum `PlanActivityKind`: `other`/`training` — **sin `rest`**), `other_name`, `session_id`, `default_presencial` (bool, default false), `default_time_from`/`default_time_to` (`timestamptz`, nullable — ver nota de tipo en §3.4, mismas reglas que §6.4: válidos para cualquier `kind`/`default_presencial`), `default_location` (`jsonb`, nullable — shape `Location{lat,lng,label?}`). `UNIQUE(plan_id, sequence_no, position)`.

`default_*` son **informativos para el momento del stamp** — no afectan nada del template en sí, solo se copian a `GroupAssignment` cuando se estampa (§7). Un `sequence_no` sin ninguna fila es un día de descanso del plan — "descanso" no tiene representación server-side, es la ausencia (§3.4, §7.3 de la spec de diseño).

### 3.4 `group_assignments` (`GroupAssignment`, hasta 2026-11-24 `group_calendar_days`/`GroupCalendarDay`)

Tabla dispersa: N filas por `(group_id, date)` **con contenido**, cada una direccionada por su propio `id`. **Sin `UNIQUE(group_id, date)`** (eliminado, change `asignaciones-multiples-por-dia`) — el índice que existía con ese nombre (`idx_group_calendar_day_group_date`) se reemplazó por `idx_group_assignments_group_date`, **no único**, sobre `(group_id, date)`.

| Columna | Notas |
|---|---|
| `group_id`, `date` | ya no únicos juntos — puede haber N filas con la misma `date` |
| `kind` | enum `GroupAssignmentKind`: `other`/`training`/`cancelled` — **sin `rest`** (3 valores, antes 4) |
| `other_name`, `session_instance_id`, `cancelled_reason` | según `kind`. `session_instance_id` apunta a `session_instances` (copia congelada, nunca al catálogo) — ver §8. El `training` sigue llegando con `session_id` de catálogo en el **request**, pero el service lo instancia y guarda el ID de la instancia, no el del catálogo |
| `is_presencial`, `time_from`, `time_to`, `location` | **renombre sin prefijo `presencial_`** (antes `presencial_time_from`/`presencial_time_to`/`presencial_location`) — ya **no gateados por `kind='training'` ni dependientes de `is_presencial` para existir**: válidos para cualquier `kind` (incluido `other`) y, si `is_presencial=false`, opcionales (ambos o ninguno, `time_to > time_from` estricto); si `is_presencial=true`, los tres siguen obligatorios, igual que antes. `location` mismo shape que `default_location` de `PlanActivity` |
| `position` | `bigint`, orden entre las asignaciones **sin horario** del mismo día; `max(position)+1` al crear, sin endpoint de reordenamiento |
| `source_plan_id` | nullable — de qué plan vino este día si fue estampado; se limpia a `null` (no se borra la fila) si el plan origen se borra |
| `presencial_opened_at`/`presencial_closed_at` | **conservan el prefijo** — apertura/cierre de una sesión presencial en vivo (§8.11, Gap 26), sin cambios de semántica |
| `created_at`/`updated_at` | |

Sin `deleted_at` — el `DELETE /groups/{id}/calendar/{date}` sigue vaciando el día entero (borra todas las filas de esa fecha físicamente); borrar **una** asignación puntual es `DELETE /groups/{id}/calendar/assignments/{id}` (§6.5).

**Nota sobre el tipo de `time_from`/`time_to` — el renombre es solo de nombre, nunca de tipo.** No son columnas `time` de Postgres: son `timestamptz`, igual que antes del renombre (`presencial_time_from`/`_to` ya eran `timestamptz`, con fecha centinela `0000-01-01`, nunca `time`). Ver la nota de UTC de §9.

**Orden dentro del día:** las asignaciones con horario se ordenan por `time_from` (NULLS FIRST para las sin horario, que van siempre antes); a horario igual, por `position`.

## 4. Constants / enums

| Enum | Valores | Uso |
|---|---|---|
| `ExerciseKind` | `walking`, `jogging`, `elongation`, `cruising`, `running` | `Exercise.kind` |
| `ExerciseIntensity` | `light`, `moderate`, `vigorous` | `Exercise.intensity` |
| `MuscleGroup` | `cuadriceps`, `isquiotibiales`, `gemelos`, `gluteos`, `aductores`, `psoas`, `lumbares`, `core` | `Exercise.muscle_group` |
| `SessionExerciseRole` | `warmup`, `main`, `cooldown` | `SessionExercise.role` |
| `PlanActivityKind` | `other`, `training` | `PlanActivity.kind` (hasta 2026-11-24, `PlanDayKind`: `rest`/`other`/`training` — `rest` eliminado, change `asignaciones-multiples-por-dia`) |
| `GroupAssignmentKind` | `other`, `training`, `cancelled` | `GroupAssignment.kind` (superset de `PlanActivityKind` + `cancelled`; hasta 2026-11-24, `GroupCalendarDayKind`: `rest`/`other`/`training`/`cancelled` — `rest` eliminado, mismo change) |

**`rest` eliminado de los dos enums y de la base (change `asignaciones-multiples-por-dia`, 2026-11-24).** Un slot/día sin filas **es** descanso — no hay fila marcadora. La migración (`scripts/migrate_multi_assignment.sql`) corrió `DELETE ... WHERE kind = 'rest'` sobre las dos tablas antes de sacar el valor del enum de Go. La columna `kind` es `text` en Postgres, **no un tipo enum nativo** (confirmado con `\d group_assignments` contra una base real) — el enum vive solo en Go (`cmd/api/domains/constants/`) y se valida en el service, así que no hizo falta ningún `ALTER TYPE`; el `DELETE` del paso 1 de la migración alcanzó por sí solo.

## 5. Guards de autorización

Todas las rutas de este dominio están detrás de `AuthMiddleware()` (JWT). Sobre eso, cada service aplica su propio check ABAC (no hay middleware de autorización genérico — decisión ya tomada para todo el backend, ver memoria de sesiones previas):

| Entidad / acción | Guard |
|---|---|
| `Exercise`/`Session`/`TrainingPlan` — Create | `req.owner_id == callerID` (el JWT no puede crear a nombre de otro) → si no, `403 no autorizado` |
| `Exercise`/`Session`/`TrainingPlan` — Update/Delete/Clone | `existing.OwnerID == callerID` → si no, `403` |
| `Exercise`/`Session`/`TrainingPlan` — Get/List | **sin guard de ownership** — cualquier usuario autenticado puede leer por ID o listar por `owner_id` arbitrario. No hay noción de "catálogo privado" hoy. |
| Calendario — lectura (`GetRange`) | `isGroupOwnerOrMember`: dueño del equipo del grupo (`Team.owner_id == callerID`) **o** miembro activo del grupo (`GroupUser` existe) |
| Calendario — escritura (`PutDay`, `DeleteDay`, `Stamp`, `Bulk`, `BulkClear`, `Shift`) | `isGroupOwner`: solo el entrenador dueño del equipo del grupo (`Team.owner_id == callerID`) — un miembro/runner no puede escribir calendario |
| `Stamp` — plan usado | además de ser dueño del grupo, `plan.OwnerID == callerID` (`403 el plan no pertenece al entrenador dueño del grupo` si no) |
| `NextSession`/`CalendarSummary`/`NextPresencialSession`/`MemberCalendar`/`AdministeredCalendar` (`/users/{id}/...`) | `userID == callerID` estricto — nadie puede consultar los datos de otro usuario, ni el propio entrenador (`403 no podés consultar los datos de otro usuario`) |

## 6. Endpoints

Convención de error de todo este dominio: **`{"message": "..."}`** vía `respondCatalogError` — deliberadamente distinto del `apierror.APIError` SCREAMING_SNAKE del resto del backend (pedido explícito del frontend en la spec original).

### 6.1 Catálogo de ejercicios

| Método | Ruta | Body | Éxito | Errores |
|---|---|---|---|---|
| POST | `/api/v1/exercises` | `ExerciseRequest` | `201` | `400` payload, `403` |
| GET | `/api/v1/exercises?owner_id=` | — | `200` array | `400` |
| GET | `/api/v1/exercises/{id}` | — | `200` | `404` |
| PUT | `/api/v1/exercises/{id}` | `ExerciseRequest` (reemplazo total) | `200` | `400`, `403`, `404` |
| DELETE | `/api/v1/exercises/{id}` | — | `204` (soft delete) | `403`, `404` |
| POST | `/api/v1/exercises/{id}/clone` | — | `201` | `403`, `404` |

`ExerciseRequest`: `owner_id*`, `name*`, `description`, `kind*`, `intensity`, `minutes`, `distance_m`, `speed_kph`, `muscle_group` (`*` = requerido).

### 6.2 Catálogo de sesiones

| Método | Ruta | Body | Éxito | Errores |
|---|---|---|---|---|
| POST | `/api/v1/sessions` | `SessionRequest` | `201` | `400`, `403`, `422` |
| GET | `/api/v1/sessions?owner_id=` | — | `200` array | `400` |
| GET | `/api/v1/sessions/{id}` | — | `200` | `404` |
| PUT | `/api/v1/sessions/{id}` | `SessionRequest` (reemplaza `exercises` entero) | `200` | `400`, `403`, `404`, `422` |
| DELETE | `/api/v1/sessions/{id}` | — | `204` (soft delete) | `403`, `404` |
| POST | `/api/v1/sessions/{id}/clone` | — | `201` | `403`, `404` |

`SessionRequest`: `owner_id*`, `name*`, `description`, `exercises*` (array de `{exercise_id*, role*, repeat_count?, rest_minutes?}`, mínimo 1 de cada rol). Sin campos extra: el PUT reemplaza `exercises` entero y nunca deja tocar asignaciones de calendario — esas usan copias congeladas (ver §8).

Errores `422` propios: rol faltante (`la sesión debe tener al menos un ejercicio de cada rol`), `role` inválido, `exercise_id` inexistente/borrado.

### 6.3 Catálogo de planes de entrenamiento

| Método | Ruta | Body | Éxito | Errores |
|---|---|---|---|---|
| POST | `/api/v1/training-plans` | `TrainingPlanRequest` | `201` | `400`, `403`, `422` |
| GET | `/api/v1/training-plans?owner_id=` | — | `200` array | `400` |
| GET | `/api/v1/training-plans/{id}` | — | `200` | `404` |
| PUT | `/api/v1/training-plans/{id}` | `TrainingPlanUpdateRequest` (parcial; `days` si viene reemplaza el set entero) | `200` | `400`, `403`, `404`, `422` |
| DELETE | `/api/v1/training-plans/{id}` | — | `204` (**físico**) | `403`, `404` |
| POST | `/api/v1/training-plans/{id}/clone` | — | `201` | `403`, `404` |

`TrainingPlanRequest`/`TrainingPlanResponse`: `owner_id*`, `name*`, `description`, `day_count*` (2..31, autoritativo — ver §3.3) y `days*`, **anidado desde 2026-11-24** (change `asignaciones-multiples-por-dia`): array de `PlanDaySlot{sequence_no*, activities: []PlanActivityPayload}`. Un `sequence_no` puede omitirse del array o venir con `activities: []` — son equivalentes, los dos significan "este día no tiene actividades" (no hay representación de `rest`). Cada `PlanActivityPayload`: `position*`, `kind*`, `other_name`, `session_id`, `default_presencial`, `default_time_from`/`default_time_to` (`"HH:MM"`, válidos para cualquier `kind`/`default_presencial`, los dos juntos o ninguno, `to > from`), `default_location` (`{lat,lng,label?}`). El `PUT` sigue siendo reemplazo completo del set de actividades del plan — no hay endpoint por actividad.

Errores `422` propios: `day_count` fuera de 2..31, algún `sequence_no` fuera de `1..day_count`, `kind` inválido, combinación de campos inválida para el `kind` (ver §6.4), `session_id` inexistente, `default_time_from`/`default_time_to` con formato inválido, uno solo de los dos presente, o `default_time_to` no posterior a `default_time_from`.

### 6.4 Combinación de campos por `kind` (`PlanActivity` y `GroupAssignment`)

| `kind` | Requiere | Prohíbe |
|---|---|---|
| `training` | `session_id` | `other_name` |
| `other` | `other_name` | `session_id` |
| `cancelled` (solo `GroupAssignment`) | `cancelled_reason` | — |

**Sin fila `rest`** (eliminada del enum y de la base, change `asignaciones-multiples-por-dia` — ver §4): un `sequence_no`/fecha sin ninguna actividad/asignación es descanso por ausencia, no por una fila con ese `kind`.

Además, en cualquier `kind` (**`is_presencial`/`default_presencial` ya no gateado por `kind='training'`** — también válido para `other`, change `asignaciones-multiples-por-dia`): si `is_presencial`/`default_presencial = true` → `time_from`/`time_to` (o `default_time_from`/`default_time_to`) y `location`/`default_location` son obligatorios, con `time_to > time_from` estricto (si no, `422`); si es `false`, `time_from`/`time_to` pasan a ser **opcionales** (los dos juntos o ninguno — uno solo es `422`) y `location`/`default_location` se limpia a `null`.

`cancelled` solo se puede aplicar sobre una asignación que **actualmente** está en `training` (`ErrCalendarInvalidCancelTransition` si no) — es una transición, no un estado inicial.

### 6.5 Calendario de grupo

**Direccionamiento por id de asignación, no por fecha (change `asignaciones-multiples-por-dia`, 2026-11-22/25 — commits `8942638`, `c57cced`, `b09bb8e`).** Con N asignaciones por `(group_id, date)`, la fecha dejó de identificar una fila. El viejo `PUT /groups/{id}/calendar/{date}` (upsert por fecha) **se eliminó sin convivencia**; crear es `POST` con `date` en el body, editar/borrar una asignación puntual es por `{assignmentId}`. `DELETE /groups/{id}/calendar/{date}` se conserva tal cual, vaciando el día completo.

| Método | Ruta | Body | Éxito | Errores |
|---|---|---|---|---|
| GET | `/api/v1/groups/{id}/calendar?from=&to=` | — | `200` array — **puede devolver varias entradas con la misma `date`** | `400`, `403` |
| POST | `/api/v1/groups/{id}/calendar` | `CalendarDayRequest` con `date*` | `201` `CalendarDayResponse` + `same_team_warnings` opcional | `400`, `403`, `409` (colisión presencial), `422` (incl. día cerrado) |
| PUT | `/api/v1/groups/{id}/calendar/assignments/{assignmentId}` | `CalendarDayRequest` sin `date` (no se puede mover de fecha — borrar y crear) | `200` `CalendarDayResponse` + `same_team_warnings` opcional | `400`, `403`, `404` (id inexistente), `409` (colisión presencial), `422` (incl. día cerrado) |
| DELETE | `/api/v1/groups/{id}/calendar/assignments/{assignmentId}` | — | `204` | `400`, `403`, `404`, `422` (día cerrado) |
| DELETE | `/api/v1/groups/{id}/calendar/{date}` | — | `204` — vacía **todas** las asignaciones de esa fecha | `400`, `403`, `422` (día cerrado) |
| POST | `/api/v1/groups/{id}/calendar/stamp` | `StampRequest{plan_id*, start_date*, force?, exclude_dates?}` | `201` wrapper `{days, same_team_warnings?}` | `400`, `403`, `404` (plan), `409` (conflicto de fechas o colisión presencial), `422` (día cerrado o `exclude_dates` con formato inválido) |
| POST | `/api/v1/groups/{id}/calendar/bulk` | `BulkRequest{dates*, kind*, session_id?, other_name?, is_presencial?, time_from?, time_to?, location?}` — **aditivo** (§7) | `200` wrapper `{days, same_team_warnings?}` | `400`, `403`, `409` (colisión presencial), `422` (incl. día cerrado con lista de fechas) |
| POST | `/api/v1/groups/{id}/calendar/bulk-clear` | `BulkClearRequest{dates*}` | `204` — vacía esas fechas completas | `400`, `403`, `422` (día cerrado, lista de fechas) |
| POST | `/api/v1/groups/{id}/calendar/shift` | `ShiftRequest{from_date*, days*}` | `200` wrapper `{days, same_team_warnings?}` | `400`, `403`, `409` (colisión de fechas o colisión presencial), `422` (día cerrado, lista de fechas) |
| GET | `/api/v1/users/{id}/next-session` | — | `200` siempre `{next_cancelled, next_training}` | `400`, `403` |
| GET | `/api/v1/users/{id}/next-presencial-session` | — | `200` / `204` sin próxima | `400`, `403` |
| GET | `/api/v1/users/{id}/member-calendar?from=&to=` | — | `200` array — desde `asignaciones-multiples-por-dia` suma `presencial_collision` igual que `administered-calendar` (§8.8, §9.3) | `400`, `403` |
| GET | `/api/v1/users/{id}/administered-calendar?from=&to=` | — | `200` array | `400`, `403` |
| GET | `/api/v1/users/{id}/calendar-summary` | — | `200` array `{group_id,group_name}` | `400`, `403` |

`CalendarDayRequest`/`CalendarDayResponse` renombraron sus campos de horario sin prefijo: `TimeFrom`/`TimeTo`/`Location` (antes `PresencialTimeFrom`/`PresencialTimeTo`/`PresencialLocation`), y el response suma `Position int`.

`BulkRequest` sigue aceptando un solo `kind`/contenido por request (se repite la llamada para mezclar `kind`s en el mismo lote de fechas) — **ya no reemplaza, agrega** (§7).

`Stamp`: copia cada `PlanActivity` del plan a `start_date + (sequence_no - 1)` días (N filas por fecha si el `sequence_no` tiene N actividades), marcando `source_plan_id`. Sin `force=true`, si alguna fecha destino ya tiene **al menos una** asignación → `409 hay fechas con contenido existente` y no escribe nada. Un `sequence_no` sin actividades produce **cero filas** para esa fecha — no cuenta como conflicto y, con `force`, no vacía esa fecha del grupo (§7).

Con `exclude_dates` (opcional, array de fechas `YYYY-MM-DD`; change `stamp-exclude-dates`): cada fecha del set que caiga dentro del rango objetivo se salta **por completo** — su fila e instancia quedan intactas, no cuenta para el `409` de conflictos ni para el `422` de día cerrado, y no aparece en la respuesta. `force` sigue aplicando igual sobre las fechas NO excluidas. Una fecha excluida fuera del rango se ignora; formato inválido → `422 ErrCalendarInvalidDate` sin escribir nada; rango totalmente excluido → `201` con `{"days": []}` (wrapper `CalendarMutationResponse`, sin `same_team_warnings`). Omitir el campo o enviar `[]` = comportamiento idéntico al previo.

`Shift`: mueve todas las filas desde `from_date` en adelante, `days` posiciones (entero positivo). Antes de escribir valida que ninguna fecha destino choque con una fila **anterior a `from_date`** que quede fuera del rango desplazado (`409 el corrimiento haría chocar dos fechas`).

`NextSession`, `NextPresencialSession`, `MemberCalendar` y `AdministeredCalendar` se documentan en §8.7 (banners) y §8.8 (calendario agregado).

## 7. Stamp — copiado físico, no por referencia

Al estampar (`Stamp`) un plan, cada `GroupAssignment` generada copia **por valor** `kind`, `other_name`, `is_presencial`, `time_from`, `time_to`, `location` desde la `PlanActivity` correspondiente, y marca `source_plan_id` — no queda ligada a "vivir" del `TrainingPlan`. Por eso:

- Borrar el `TrainingPlan` origen (`DELETE /training-plans/{id}`) **no** rompe ni borra las asignaciones de calendario ya estampadas — solo limpia `source_plan_id` a `null` en esas filas (`ClearSourcePlan`, corrido antes del delete físico del plan). El contenido copiado queda intacto.
- Editar el `TrainingPlan` (sus `PlanActivity`) después de estampar **no** propaga nada a calendarios ya estampados — el stamp es una foto en un momento dado, no una referencia viva.
- Cada asignación `training` del stamp instancia la `Session` de la `PlanActivity` (igual que un `POST` individual, §8) — `session_instance_id` apunta a la copia congelada, nunca al catálogo. Editar la `Session` de catálogo después del stamp no afecta ninguna asignación ya estampada.

**`force` vacía y reemplaza, nunca fusiona (change `asignaciones-multiples-por-dia`, commit `f228bc5`).** Con `force: true`, cada fecha del rango que ya tenía contenido se vacía por completo (todas sus asignaciones, no solo la "equivalente") y se reescribe con lo que diga el plan para ese `sequence_no`. Fusionar dejaría al entrenador con duplicados silenciosos al reestampar un plan corregido. Un `sequence_no` sin actividades produce cero filas para esa fecha, **no cuenta como conflicto** sin `force`, y **no vacía** esa fecha del grupo con `force` — el plan simplemente no dice nada sobre ese día (`TestCalendarService_Stamp_EmptySlotProducesNoPhantomRow`). El guard de colisión presencial de `Stamp` con `force: true` excluye las propias filas que va a reemplazar (si no, re-estampar el mismo plan sobre las mismas fechas chocaría contra lo que `force` autoriza a sobreescribir).

**`bulk` es aditivo, no reemplaza (mismo commit `f228bc5`).** Agrega una asignación a cada fecha listada sin tocar lo que ya había — reemplazar es `bulk-clear` + `bulk`, dos acciones explícitas. Un `training` sin `session_id` en `bulk` ya **no** hereda la instancia de una fila existente de esa fecha (la candidata siempre es nueva: copiarla dejaría dos filas compartiendo `session_instance_id`) — sin instancia previa que conservar, entra siempre al `422` de "sin instancia", tenga o no contenido previo esa fecha. `kind=cancelled` se rechaza siempre en `bulk` (cancelar es por id, no por lote).

## 8. Instanciación por asignación — copias congeladas, sin clonado reactivo

Mecanismo central del dominio calendario (spec `asignacion-por-instanciacion`). Resuelve: *si edito una `Session` o `Exercise` del catálogo que ya está en el calendario de varios grupos, ¿a quién le pega la edición?* — **a nadie asignado ya**. `Exercise`/`Session`/`TrainingPlan` son 100% template; asignar contenido a un día crea copias inmutables propias, separadas del catálogo.

### 8.1 Tablas de instancia

| Tabla | Copia de | Columnas |
|---|---|---|
| `session_instances` | `Session` | `id`, `name`, `description`, `created_at` |
| `exercise_instances` | `Exercise` | `id`, `name`, `description`, `kind`, `intensity`, `minutes`, `distance_m`, `speed_kph`, `muscle_group`, `video_url`, `created_at` |
| `session_exercise_instances` | `SessionExercise` | `id`, `session_instance_id`, `exercise_instance_id`, `role` (`warmup`/`main`/`cooldown`), `repeat_count` (default 1), `rest_minutes` (default 0) |

Sin `owner_id` (no son catálogo de nadie), sin `deleted_at` ni `updated_at`: una instancia nunca se edita después de creada. El borrado es **físico**, no lógico (§8.4). Están separadas de las tablas de catálogo (no `is_instance` en las mismas tablas): una instancia no puede aparecer por error en `GET /sessions?owner_id=...`. No hay endpoint público que resuelva una instancia por ID — solo se llega a ellas vía calendario.

### 8.2 Cuándo se crea la instancia (en el `save`, no después)

Al escribir `kind=training` sobre una asignación (vía `POST`/`PUT` por id individual, `bulk`, o `stamp` de un plan), el service (`instantiateSession` en `calendar_service.go`) copia en el momento, dentro de la transacción:

1. `SessionInstance` (copia `name`/`description` de la `Session` de catálogo).
2. Por cada `SessionExercise` de la sesión: una `ExerciseInstance` (copia completa del `Exercise`) + una `SessionExerciseInstance` que vincula ambos y guarda `role`/`repeat_count`/`rest_minutes`.
3. `GroupAssignment.session_instance_id` apunta a la instancia creada.

Sin deduplicación: asignar la misma `Session` a 10 días crea 10 instancias independientes (y sus ejercicios, también sin compartir). Edición posterior de la `Session`/`Exercise` de catálogo (`PUT /sessions/{id}`, `PUT /exercises/{id}`) **no toca** ninguna instancia ya creada — no hay divergencia, porque nunca hubo referencia viva.

El request sigue usando `session_id` de catálogo (y sigue validando que exista, `422` si no); lo que persiste en el día es `session_instance_id`.

**`session_id` es opcional en `PUT`/`Bulk` `kind=training` sobre un día que ya tiene instancia** (change `instancia-referencia-catalogo`): sin `session_id` y con instancia previa, el día **conserva su instancia tal cual** — no se reinstancia ni se borra nada (mismo mecanismo que `cancelled`, §8.3). Sin `session_id` y sin instancia previa, `422` (`ErrCalendarFieldMismatch` individual; en lote `ErrCalendarTrainingWithoutInstance` listando las fechas sin instancia, all-or-nothing). `Stamp` no admite omisión: cada `PlanDay` de entrenamiento referencia el catálogo por definición.

Cada instancia guarda además su **origen de catálogo**: `session_instances.source_session_id` y `exercise_instances.source_exercise_id` — referencias opacas app-managed (sin FK, mismo patrón que `source_plan_id`), puramente informativas: se pueblan al instanciar y **no se limpian** si la `Session`/`Exercise` de catálogo se soft-borra después (la fila de catálogo nunca desaparece físicamente, solo deja de listarse). Instancias anteriores al change tienen `NULL` y las respuestas D9 exponen ambos campos (`session_id`/`exercise_id`) como `null` — ver §8.5.

### 8.3 Guard de día cerrado — restricción de escritura, no de edición de catálogo

La regla de cuándo un día está "cerrado" (calculada al vuelo, sin cron ni columna persistida) usa el día de pared de `America/Argentina/Cordoba`, independientemente del timezone del proceso:

| Condición de la fecha del día | ¿Cerrado? |
|---|---|
| `date < hoy` | Sí, salvo `SEEDING_ENABLED` para cargar histórico |
| `date > hoy` | No, nunca |
| `date == hoy` (presencial o async) | No — permanece escribible hasta las 23:59 de Argentina |

Pero su rol cambió: de "trigger de clonado" (mecanismo anterior, eliminado) pasó a **guard de escritura**. Si el día ya existe y está cerrado, no se puede asignar, reasignar ni borrar su contenido — ni siquiera reasignarlo con el mismo contenido. Todo el día argentino actual es escribible para días presenciales y async; después de la medianoche argentina, pasa a ser una fecha pasada y cierra. Aplica a todos los endpoints de escritura:

- `PUT`/`Bulk`/`Stamp`: rechaza crear o reemplazar contenido sobre un día cerrado (`422 ErrCalendarDayClosed`, `{"message": "el día de calendario está cerrado: <fecha>"}`).
- `DeleteDay`/`BulkClear`: mismo guard, por simetría — no se puede "borrar la historia" tampoco.
- `Shift`: si alguna fila afectada por el corrimiento (`date >= from_date`) ya está cerrada, se bloquea el corrimiento completo.

En operaciones batch (`Stamp`/`Bulk`/`BulkClear`/`Shift`) el guard es **todo-o-nada**: se validan todas las fechas afectadas antes de escribir cualquiera y si alguna está cerrada se rechaza el lote entero con la lista de fechas en conflicto (`el día de calendario está cerrado: 2026-09-19, 2026-09-20`), sin cambios parciales.

**Única excepción: `cancelled`.** La transición a `kind=cancelled` (desde `training`) sigue permitida sobre un día cerrado — cancelar no reinstancia nada: marca `cancelled_reason` y conserva el `session_instance_id` existente como contexto.

**Granularidad con N asignaciones por fecha (change `asignaciones-multiples-por-dia`): la regla no cambia, solo sobre qué se evalúa.** Crear/editar/borrar **una** asignación evalúa su propia `date`. Las operaciones de día o lote (`DELETE .../{date}`, `bulk`, `bulk-clear`, `stamp`, `shift`) evalúan cada fecha afectada, igual que antes, rechazando el lote completo si alguna está cerrada. Como la fecha sigue siendo lo único que define el cierre, no hace falta derivar un "cerrado" de día a partir de N asignaciones.

### 8.4 Reasignación y borrado de instancia superada

Reasignar un día **futuro** que ya tenía instancia sí está permitido (nunca puede ser cerrado, por §8.3). Dentro de la misma transacción (D10 del design):

1. Se crea la instancia nueva completa.
2. Se repuntea `session_instance_id` al nuevo.
3. Se chequea si algún `workout_feedback` (`assigned_session_id`/`assigned_exercise_id`) referencia la instancia vieja.
4. Sin feedback: se borra físicamente — `SessionExerciseInstance` primero, después sus `ExerciseInstance`, por último la `SessionInstance` vieja.
5. Con feedback: no se borra nada de la vieja — queda huérfana (ningún día activo la apunta, pero sigue resolviendo por ID desde el feedback histórico). No es un error, es el resultado esperado (mismo criterio que el soft-delete de catálogo: dejar de listarse, seguir resolviendo).

`DeleteDay`/`BulkClear` sobre un día futuro con instancia aplican el mismo borrado con feedback-check.

### 8.5 Respuesta de calendario — `session_instance` embebido

`CalendarDayResponse`/`NextSessionResponse` embeben el detalle completo de la instancia (D9), no un `session_id` bare:

```json
{
  "id": 1,
  "group_id": 2,
  "date": "2026-09-21",
  "kind": "training",
  "other_name": null,
  "session_instance": {
    "id": 123,
    "session_id": 77,
    "name": "Fartlek 5K",
    "description": null,
    "created_at": "2026-09-20T10:00:00Z",
    "exercises": [
      {"id": 456, "exercise_id": 501, "name": "Trote", "kind": "jogging", "description": null, "intensity": null,
       "minutes": 10, "distance_m": null, "speed_kph": null, "muscle_group": null, "video_url": null,
       "role": "warmup", "repeat_count": 1, "rest_minutes": 0}
    ]
  },
  "cancelled_reason": null,
  "is_presencial": false,
  "presencial_time_from": null, "presencial_time_to": null, "presencial_location": null,
  "source_plan_id": null, "created_at": "...", "updated_at": "..."
}
```

`session_instance` es `null` cuando el día no tiene instancia: `kind=rest`/`other` (o día `cancelled` sin sesión previa, caso que no debería darse dado que `cancelled` solo se alcanza desde `training`). Con `kind=cancelled` la instancia **sigue embebida** (`calendar_service.go` conserva el `session_instance_id` existente al cancelar): el alumno ve qué sesión era la que se canceló. Es el único detalle posible: no existe endpoint que resuelva una instancia por ID, y resolverla contra `GET /sessions/{id}` devolvería el catálogo en vivo, no lo congelado para ese día.

### 8.6 Lo que ya no existe (mecanismo anterior)

El mecanismo previo de **clonado por divergencia** (`calendario-asignacion-grupos` D8/D13 + `congelar-ejercicio-en-clon`) fue eliminado por completo, no convive con la instanciación. Ya no existen:

- `exclude_group_ids`/`clone_name`/`clone_description` en `PUT /sessions/{id}` (se ignoran silenciosamente si el frontend aún los manda) — la edición de catálogo jamás repuntea días.
- El auto-clonado de días ya cerrados al editar (`isCalendarDayClosed` como trigger). La función pasó a `calendar_service.go` como guard de escritura (§8.3), con fechas interpretadas en Argentina.
- El congelamiento profundo en `ExerciseService.Update` (clonar sesiones/ejercicios en cascada) — sin objeto histórico que congelar, `ExerciseService.Update` volvió a ser una edición directa de catálogo.
- `GET /sessions/{id}/assigned-groups` — no cumplía ninguna función bajo el modelo nuevo (editar la sesión ya no afecta asignaciones). Eliminado sin reemplazo.
- Los DAOs `FindBySessionID`/`FindByExerciseID`/`RepointSessionForGroups`/`RepointDaysByID`.

Detalle del reemplazo y sus decisiones: `openspec/changes/asignacion-por-instanciacion/design.md`.

### 8.7 Colisión presencial en escrituras y banners del home

Change `colisiones-presenciales-y-calendario-agregado`. Resuelve: *si dos grupos del mismo entrenador tienen entrenamiento presencial superpuesto, ¿quién avisa?* La detección corre en el `save` de las 4 escrituras de calendario y alimenta banners de próxima sesión por rol.

#### Reglas de detección (D1/D3)

- **Participa cualquier `kind` con `is_presencial=true`, en ambos lados** (ya no exclusivo de `training` — change `asignaciones-multiples-por-dia`, commit `b9c78b6`: `is_presencial` dejó de estar gateado por `kind`, así que `other` presencial también entra). Un día `cancelled` nunca bloquea ni genera warning — un cancelado no es un compromiso físico. Cambiar presencial a async, borrar o cancelar nunca dispara la detección. **Sin `rest`** (eliminado): no hay fila de ese `kind` que pueda colisionar.
- **Overlap medio-abierto, mismo día**: colisionan sii `fromA < toB && fromB < toA` — terminar 09:00 y arrancar 09:00 **no** colisiona.
- **Alcance**: todos los grupos activos de los equipos cuyo owner es el entrenador que escribe (`teams.owner_id`), cruzados contra lo que se va a escribir. Excluye el grupo escrito (PUT) y las filas movidas por su ID viejo (shift). Dentro de la transacción cuando la escritura es transaccional.
- **Clasificación por equipo del colisionante vs el del grupo escrito**: equipo distinto → **bloqueante** (409); mismo equipo → **warning** no bloqueante.

#### Colisión intra-grupo, nueva y bloqueante (change `asignaciones-multiples-por-dia`, commit `705e54a`)

Con N asignaciones por `(group_id, date)`, dos presenciales **del mismo grupo y la misma fecha** también pueden superponerse — caso que con una sola fila por día no podía existir. `POST`/`PUT`/`bulk`/`stamp`/`shift` lo rechazan con el mismo `409 {message, conflicts}` de arriba, **sin `force` que lo salve**: mismo predicado medio-abierto (`presencialRangesOverlap`), misma exclusión de `cancelled`, y una asignación **nunca colisiona consigo misma** al editarla (`PUT` excluye su propio `id` del chequeo — `TestIntraGrupo_PutDeSiMisma_OK`). El chequeo mira `is_presencial`, no `kind`: una charla (`other`) presencial y un entrenamiento presencial del mismo grupo colisionan igual que dos `training`.

#### 409 de colisión y `same_team_warnings` (D4)

Cross-team rechaza la escritura (all-or-nothing en stamp/bulk/shift, con rollback completo). Body del 409 — estructura JSON dedicada, no el string plano del resto de los errores de calendario:

```json
HTTP 409
{
  "message": "colisión presencial con otro equipo",
  "conflicts": [
    {"group_id": 3, "group_name": "Maratón B", "team_id": 2, "team_name": "Equipo B",
     "date": "2026-10-01", "presencial_time_from": "09:00", "presencial_time_to": "10:00"}
  ]
}
```

`conflicts` lista **todos** los colisionantes (dedup por grupo/fecha/horario/clasificación). `force=true` del stamp **no** la bypasea.

Wiring por endpoint (D5):

| Escritura | Cuándo evalúa | Cross | Same |
|---|---|---|---|
| `PUT` individual | tras guards, si la fila resultante queda presencial | `409` sin escribir | guarda; `same_team_warnings` como campo extra del `CalendarDayResponse` (`omitempty`) |
| `stamp` | después del 409 de conflictos de fechas y del parse de `exclude_dates` | `409` all-or-nothing | warnings en el wrapper |
| `bulk` | en el loop de validación previa (junto con cerrado) | `409` lote completo rechazado | warnings agregados por cada fecha que superpone |
| `shift` | fechas nuevas de filas presenciales movidas (excluyendo las movidas por ID) | `409` rollback (filas mantienen fecha vieja) | warnings |

`same_team_warnings` se completa en todas las escrituras: en la individual (PUT) viaja como campo extra del `CalendarDayResponse` (`omitempty`), y en stamp/bulk/shift viaja poblado en el wrapper `CalendarMutationResponse` (ver `calendar_service.go`). Queda vacío (y no viaja por `omitempty`) cuando no hay warnings o en lecturas.

#### Wrapper `CalendarMutationResponse` en stamp/bulk/shift (D4)

Reemplaza al array crudo de `CalendarDayResponse` (breaking coordinado con frontend):

```json
{ "days": [ { "id": 1, "group_id": 2, "…": "…" } ], "same_team_warnings": [ { "…": "…" } ] }
```

`days` siempre viaja; `same_team_warnings` solo cuando hay warnings. Código de éxito sin cambios: stamp `201`, bulk/shift `200`.

#### Banners del home (D6/D7)

**`GET /api/v1/users/{id}/next-session` — shape nuevo, in-place (BREAKING).** Antes: una sola sesión con `session_instance` embebida, `204` si no había. Ahora **siempre `200`**, con ambos próximos independientes y nullable:

```json
{
  "next_cancelled": {"group_id": 1, "group_name": "Maratón A", "date": "2026-09-25", "session_name": "Trote suave"},
  "next_training": {
    "group_id": 2, "group_name": "Fondo B", "date": "2026-09-26", "session_name": "Fartlek 5K",
    "is_presencial": true,
    "presencial_time_from": "18:00", "presencial_time_to": "19:00",
    "presencial_location": {"lat": -31.4, "lng": -64.2, "label": "Parque Sarmiento"}
  }
}
```

- `next_cancelled` es `NextSessionBannerItem` plano `{group_id, group_name, date, session_name}`; `next_training` agrega los campos presenciales (`is_presencial`, `presencial_time_from`/`to`, `presencial_location`) — un training async los deja `null`/`false`.
- Cada campo es el más próximo de su kind (`training`/`cancelled`) entre los grupos con membresía activa del usuario; sin próxima de un kind → `null` (nunca `204`).
- Filtro "hoy cuenta": `date > hoy` OR (`date == hoy` AND (no presencial OR `presencial_time_from > ahora`)) — hoy presencial ya arrancado no cuenta; hoy async sí. `session_name` sale de la instancia; si falta, `null` sin romper.

**`GET /api/v1/users/{id}/next-presencial-session` — nuevo, banner del entrenador (D7).** La próxima sesión `training`+`presencial` entre **todos** los grupos que administra el usuario (owner de sus equipos), la primera cronológicamente sin importar el equipo, con el mismo filtro de "hoy cuenta". `200` con `{group_id, group_name, team_id, team_name, date, session_name, presencial_time_from, presencial_time_to, presencial_location}` o `204` si no hay ninguna. Sin grupos administrados → `204` directo (no consulta el calendario).

### 8.8 Calendario agregado por rol (D8)

Dos lecturas nuevas con el mismo item `AggregateCalendarDayResponse`: los campos de `CalendarDayResponse` embebidos + `group_id`/`group_name`/`team_id`/`team_name` embebidos planos (resueltos server-side, batch de 1 query de groups + 1 de teams). El `group_id` propio sombra al del struct embebido en el JSON (regla de profundidad de `encoding/json` — los dos son el mismo valor).

- **`GET /api/v1/users/{id}/member-calendar?from=&to=`** — días de calendario de **todos los grupos con membresía activa** del usuario (membresías expiradas o soft-deleted fuera), merge ordenado por fecha. `200` con array (vacío si no hay). **Hasta 2026-11-25 nunca traía `presencial_collision`; desde el change `asignaciones-multiples-por-dia` (commit `0230b6d`, Gap 45.F) sí lo trae**, mismo shape que `administered-calendar` de abajo — resuelve el caso del corredor miembro de dos grupos de dueños distintos con presenciales superpuestas (§9.3 de la spec de diseño). Es **aviso de lectura, nunca bloqueo**: el `GET` no responde `409` por esto, a diferencia del guard de escritura intra-grupo de §8.7.
- **`GET /api/v1/users/{id}/administered-calendar?from=&to=`** — días de **todos los grupos administrados** por el usuario (owner de los equipos), mismo shape y orden. Cada día presencial que superpone con otro día presencial de otro grupo administrado trae:

```json
"presencial_collision": {
  "type": "cross_team",
  "conflicts": [
    {"group_id": 3, "group_name": "Maratón B", "team_id": 2, "team_name": "Equipo B",
     "date": "2026-10-01", "presencial_time_from": "09:00", "presencial_time_to": "10:00"}
  ]
}
```

  - `type`: `"cross_team"` si algún colisionante es de otro equipo (gana sobre `"same_team"` si hay de ambos), `"same_team"` si todos lo son. `conflicts` lista **todos** los colisionantes. Ausente (`omitempty`) si el día no colisiona.
  - Aplica las mismas reglas de §8.7 (solo training+presencial, overlap medio-abierto, cancelled fuera) y **detecta colisiones viejas**: días guardados antes de que existiera el guard aparecen marcados, porque la detección corre sobre los datos actuales. No las arregla — solo las hace visibles (arreglo manual: reprogramar o cancelar uno de los dos).
  - El día colisionante también aparece marcado en el item del otro grupo (la detección corre por día presencial, excluyendo la fila misma).

### 8.9 Historial de feedback (Gap 13 + Gap 40 — change `workout-feedback-history`)

Dos lecturas paginadas de entrenamientos realizados (filas de `workout_feedback` con `deleted_at IS NULL`), enriquecidas con los nombres que la UI necesita. Spec: `openspec/changes/workout-feedback-history/`; el resto del dominio feedback está en `openspec/specs/workout-feedback/`. `GET /workout-feedback/search` sigue vivo e intacto (decisión: no se depreca).

- **`GET /api/v1/users/{id}/workout-feedback-history`** — historial del propio atleta: `{id}` debe ser el usuario autenticado (`403` si no, checkbox en el controller, patrón member-calendar). Sin filtros trae el historial completo en todos sus equipos.
- **`GET /api/v1/users/{id}/administered-workout-feedback-history?team_id=`** — historial de los atletas de UN equipo administrado: `{id}` = autenticado (`403`), `team_id` obligatorio (`400` si falta), equipo existente (`404 ErrTeamNotFound`) y caller owner (`403`) — misma secuencia que `Search` con team. Agrega `athlete_user_id` (filtro de atleta puntual).

#### Query params y validaciones (400 en todos los casos, `apierror.APIError`)

| Param | Validez | Default |
|---|---|---|
| `team_id` | id > 0 | — (obligatorio solo en el endpoint del entrenador) |
| `group_id` | id > 0, **requiere `team_id`** | — |
| `date_from`/`date_to` | `YYYY-MM-DD`, pareados (uno solo → 400), `from <= to` (iguales = 1 día) | — |
| `exercise_id` | id > 0 = **id de instancia** (`workout_feedback.assigned_exercise_id`) | — |
| `set_number` | ≥ 0 | — |
| `athlete_user_id` | id > 0, solo endpoint del entrenador | — |
| `sort` | `feedback_date` \| `set_number` \| `exercise_name` | `feedback_date` |
| `order` | `asc` \| `desc` | `desc` |
| `page` | ≥ 1 | 1 |
| `page_size` | 1..100 | 20 |

#### Response `200 {items, total, page, page_size, available_athletes, available_exercises}`

Los errores van por `respondFeedbackError` (mismo mapeo del resto del dominio feedback): 400 `ErrWorkoutFeedbackInvalid`, 403 `ErrWorkoutFeedbackForbidden`, 404 `ErrTeamNotFound`. Stock del 500 (change `latlng-optimizaciones-y-endurecimiento`): un error **sin sentinel tipado** (crudo del DAO/driver) responde `500` con message fijo `"error interno"` — ya NO se expone el detalle del error (SQLSTATE/texto pgx). Los códigos tipados 400/403/404/409 siguen devolviendo su message específico.

```json
{
  "items": [
    {
      "id": 10, "athlete_user_id": 5, "athlete_name": "Ana Gómez",
      "team_id": 1, "team_name": "Equipo A",
      "group_id": 2, "group_name": "Fondo B", "is_presencial": true,
      "date": "2026-09-20", "session_name": "Fartlek 5K",
      "session_instance_id": 77, "exercise_id": 456, "exercise_name": "Trote", "catalog_exercise_id": 501,
      "set_number": 2, "completion_status": "completed",
      "duration_ms": 60000, "active_duration_ms": 58000, "distance_meters": 1200.5,
      "started_at": "2026-09-20T18:00:00Z", "ended_at": "2026-09-20T18:10:00Z"
    }
  ],
  "total": 25, "page": 2, "page_size": 10,
  "available_athletes": [{"id": 5, "name": "Ana Gómez"}],
  "available_exercises": [{"id": 456, "name": "Trote"}]
}
```

Decisions y detalles verificados contra `workout_feedback_dao.go` / `workout_feedback_service.go`:

- **Huérfanos se conservan.** Los joins `group_calendar_days`/`exercise_instances`/`session_instances` son todos LEFT: un feedback cuya session instance ya no tiene día de calendario (borrado/reasignado, §8.4) o cuya exercise instance fue borrada físicamente queda en `items` en vez de desaparecer del historial. Los nulls comunican la razón sin campo extra: `group_id`/`group_name` `null` = sin día de calendario (día borrado o instancia nunca asignada a un día); `team_id`/`team_name` `null` = feedback registrado sin equipo (y si el team persiste pero está soft-borrado, el nombre queda `null` — los batch de nombres resuelven solo entidades activas, `deleted_at IS NULL`); `session_name`/`exercise_name`/`catalog_exercise_id` `null` si la fila de instancia ya no existe. `exercise_id` siempre presente en el ítem (> 0).
- **`is_presencial` (Gap 40):** `true` si el día de calendario asociado a la sesión está marcado presencial; `false` si el día es asíncrono o si el feedback es huérfano (sin día). Es aditivo y por ítem: todas las series de una misma sesión traen el mismo valor. El `group_id`/`group_name` `null` sigue siendo la señal de huérfano.
- **`exercise_id` = id de instancia, `catalog_exercise_id` aditivo** (= `exercise_instances.source_exercise_id`, `null` en instancias viejas — §8.2). **`session_instance_id`** (= `assigned_session_id`, siempre presente > 0): el id de la instancia de sesión que la pantalla de revisión carga por `GET /session-instances/:id/feedback` con el `athlete_user_id` del ítem. Si la instancia fue borrada físicamente (huérfano, ver arriba), el id queda expuesto pero esa pantalla va a responder 404.
- **Filtro `exercise_id` matchea por familia de catálogo:** acepta el id del pool (que es de catálogo, ver pools abajo) y matchea TODAS las instancias de ese ejercicio de catálogo (`ei.source_exercise_id = X`), con fallback para instancias legado sin origen (`ei.source_exercise_id IS NULL AND wf.assigned_exercise_id = X`). Un id de instancia con origen no matchea como instancia (los ids del pool son directamente usables); los ítems siguen exponiendo el id de instancia de cada fila.
- **Filtros de primer vs segundo nivel:** primer nivel (`team_id`, `group_id`, rango de fechas + scope de autorización) aplican a ítems, `total` y pools; segundo nivel (`exercise_id`, `set_number`, `athlete_user_id`) aplican SOLO a ítems y `total`. `available_athletes`/`available_exercises` son DISTINCT sobre los que matchean solo el primer nivel, para que el frontend siga pudiendo elegir otro atleta/ejercicio sin perder opciones. Los pools ordenan por `name ASC, id ASC`. `available_exercises` va **dedupeado por familia**: un ítem por ejercicio de catálogo (`catalog_exercise_id`, fallback al id de instancia propio en instancias legado sin origen), con el nombre común — el `id` del pool es lo que se manda en el filtro `exercise_id`.
- **`total`** cuenta TODOS los filtros, sin paginación.
- Sort/order van whitelisted (la API no expone nombres de columna): `feedback_date` → `wf.session_date`, `set_number` → `wf.set_number`, `exercise_name` → `ei.name`, con desempate determinista por `wf.id` en la misma dirección del order (dos feedbacks del día carecen de otra key estable).
- **Nombres en batch:** la fila del DAO trae ids crudos; el service resuelve `athlete_name`/`team_name`/`group_name` con 1 query por entidad (`IN` deduplicado, sin N+1). `athlete_name` sale de la misma fuente `users.name` que el pool.
- Sin sumarización server-side (agregados por ejercicio/período): FUERA de alcance, mejora futura.

### 8.10 Detalle standalone de sesión instancia (Gap 14 — change `session-instance-detail`)

`GET /api/v1/session-instances/{id}`: instancia completa (shape D9 embebido: `{id, session_id nullable, name, description nullable, created_at, exercises: [{id, exercise_id nullable, name, kind, description, intensity, minutes, distance_m, speed_kph, muscle_group, video_url, role, repeat_count, rest_minutes}]}`) a partir de solo el id — sin depender de un día de calendario. Primera entrada solo-id a la pantalla de revisión (los demás puntos traen la instancia embebida).

- **`404`** si la instancia no existe (las instancias no tienen soft-delete; el borrado es físico, §8.4). **`403`** si existe y el caller no tiene acceso.
- **Acceso por regla de tres ramas** (`HasInstanceAccess` en `session_instance_dao.go`): (a) existe un día de calendario con esa instancia y el caller es miembro activo del grupo (`group_users` con `deleted_at IS NULL AND (date_end IS NULL OR date_end > NOW())`) u owner del equipo del grupo; o (b) existe un `workout_feedback` activo (`deleted_at IS NULL`) sobre la instancia (`assigned_session_id`) y el caller es atleta del feedback, reportante (`feedback_owner_user_id`) u owner del equipo del feedback (`LEFT JOIN teams` — feedback sin `team_id` aún puede dar acceso por atleta/reportante); o (c) competencia `route`: participante sobre la instancia compartida (ancla) o **atleta dueño** del runner session de un intento 2+ sobre esa instancia (cualquier status). Un participante de la competencia no accede a la instancia de un intento ajeno. Ningún otro vínculo otorga acceso: no se expone contenido entre equipos.
- Es el complemento natural del historial (§8.9): la fila trae `session_instance_id`, esta lectura trae el objeto completo. `GET /session-instances/:id/runner` y `/:id/feedback` quedan intactos (subpaths compatibles con la ruta plana).
- Shape y mapeo reutilizan `sessionInstanceResponse` de `calendar_service.go` (mismo builder que embebe el calendario); un link sin su ejercicio instancia es error interno, no respuesta incompleta silenciosa.

### 8.11 Apertura/cierre de sesión presencial + estado `interrupted` (Gaps 19/25/26/27/28)

Change `sesion-interrumpida-y-eventos-en-vivo`. Resuelve: *cómo se abre y cierra en vivo la sesión presencial, qué pasa si el corredor la termina temprano, y cómo se enteran los clientes en tiempo real*. El detalle de contrato frontend está en `docs/FRONTEND_IMPACTO_INSTANCIACION.md` §12 y en `docs/REALTIME_WS.md` §6/§7.

#### Estado presencial del día (`presencial_opened_at`/`presencial_closed_at`)

Dos columnas `*time.Time` nullable en `GroupCalendarDay`, **sin backfill** (días viejos quedan con `NULL` — semántica "nunca se abrió con este mecanismo"). Estado derivado: **abierta** = `opened != NULL && closed == NULL`; **cerrada** = `closed != NULL` — **final, sin reopen** (el update solo escribe con guard `IS NULL`, una vez cerrado nadie setea de nuevo). Distinto de "día cerrado" del guard de escritura (§8.3): ese es temporal (fecha/horario); este es el estado en vivo de la sesión puntual.

Hooks en el controller de runner session, solo cuando el día resuelto es `training`+`is_presencial` (día resuelto vía `FindBySessionInstanceID`, 1:1 por diseño, `nil` si no hay):

| Momento | Quién | Acción |
|---|---|---|
| `POST /session-instances/:id/runner` y re-Play (`Create`) | owner del team del grupo | setea `presencial_opened_at` si estaba `NULL`; re-Play idempotente no duplica el frame |
| `PATCH .../runner` con `status=finished` | owner | setea `presencial_closed_at` si estaba `NULL` |
| `PATCH .../runner` con `status=interrupted` | owner | **NO cierra** (día sigue abierto) |

Falla del update del día sube el error (post-escritura del runner session). Tras cada apertura/cierre efectiva se emite `update:session_state` (§8.11 siguiente, D10) al canal `session:{id}` con el estado post-write; corredor no-owner nunca emite.

#### Gate de escritura del corredor no-owner

`POST /session-instances/:id/runner` de un corredor **que no es owner del team del grupo** sobre un día presencial:

- día con `presencial_closed_at != NULL` → **`409` code `session_closed`**;
- día con `presencial_opened_at == NULL` → **`409` code `session_not_opened`** (el entrenador no abrió la sesión en vivo todavía);
- owner del team del grupo: **exento** de ambos gates;
- días no presenciales: sin gate.

Orden de errores `404` (instancia no existe) → `403` (atleta ajeno a la sesión) → `403` de acceso (caller y atleta efectivo; cuando el caller opera sobre otro atleta también necesita acceso propio a la instancia) → gate `409`. Ambos 409 viajan como `apierror.APIError {status_code, code, message}`. En `PATCH`/`GET` la instancia inexistente da `404` antes del `403` de acceso.

#### Sesiones interrumpidas (Gap 19 — `status=interrupted`)

`PATCH /session-instances/:id/runner` ahora también acepta `{"status": "interrupted"}` (terminar temprano). Transiciones (service `RunnerStatus`, guard SQL en DAO `UpdateStatus`):

| Desde | A | Resultado |
|---|---|---|
| `wip` | `finished` | `200` (comportamiento previo) |
| `wip` | `interrupted` | `200`, msg "sesión marcada como interrumpida" |
| `interrupted` | `finished` | `200` — la completa después: re-setea `end_date = now` del server |
| `interrupted` | `interrupted` | `200` idempotente (devuelve la fila sin cambios) |
| `wip`→`finished` repetido | `finished` | `200` idempotente |
| `finished` | `interrupted` (o cualquier otra) | **`400`** "no se puede interrumpir una sesión ya finalizada" — `finished` es inamovible |
| status inválido (`cancelled`, etc.) | — | `400` status solo admite 'finished' o 'interrupted' |
| fila inexistente | — | `404` |

#### Detalle de instancia con estado presencial

`GET /session-instances/{id}` (§8.10) suma 3 campos **`omitempty`** al `session_instance` embebido (y al standalone): `presencial_open` (bool), `opened_at`/`closed_at` (timestamps). **SOLO el path de detalle los resuelve** (via `ApplyPresencialState`); `GetRange`/`NextSession`/`member-calendar`/y demás paths de calendario NO los setean (el campo queda ausente del JSON). Se setean solo si el día es presencial; instancia huérfana (sin día) o día no presencial → ausentes.

#### Eventos WS server-originados (Gaps 26/28)

Dos eventos nuevos al canal `session:{id}` (contrato completo en `docs/REALTIME_WS.md` §6):

- **`update:session_state`** — apertura por el owner o cierre (`finished`) del mismo. `data` = `{presencial_open, opened_at, closed_at}` (sin omitempty, los nulls son parte del contrato). Best-effort, sin exclusión de emisor.
- **`update:attendance_event`** — fila afectada del roster: `{user_id, status, source, registered_at, attendance_id}` (sin omitempty). Alcance: registro QR (`source:"qr"`) solo si el alta es real; bulk manual (`source:"manual"`) un evento por corredor creado **o** actualizado; `DELETE` siempre emite el evento de baja (`status:"not_confirmed"`, `source`/`registered_at`/`attendance_id` en `null`). Sin exclusión de emisor.

#### Fix de membresía por fecha (Gap 25)

La ventana de membresía activa se compara **por fecha de calendario**, no por timestamp: `date_start::date <= fecha_sesión::date` y `date_end::date >= fecha_sesión::date` (en `activeGroupMemberWhere` del `group_user_dao.go` y en `findGroupRosterWithAttendanceSQL` del `attendance_dao.go`). Antes, un corredor con `date_start` fijado con hora del mismo día de la sesión quedaba excluido del roster/asistencia. No se normaliza la escritura de `date_start` (queda timestamptz); la comparación por `::date` es el mecanismo vigente en los dos lados.

### 8.12 Mensajería de sesión en vivo (Gap 27 — change `permisos-tier-fees-y-mensajeria-sesion`)

Chat por instancia de sesión: `POST /api/v1/session-instances/{id}/messages` y `GET /api/v1/session-instances/{id}/messages` (rutas en `app/url_mappings.go`, handlers en `session_message_controller.go`, negocio en `services/session_message_service.go`). Contrato frontend: `docs/FRONTEND_IMPACTO_INSTANCIACION.md` §13; el frame WS complementario (`control:message_created`) está documentado en `docs/REALTIME_WS.md` — acá van endpoints, autorización, visibilidad y validaciones.

- **Destino y tablas:** mensajes sobre `session_instances` (la copia congelada del calendario, §8). Dos tablas propias: `session_messages` (mensaje) y `session_message_recipients` (destinatarios individuales), sin `deleted_at` — los mensajes no se borran; las FKs son opacas (patrón del repo, sin constraint físico).
- **Autorización (misma regla de acceso de §8.10):** `404` si la instancia no existe; `403` (`apierror.APIError`, message "no autorizado") si no hay día de calendario con acceso / feedback activo que vincule al caller (`HasInstanceAccess`). Se aplica por igual a POST y GET.
- **Request del POST** (`SendMessageRequest`): `type` ∈ `info`/`aviso`/`alerta`, `recipient_mode` ∈ `all`/`multiple`/`direct`, `recipient_user_ids` (solo para `multiple`: ≥2 / `direct`: exactamente 1; con `all` debe ir vacío), `body` (obligatorio, se trimea: no vacío, tope 2000 caracteres), `reply_to_message_id` opcional. Todo fallo de validación es `400` `apierror.APIError` code "Bad request" con message específico.
- **Validaciones cruzadas (400):** cada destinatario debe **participar de la sesión** (misma regla de acceso del emisor — usuario accesible por acceso a instancia); el `reply_to_message_id` debe referir un mensaje existente, de la **misma sesión** y **visible para el emisor** (emisor, mode `all` o incluido entre sus destinatarios). `reply_to_message_id <= 0` → 400.
- **`sender_role` derivado al persistir** (no viaja en el request): `trainer` si el emisor es el owner del team del grupo del día de la instancia; `runner` en cualquier otro caso. Día/grupo/team ausentes (instancia huérfana) → `runner` (el rol es descriptivo, no otorga permisos).
- **Persistencia:** mensaje + destinatarios en la misma transacción (`session_message_dao.go` Create). Con `mode=all` no se crean filas de recipients; con `multiple`/`direct` una fila por destinatario.
- **Response 201** (`SessionMessageResponse`, shape plano confirmado D8, sin `omitempty` — `recipient_user_ids` va `[]` con `all`, `reply_to_message_id` `null` si no hay reply):

  ```json
  {
    "id": 42,
    "session_instance_id": 88,
    "sender_user_id": 5,
    "sender_role": "trainer",
    "type": "aviso",
    "recipient_mode": "multiple",
    "recipient_user_ids": [7, 9],
    "body": "Nos juntamos en la entrada principal",
    "reply_to_message_id": null,
    "created_at": "2026-10-09T18:05:00Z"
  }
  ```

- **GET — visibilidad y catch-up:** `200 {"messages": [...]}` con los mensajes que el caller ve: los que **emitió**, los de `recipient_mode=all` **visibles para todos**, y los que lo tienen en su lista de destinatarios (`direct`/`multiple`). Orden cronológico por `id` ASC, **sin paginación** (el catch-up incremental lo da el query param `since`): `since=<id>` devuelve solo mensajes con `id > since` (cursor sobre el `id` del último mensaje recibido); ausente o `0` = historial completo. `since` negativo o no numérico → `400`.
- **Aviso WS:** tras cada POST exitoso el backend emite best-effort `control:message_created` al canal `session:{id}` (payload mínimo `{sessionMessageId}`, sin contenido — el contenido se recupera por REST con `since`; el aviso es idempotente de refetchear). Sin exclusión de emisor: el propio actor recibe el aviso.
- No hay edición ni borrado de mensajes (sin `deleted_at`): lo escrito queda escrito.

### 8.13 Ubicación (lat/lng) de usuario y equipo + charset relajado de dirección (Gap 29 — change `latlng-optimizaciones-y-endurecimiento`)

Campos **aditivos** de ubicación para `users` y `teams` (columnas `lat`/`lng` nullable `*float64`, sin backfill — `null` = no seteada). Shape, validación y contratos verificados contra el código (detalles frontend: `docs/FRONTEND_IMPACTO_INSTANCIACION.md` §14).

- **Aceptan lat/lng (solo si vienen, opcional):** registro de usuario (`POST /register`, DTOs de `domains/auth`), update de usuario (`PUT /users/{id}`, `domains/user`), creación de equipo (`POST /teams`, solo lat/lng de dirección) y update de dirección de equipo (`PUT /teams/{id}/address`, omitido = sin cambio). Las respuestas correspondientes los **devuelvan siempre, nullable sin `omitempty`** (`"lat": null` si no está seteado).
- **Validación de rango:** `lat` ∈ [-90, 90], `lng` ∈ [-180, 180]. Falla → `400` con message `"lat fuera de rango"` / `"lng fuera de rango"` (team vía sentinels `ErrInvalidTeamLat`/`ErrInvalidTeamLng`, mapeados por el controller a 400 en Create/UpdateAddress; solo se valida el campo que venga).
- **Charset de dirección relajado** (fix práctico de nombres reales tipo "Maipú-O'Connor, St."): los 4 regex de registro (`country`/`city`/`street`/`number`; `province` sin cambio) y los 5 de update admiten ahora **guion ASCII, punto, apóstrofe y coma** además de lo anterior. NO se admite U+2013 (guion tipográfico). Mensajes actualizados ("solo acepta letras, espacios, guiones, puntos, apóstrofes y comas" / con "números" en los campos alfanuméricos).
- Este change además migró las escrituras del calendario a batch (§9, "Escrituras y lecturas batch del calendario") — sin cambio de contratos.

### 8.14 Gamificación: rachas, logros, leaderboard y competencias (Gaps 30-34 — change `gamificacion-core`)

Mecánica de dominio del módulo de gamificación. Shapes JSON, códigos HTTP y frames WS: `docs/FRONTEND_IMPACTO_INSTANCIACION.md` §16; spec: `openspec/changes/gamificacion-core/`. **Toda la aritmética de fechas usa TZ fija `America/Argentina/Cordoba`** vía el helper `utils/gametime` (var global sobreescribible en tests, D1) — no `time.Now()` local del servidor.

#### Rachas (`GET /users/{id}/streaks`)

- Día "contable" = `group_calendar_days` con `kind='training'` de los grupos con **membresía activa** del corredor. Cada día trae dos estados: **estricta** (A: todas las runner sessions del día `finished`) y **flexible** (B: al menos una `finished`); valores `completed|failed|skipped|pending`. `skipped` = día sin training asignado, training sin instancia (no puede completarse nunca) o **previo al `date_start` de la membresía del corredor en ese grupo** (historia ajena, no corta). `pending` = solo el día de hoy.
- **La ventana de cálculo termina en AYER**: hoy nunca corta ni rompe una racha (queda `pending`). `current`/`best` se computan sobre TODO el histórico hasta ayer (best nunca es local a la ventana); el query `days` solo recorta el array de días.
- El GET es **siempre exacto**: recalcula fresco con 3 queries batch (memberships, días training, sesiones finished) y **no consulta** `gamification_streak_state`.
- Días previos a la membresía no cargan al histórico ni estiran su inicio: la racha se consolida desde el día de alta inclusive.

#### Triggers de racha y novedades (`gamification_unseen` / `gamification_streak_state`)

- El PATCH de runner session hacia `finished`/`interrupted` dispara post-commit un hook **async nil-safe** (D3): compara el current persistido en `gamification_streak_state` con el recálculo fresco (misma lógica del GET). Si una racha pasa de `> 0` a `0` (reset) o cruza un hito **10/20/50/100** hacia arriba (`old < hito && new >= hito`), inserta fila en `gamification_unseen` (section `streaks`). Un salto que pisa varios hitos es **una** novedad por racha afectada (máx 2 filas: estricta + flexible).
- `gamification_streak_state` SOLO alimenta el trigger; el GET nunca la lee. La **deriva** (punto rojo tarde o doble) es degradación aceptada (D14): el fallo del trigger se loguea sin romper la respuesta.
- El create `wip` y los writes del calendario **no** disparan el trigger.
- **Unseen/seen:** `gamification_unseen` modela "hay algo nuevo que ver" (section `streaks|achievements|competitions`, `team_id` solo en competitions). `POST /users/{id}/gamification/seen` borra filas de la sección (con `team_id` filtra por equipo; sin él, todas). `has_unseen` viaja embebido en el GET de cada sección (competitions lo filtra por team).

#### Logros (E2)

- Catálogo de **21 logros "once"** versionado en constants Go (`constants/achievements.go`, `AchievementCatalogVersion`), no en tabla: consistency 6 (first_session, streak_3..60), volume 4 (distance_10k/50k/100k, distance_42k_single), sessions 5 (5/25/50/100/200), gps 3, early_bird 1 (early_5), team 2 (team_first/team_10). Umbral único por fila; la familia es metadata de agrupación (escalera multi-threshold es regla futura).
- **Metadatos visuales del catálogo:** cada fila expone `icon_key` como clave semántica del logro (`icon_key == id` por invariante del catálogo, estable para la lógica de negocio) y `icon_name` como nombre exacto del glyph visual (`MaterialCommunityIcons` de `@expo/vector-icons`), listo para pasar a la prop `name` del componente. Ej.: `streak_7` → `icon_key: "streak_7"`, `icon_name: "fire"`. `icon_name` es solo presentación: no identifica al logro.
- Evaluadores por criterio con hooks **post-commit async nil-safe** en los controllers que registran hechos: `runner_session` (finished: count, rachas vía D2, early_N por `started_at < 08:00` Cordoba), `feedback` (SUM distance, MAX por instancia), `gps_points` (sesiones finished con puntos), `asistencia` (días distintos confirmados). Cada trigger re-evalúa solo su mapa.
- Desbloqueo **idempotente por PK compuesta** (`user_achievement_progress.user_id+achievement_id`): una vez, **sin revoke** (nunca se quita ni re-timestampa). Solo la primera inserción genera unseen y push best-effort (`/achievements`).
- `gamification_stamp` se crea vacía en E2: solo recibe emisiones de E4.

#### Leaderboard de team (E3)

- `GET /teams/{id}/leaderboard`: 6 métricas (distance SUM m, duration SUM ms, **pace = SUM duration/SUM distance del período — razón agregada, menor mejor, no promedio de ritmos**, peak_speed MAX km/h, sessions_count, attendance_count) × 5 períodos (week desde el lunes, month, year, custom con from/to, all), base "hoy" en TZ Cordoba. Columnas denormalizadas `workout_feedback.pace_sec_per_km`/`peak_speed_kph` (D6) alimentan las agregaciones de feedback: recompute idempotente al subir points, sin backfill y sin exponerse en el DTO de feedback.
- 1 query GROUP BY + batch de nombres/avatars (sin N+1). Solo corredores puntúan (el owner no genera fila).
- Desempates: métricas de feedback → menos entrenamientos contribuyentes; `sessions_count` → empezó antes; `attendance_count` → registró antes su última asistencia. Ranks compartidos a igual valor exacto, la siguiente posición saltea N.
- **Record solo con `period=all`**: el mejor valor histórico del team — para `pace` es el **mínimo** (mejor ritmo), para el resto el máximo. `achieved_at` = session_date de la fila que alcanzó el valor (a empate, la más reciente; en métricas SUM, la última fila contribuyente).

#### Competencias (E4)

- Modelo: `competition` (+`competition_participant`/`competition_winner`, PKs compuestas) y `runner_session.competition_id` **FK opaca** nullable (BIGINT > 0, sin constraint — patrón `attendances.training_session_id`).
- Estados: `pending_approval → active` (approve del owner) | `rejected` (reject con reason opcional); `active → finished` (cierre). El creador corredor propone (`pending_approval`), el creador entrenador (owner) crea `active` directo. `cancel`: solo el creador corredor sobre `pending`, borrado físico con participantes. El trainer no compite (no puede ser participante).
- **Intentos tagueados:** `POST /session-instances/:id/runner` acepta `competition_id` opcional; valida active + participante + ventana `[start_at, end_at]` al crear (400 si falla). Sin el campo, byte-idéntico.
- **Cierre SIEMPRE manual** (owner/creador; no hay cron de auto-cierre — deuda documentada): solo sobre `active` y con la ventana terminada si hay `end_at`. Winners al cerrar: `metric` = mejor valor del acumulado en la ventana (para `pace` el menor) con **empate exacto = todos ganan**; `route` = mejor % de match con tie-break menor duración (duración exacta igual = todos ganan). Sin intentos → finished sin winner.
- **Route matching (D10):** `route_geojson` (LineString) se samplea a pasos fijos de **~40 m** por segmento (`utils/routematch`); match % = fracción de samples dentro de `acceptance_radius_meters` de cualquier punto GPS del intento (**Haversine** en Go). Sin GPS → 0. Sin umbral mínimo. Corre solo en close y en el detalle on-demand (nunca por WS).
- Efectos del cierre (misma transacción): stamps type `competition` a los ganadores (`source_name "Competencia N"`), unseen section `competitions` con `team_id` para **todos** los participantes, push best-effort, y `control:competition_finished` por los canales de los intentos registrados (solo si hay).

#### Competencias de ruta: instancia sintética + intake de intentos (change `competencias-ruta-intake`)

- **La ruta se valida en el alta** (ya no solo estructural): `route_geojson` debe parsear como LineString (`400` "la ruta GeoJSON no es válida"), máximo **500 vértices** (`400` "la ruta admite hasta 500 puntos") y longitud Haversine total **≤ 100 km** (`400` "la ruta no puede superar los 100 km" — `routematch.LineStringLength` sobre los vértices crudos). `acceptance_radius_meters` es **requerido** con rango **[5, 500]** (`400` "el radio de aceptación debe estar entre 5 y 500 metros"), sin default backend-mandado (el front sugiere 50). La ruta es **inmutable post-create**: no hay edición, cambiarla = crear competencia nueva. Un GeoJSON inválido ya no devuelve `500` en el close: el close sobre una competencia creada siempre tiene ruta confiable.
- **Instancia sintética compartida (D1):** al crear la competencia route, la MISMA transacción del create crea una `session_instance` nueva ("Competencia ruta N", description "Instancia sintética de la competencia de ruta", `source_session_id` NULL, **sin día de calendario**) + `exercise_instance` ("Corrida", kind `velocidad_distancia`, resto NULL) + link en `session_exercise_instances` (`role='main'`, repeat 1, rest 0). El id de la instancia queda en `competition.route_session_instance_id` (BIGINT nullable **sin FK** — solo en route; `NULL` en metric) y **viaja en `CompetitionResponse` como `session_instance_id` (Gap 35, 2026-10-20: `null` en metric)** — es lo que pide la pantalla de detalle de intento viejo para `GET /session-instances/:id/feedback`. Para N participantes hay **UNA sola instancia** (ver "Intentos múltiples" más abajo: los intentos 2+ crean instancias nuevas de intento; la compartida arbitra el intento 1).
- **Intake `POST /api/v1/competitions/{id}/attempts` (D2):** guards en orden, sin tocar la escritura: `404` inexistente → `400` "solo las competencias de ruta admiten intentos" (`type != route`) → `400` "la competencia no está activa" (`status != active`) → `403` no participante (`IsParticipant` sobre `competition_participant`) → `400` doble intento (pre-check `count runner_session WHERE competition_id + athlete_user_id` **de cualquier status**; desde el Gap 36 el guard "doble intento" fue reemplazado por el límite de intentos — ver "Intentos múltiples" más abajo; el `ON CONFLICT DO NOTHING` queda solo como respaldo físico del intento 1). El insert es directo `runner_session {session_instance_id: instancia sintética, status='wip', competition_id}` **sin gate presencial** (la instancia no tiene día/grupo que abrir) y **sin ventana temporal** (route no usa `[start_at, end_at]`). Cualquier error de service mapea con mensajes genéricos sin leak ("error al registrar el intento"); los errores de negocio (400/403) viajan wrapped. Respuesta `201` con `{message: "intento registrado", data: <RunnerSessionResponse>}`.
- **El finish del intento no cambia**: sigue `PATCH /session-instances/:id/runner` — el feedback (y sus puntos GPS en `workout_feedback_points`) se ancla a la instancia sintética vía `assigned_session_id`/`assigned_exercise_id`, heredando el flujo pre-start → live → resultado sin infraestructura nueva; `routeAttempts` del close lista los runner sessions taggeados (cualquier status) y computa el matching reutilizando `SampleRoute`/`MatchRatio` de §8.14.
- **Cierre route sin guard de ventana (D3):** el guard "end_at ya pasado → 400" ahora es **metric-only**; route se cierra cuando el creador/owner decide (la ventana temporal no aplica a ruta). El resto del Close queda byte-idéntico.
- **WS sin canal nuevo (D6):** los frames de competencia reutilizan el canal **común** `session:{route_session_instance_id}` — `update:competition_progress` al terminar cada intento, `control:competition_finished` al cerrar. Sin broadcast en vivo durante el intento `wip` (leaderboard mid-attempt = deuda).

#### Intentos múltiples en competencias de ruta (Gap 36, change `competencias-ruta-intentos-multiples`, 2026-10-22)

Reemplaza el "un intento por atleta" del intake de arriba. Decisiones cerradas con el frontend (D1-D8 en `openspec/changes/competencias-ruta-intentos-multiples/design.md`); contratos frontend: `docs/FRONTEND_IMPACTO_INSTANCIACION.md` §19.

- **Límite opcional de intentos:** `competitions.max_attempts` (BIGINT nullable, solo route, entra por AutoMigrate). Se declara en el create (`max_attempts` entero ≥ 1, sin tope; `0`/negativo/no-entero → `400`; en metric el campo da `400`), es **inmutable post-create** y `NULL` = sin límite.
- **Instancia de intento por intento (D2):** `CreateAttemptSession` corre en UNA transacción: `SELECT FOR UPDATE` de la fila de competencia (serializa concurrentes), COUNT de runner sessions con `competition_id` + atleta (cualquier status — un intento `wip`/`interrupted` consume turno y no hay reset), y si count >= max_attempts → error de límite ("llegaste al límite de intentos de esta competencia"). **Intento 1** (count == 0) ancla sobre la instancia compartida de arriba (semántica intake intacta, `ON CONFLICT DO NOTHING` como respaldo físico); **intentos 2+** crean una `session_instance` NUEVA con name `"Competencia ruta N (intento M)"` (M = count+1) + su `exercise_instance` "Corrida" (velocidad_distancia, link main/repeat 1/rest 0), y anclan ahí. Cualquier fallo → rollback total (sin instancia huérfana). La respuesta 201 viaja con el `session_instance_id` de la instancia del intento.
- **Autorización del intento (D3):** la 3ª rama de `HasInstanceAccess` gana un `OR EXISTS` — el **atleta dueño** del runner session tagueado (cualquier status) accede a la instancia de su intento; la instancia compartida del intento 1 sigue autorizando a todos los participantes por el ancla. Sin filtro de status del intento; singular (`HasInstanceAccess`) y batch (`hasAccessBatchCompetitionSQL`) espejo idéntico.
- **`GET /competitions/{id}/attempts` (D4):** guard `404` → `403` miembro-u-owner del team; default atleta = caller, `?athlete_user_id=` consulta los de otro miembro; atleta no-participante → lista vacía. `ListAttemptsByCompetitionAndAthlete` con ORDER BY id ASC (cronológico = número de intento); `distance_meters` = SUM del feedback activo sobre la instancia (null sin feedback), `compliance_ratio` on-demand solo en finished, `duration_ms` = end-start server-side.
- **Progreso y winners por mejor intento (D5):** `bestAttemptByAthlete` reduce por atleta al intento con máximo compliance_ratio, empate intra-atleta → menor duration_ms; única fuente de verdad para el `progress` del detalle (shape route nuevo `{user_id, compliance_ratio, duration_ms, session_instance_id}`; participante sin intentos = tres nulls) y para el branch route de `computeWinners` (mayor pct → menor duración → empate exacto entre atletas = todos ganan; un atleta nunca duplica). Progress/winner de metric byte-idénticos.
- **Campos caller-scoped (D7):** `CompetitionResponse` agrega `max_attempts`, `attempts_used` (intentos del caller; 0 si participante sin intentos; null si no route o no participa) y `can_attempt` (bool SIEMPRE presente; true solo route + active + participante + límite no cumplido), llenados en detalle/listado/Create y mutaciones vía batch `CountAttemptsByCompetitionAndAthlete`. `winner_user_ids` final ordenado user_id ASC determinista.
- **Cancel/reject solo-pending:** limpian **única y exclusivamente la instancia compartida** (deleteSyntheticRouteInstance) — para entonces no hubo intentos (solo existen en `active`); post-close no queda nada por limpiar: las instancias de intento 2+ viven como cualquier instancia de sesión con su feedback.

### 8.15 Pagos: ownership de consulta y firma HMAC de webhooks (change `optimizaciones-y-seguridad-api`)

Endurecimiento del módulo de pagos. Contratos frontend: `docs/FRONTEND_IMPACTO_INSTANCIACION.md` §18.

#### Ownership de `GET /payments/:id` y `GET /payments/mp/:id`

- Ambos endpoints de consulta exigen que el caller sea **parte del pago**: el dueño del pago (`payment.user_id`, o — fuente real del pagador — el dueño de la cuota vía `installment.user_id`, ya que `payment.user_id` no siempre es el pagador) o el vendedor (`payment.seller_user_id`). Cualquier otro usuario autenticado → `404` `"Pago no encontrado"` (**no 403**: no se confirma la existencia del recurso a un ajeno).
- `GET /payments/mp/:id` resuelve el pago local **antes** de llamar a Mercado Pago (por `payment_id`, con fallback a `external_reference` para pagos legacy; solo cuenta si el `payment_id` local coincide exactamente) y aplica el mismo guard: ajeno o inexistente → `404` con **cero llamadas HTTP a MP**.
- El polling del pagador no cambia: su ownership viaja por la cuota (`installment.user_id`) — un pago de team_subscription lo ve el corredor que paga aunque el `user_id` del pago no sea el suyo.

#### Firma HMAC de los webhooks de MP

Ambos webhooks (`POST /api/v1/payments/webhook` y `POST /api/v1/mercadopago/webhook/connect`) validan la firma HMAC-SHA256 que MP manda en `X-Signature` (`ts=...,v1=...`), vía el SDK oficial (`mercadopago/sdk-go/pkg/webhook`): recalcula el HMAC del manifest `id:<data.id>;request-id:<X-Request-Id>;ts:<ts>` con el secret y compara en tiempo constante. En el webhook de deauth el id firmado es el `user_id` del payload (no hay `data.id` de pago).

- **Activación gradual:** con `MERCADOPAGO_WEBHOOK_SECRET` seteado, firma inválida/faltante → `401` (`apierror.APIError` code "Unauthorized", message "Firma de webhook inválida", sin leak del motivo del rechazo). Con el secret **sin configurar** → comportamiento anterior (acepta sin validar) + warning en el log una vez por proceso — permite cargar el secret en el panel de MP sin ventana de rechazos. Los `200` de procesamiento no cambian.
- De `X-Signature` se loguea presencia/longitud, nunca el valor.
- Sin tolerancia temporal configurada (`WithTolerance` del SDK no se usa): un replay dentro de la validez de la firma no se bloquea — deuda documentada en `docs/DEUDA_TECNICA_Y_PENDIENTES.md`.

### 8.16 Comparación planificado vs realizado (Gap 35 — change `comparacion-planificado-realizado`)

Cruza lo que planificó el entrenador con lo que registró el corredor. Contrato completo en `openspec/changes/comparacion-planificado-realizado/design.md`.

- **Detalle:** `GET /activities/comparison/{sessionInstanceId}`. Por cada `session_exercise_instance`, en el orden de la sesión: el objetivo de su `exercise_instance` (`minutes`, `distance_m`, `speed_kph`, `kind`, `intensity`) y una fila por serie planificada (`repeat_count`, mínimo 1) con lo registrado en `workout_feedback` (`assigned_exercise_id = exercise_instances.id`). Las series registradas de más vuelven con `extra = true` y no suman al cumplimiento.
- **Lista:** `GET /activities/comparison?date_from&date_to`. Los días `training` del rango de los grupos donde el atleta era miembro **en esa fecha** (`date_start`, `date_end` y `deleted_at` comparados contra la fecha del día, no contra hoy), más las sesiones con feedback del atleta que no salieron por esa regla. Una sesión planificada sin registros entra con 0% y estado `none`. El promedio del rango (`avg_compliance_pct`) toma las sesiones de días anteriores a hoy y las de hoy ya terminadas: una de hoy sin terminar se lista con `counts_for_average = false` y no lo baja (D9).
- **Cumplimiento:** por serie, con tope de 100%. Con minutos: duración (activa si existe) sobre `minutes · 60000`; si no, distancia sobre `distance_m`; sin objetivo, 100% si se completó. Salteada o sin registro: 0%. Ejercicio y sesión: promedio de sus series planificadas, a 1 decimal.
- **Normalización:** se ignora el feedback borrado, los ejercicios con alguna serie 0 se pasan a base 1, y si una serie tiene filas del atleta y del entrenador gana la del atleta (si no, la más reciente).
- **Acceso:** el detalle propio usa `HasInstanceAccess`. Para otro atleta, el usuario tiene que ser dueño del equipo de la sesión (por el día o por el feedback) y el atleta tener acceso; en la lista, `team_id` es obligatorio y el atleta tiene que ser integrante.
- **Rango:** obligatorio, de 366 días como máximo y sin pasar de hoy en hora argentina.


### 8.17 Estado de cuota batch por equipo (Gap 41 — change `gap-41-team-subscriptions-batch`)

`GET /api/v1/teams/{id}/subscriptions` — owner del equipo o `team_user` activo con `role_in_team='entrenador'` (403 el resto; 404 equipo inexistente). Devuelve `team_id`, `membership_fee` y `members` con los corredores activos; cada ítem trae `user_id`, `status`, `subscription_status`, `has_debt`, `init_amount` y `paid_installments`.

- `status`: `active` (al día o equipo gratis), `overdue` (deuda) o `first_payment_pending` (primer pago pendiente sin deuda).
- `subscription_status`: valor crudo de la membresía (`active`/`first_payment_pending`; vacío legado → `active`).
- `has_debt`: cuota pendiente vencida o ciclo de membresía vencido; `false` en equipos gratis.
- Solo corredores activos, sin owner/entrenadores; `members` vacío es `[]`. Las cuotas pendientes se leen en una sola consulta batch (`FindPendingByTeam`), sin N+1.


## 9. Detalles de implementación relevantes

- **Timezone:** los días del calendario son fechas de pared argentinas. Para guards de escritura, calcular "hoy" con `gametime.DateOnly(now)` (`America/Argentina/Cordoba`), no con la zona horaria del host ni con `time.Now().Truncate(24*time.Hour)`. Así, por ejemplo, a las 23:30 de Argentina el backend no trata como pasado el día siguiente UTC.
- **`default_time_from`/`default_time_to`/`presencial_time_from`/`presencial_time_to` viajan como string `"HH:MM"`** en JSON, se parsean con `time.Parse("15:04", ...)` al guardar (queda tagueado UTC, fecha `0000-01-01`) — la columna Postgres real es `timestamptz`, no `time` (GORM no aplica `type:time` para este dialecto, se mantiene timestamptz a propósito, ver el punto siguiente). `to` debe ser posterior a `from` (`422` si no).
- **Horarios presenciales:** `default_time_from`/`default_time_to`/`presencial_time_from`/`presencial_time_to` viajan como string `HH:MM` y se persisten como wall-clock UTC por convención. Al leerlos para exponerlos o comparar horarios de sesión, normalizar con `.UTC()` antes de `.Hour()/.Minute()/.Format(...)`; nunca confiar en `.Location()` del valor que devuelve Postgres. El guard de cierre del día ya no usa `presencial_time_from`: el día actual entero queda abierto hasta medianoche argentina.
- **`Location{lat,lng,label?}`** (paquete `trainingplan`) es compartida entre `PlanDay.default_location` y `GroupCalendarDay.presencial_location` — se persiste como `jsonb` vía marshal/unmarshal manual en el service, no hay tipo custom de GORM.
- **Transacciones:** siempre se instancian DAOs *nuevos* atados al `*gorm.DB` de la transacción (`daos.NewXDao(tx)`) — nunca se pasa `tx` a una instancia de DAO ya creada, este patrón de DAO no lo soporta.
- **`Stamp`/`Bulk`/`Shift`** escriben múltiples filas dentro de una única transacción — si falla la fila N, ninguna de las N-1 anteriores queda aplicada.
- **Vistas de calendario en batch (change `optimizaciones-calendario-y-indices`):** GetRange/Stamp/Bulk/Shift/MemberCalendar/AdministeredCalendar construyen sus respuestas con `toCalendarDayResponses`, que resuelve las instancias embebidas en 3 queries batch (`FindByIDs` de instancias + links + ejercicios) en vez de una query por fila; team Search y CalendarSummary resuelven owners/miembros/nombres de grupo en queries por colección. Índices en las tablas calientes (`group_users.group_id`/`user_id`, `team_users.team_id`/`user_id`, `session_exercise_instances.session_instance_id`/`exercise_instance_id`, `workout_feedback_points.feedback_id`). Sin cambio de contrato ni de shapes — `UpsertDay` y callers de fila única siguen su mapping original.
- **Escrituras y lecturas batch del calendario (change `latlng-optimizaciones-y-endurecimiento`):** las escrituras del dominio dejaron de hacer 1 query por fila — el número de round-trips es **constante**, no crece con la cantidad de días. En cada caso la respuesta/errores quedaron idénticos (sin cambio de contratos): `UpsertMany` de días (1 `INSERT` multi-fila `ON CONFLICT (group_id,date) DO UPDATE`, con el CASE de limpieza presencial del Gap 26 en SQL — `UpsertDay` de fila única intacto); instanciación por día del stamp/bulk (inserts multi-fila de `session_instances`/`exercise_instances` con `RETURNING` + links resueltos con `IN` al catálogo); `Stamp` = 16 queries fijas ingrese 4 o 30 días (guad de lectura de todas las fechas en 1 query + evaluación en memoria, mensajes/all-or-nothing idénticos); `deleteSupersededInstances` batch (protección por feedback de sesión o de cualquier ejercicio, §8.4 semántica intacta); bulk-clear completo = 11 queries fijas (1 read `IN` + guards en memoria + 1 delete + supersede batch); detección de colisiones de `AdministeredCalendar` in-memory sobre las filas del rango (3 queries fijas para todo el rango, antes 3 por fecha colisionante); listados de invitaciones en batch (`ListPendingInvitationsForUser` 3 queries, listado del team 4 queries — antes +1..2 users y +1 seller connection por invitación; `can_receive_payments` hoy se resuelve con 1 query de `seller_connections` para todo el listado). Residual conocido: la detección de colisiones presencial en stamp/bulk sigue 1 query por fecha con día presencial (para lotes asincrónicos cero queries extra).

## 10. Tabla de errores por dominio

### Exercise (`mapExerciseError`)
| Error | HTTP |
|---|---|
| no encontrado | 404 |
| kind inválido | 400 |
| intensity inválido | 400 |
| muscle_group inválido | 400 |
| no autorizado | 403 |

### Session (`mapSessionError`)
| Error | HTTP |
|---|---|
| sesión no encontrada | 404 |
| falta ejercicio de algún rol | 422 |
| role inválido | 422 |
| ejercicio referenciado no encontrado | 422 |
| no autorizado | 403 |

### TrainingPlan (`mapTrainingPlanError`)
| Error | HTTP |
|---|---|
| plan no encontrado | 404 |
| cantidad de días fuera de 2..31 | 422 |
| sequence_no inválido | 422 |
| kind de día inválido | 422 |
| combinación de campos inválida | 422 |
| session_id referenciado no encontrado | 422 |
| default_time_from/default_time_to formato inválido | 422 |
| default_time_to no posterior a default_time_from | 422 |
| no autorizado | 403 |

### Calendar (`mapCalendarError`)
| Error | HTTP |
|---|---|
| grupo no encontrado | 404 |
| plan no encontrado | 404 |
| no autorizado | 403 |
| plan no pertenece al dueño del grupo | 403 |
| kind inválido | 422 |
| combinación de campos inválida | 422 |
| transición de cancelación inválida | 422 |
| sesión referenciada no encontrada | 422 |
| día cerrado (asignar/reasignar/borrar/correr contenido) | 422 — en lote, el message lista las fechas en conflicto |
| training sin `session_id` y sin instancia previa que conservar | 422 (individual: combinación de campos; lote: el message lista las fechas sin instancia, all-or-nothing) |
| presencial_time_from/presencial_time_to formato inválido | 422 |
| presencial_time_to no posterior a presencial_time_from | 422 |
| conflicto de fechas en stamp | 409 |
| colisión de fechas en shift | 409 |
| colisión presencial con otro equipo (cross-team) | 409 — body `{message, conflicts}` (§8.7), no el string plano; en stamp `force` no la bypasea |
| no podés consultar datos de otro usuario | 403 (chequeado en el controller, no en el service) |
