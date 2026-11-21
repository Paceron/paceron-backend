# Design

## Context

Ver `proposal.md` para la motivación y el alcance completo. Este diseño es la traducción al
backend de las secciones §6 a §9 de la spec de diseño escrita en `paceron-frontend`
(`docs/superpowers/specs/2026-11-21-multi-assignment-per-day-design.md`), que es la autoridad
sobre el cambio completo (incluye además la parte de frontend, fuera del alcance de este repo).

Hoy `group_calendar_days` tiene `UNIQUE(group_id, date)` y las rutas de escritura
(`PUT`/`DELETE /groups/{id}/calendar/{date}`) direccionan por fecha porque esa unicidad lo
garantiza: siempre hay como máximo una fila que identificar. `plan_days` tiene la misma forma,
direccionado por `(plan_id, sequence_no)`.

## Goals / Non-Goals

**Goals:**

- Un grupo puede tener N asignaciones en una misma fecha, de tipos distintos.
- Un día de un plan puede tener N actividades, de tipos distintos.
- Dentro de un mismo grupo, dos presenciales no pueden superponerse en horario (rechazo duro).
- El horario deja de depender de `is_presencial`.
- `rest` desaparece como valor de enum y como fila almacenada.
- El contrato de escritura pasa a direccionar por id de asignación, no por fecha.

**Non-Goals:**

- No se cambia el criterio de día cerrado, solo la granularidad sobre la que se evalúa.
- No se agrega colisión bloqueante cross-equipo con dueños distintos.
- No se agrega recurrencia, auditoría, ni versión histórica de asignaciones.
- No se toca el módulo de sesión en vivo, feedback, asistencia ni dashboard — cuelgan de
  `session_instance_id`, que no se mueve de la asignación.

## Decisions

### D1 — Asignación como fila propia, direccionada por id (enfoque elegido)

Se consideraron tres enfoques:

**A — Asignación como fila propia, direccionada por id.** Se cae `UNIQUE(group_id, date)`; la
tabla pasa a ser una lista plana de asignaciones, cada una con su `id`. Las rutas de escritura
dejan de ir por fecha y van por id de asignación. `plan_days`/`plan_activities` igual: N filas por
`sequence_no`.

**B — Día contenedor + hijos.** Una tabla de día (una fila por grupo+fecha, con metadata del día)
y una tabla de asignaciones colgando.

**C — Una fila por día con las asignaciones en un `jsonb`.** Migración casi nula; el `PUT` sigue
yendo por fecha (se manda el día completo).

**Elegido: A.**

**C se descarta** por tres razones concretas: `session_instance_id` es una FK real que
`workout_feedback`, `runner_sessions` y la asistencia ya referencian — dentro de un `jsonb` no hay
a dónde apuntar; el horario no se puede indexar, así que la detección de superposición pasaría a
ser un scan en memoria; y dos ediciones del mismo día se pisan entre sí porque el `PUT` manda el
día entero.

**B se descarta** porque hoy el contenedor no tiene qué guardar. La única metadata de día
candidata era un "descanso explícito", y la decisión de producto es justamente que descanso no es
un dato (ver D4). Dos tablas y un join de más para una fila sin columnas propias.

**A se elige** porque además de ser el modelo correcto, el consumidor (frontend) ya trata un día
como lista de asignaciones en sus vistas agregadas — lo nuevo es N dentro de un grupo, no N por
día en general.

El costo de A, que se asume: rompe el contrato de escritura. `PUT`/`DELETE
/groups/{id}/calendar/{date}` dejan de alcanzar para direccionar una asignación puntual; no hay
convivencia con las rutas viejas.

### D2 — Modelo de datos

**`group_assignments` (renombre de `group_calendar_days`):**

| Columna | Tipo | Null | Notas |
|---|---|---|---|
| `id` | bigint PK | no | ya existe |
| `group_id` | bigint FK → group | no | `ON DELETE CASCADE` |
| `date` | date | no | **se cae `UNIQUE(group_id, date)`**; queda índice no único `(group_id, date)` |
| `kind` | enum | no | `training` \| `other` \| `cancelled`. **`rest` eliminado** |
| `other_name` | varchar | sí | obligatorio si `kind='other'` |
| `session_instance_id` | bigint FK | sí | obligatorio al crear con `kind='training'`; se conserva al pasar a `cancelled` |
| `cancelled_reason` | text | sí | obligatorio si `kind='cancelled'` |
| `is_presencial` | boolean | no | default `false` |
| `time_from` | timestamptz (ver nota) | sí | **renombre de `presencial_time_from`**; ya no depende de `is_presencial` |
| `time_to` | timestamptz (ver nota) | sí | **renombre de `presencial_time_to`**; ídem |
| `location` | jsonb | sí | **renombre de `presencial_location`**; `{lat, lng, label?}`; obligatorio si `is_presencial` |
| `presencial_opened_at` / `presencial_closed_at` | timestamp | sí | conservan nombre y prefijo: son exclusivos de la presencialidad en vivo (Gap 26 del frontend), sin cambio de semántica |
| `position` | smallint | no | orden dentro del día entre las asignaciones **sin horario** |
| `source_plan_id` | bigint FK → training_plan | sí | informativo, `ON DELETE SET NULL`, sin cambios |

> **Nota sobre `time_from`/`time_to` — el renombre es SOLO de nombre, nunca de tipo.** No son
> columnas `time` de Postgres: son `timestamptz`. Verificado en
> `cmd/api/domains/dbs/group_calendar_day.go`, donde `PresencialTimeFrom`/`PresencialTimeTo` son
> `*time.Time` sin ningún tag `type:` (GORM los mapea a `timestamptz`), y el comentario del modelo
> lo dice textual: *"horarios sueltos (sin fecha real) persistidos como timestamptz con fecha
> 0000-01-01"*, con el caveat de que Postgres devuelve el valor convertido al TimeZone de la sesión
> y el driver lo escanea en `time.Local`, así que **siempre** se escriben y se leen en UTC por
> convención (nunca confiar en `.Location()` del valor leído; llamar `.UTC()` antes de leer
> `Hour()`/`Minute()`). La migración va con `ALTER TABLE ... RENAME COLUMN` y **nada más**: un
> `ALTER COLUMN ... TYPE time` truncaría el componente de fecha, destruiría el centinela
> `0000-01-01` del que depende el modelo y sería pérdida de datos silenciosa. El comentario del
> caveat de UTC se preserva palabra por palabra al renombrar los campos.

Índice adicional para la detección de superposición: `(group_id, date, is_presencial)`.

**`plan_activities` (renombre de `plan_days`):**

| Columna | Tipo | Null | Notas |
|---|---|---|---|
| `id` | bigint PK | no | nuevo — hoy `plan_days` se direcciona por `(plan_id, sequence_no)` |
| `plan_id` | bigint FK | no | `ON DELETE CASCADE` |
| `sequence_no` | smallint | no | 1..`day_count`. **Ya no es único por plan** |
| `position` | smallint | no | orden dentro del slot |
| `kind` | enum | no | `training` \| `other`. Sin `rest` y sin `cancelled` (no hay nada que cancelar en una plantilla) |
| `other_name` | varchar | sí | obligatorio si `kind='other'` |
| `session_id` | bigint FK → session | sí | obligatorio si `kind='training'`; referencia viva al catálogo |
| `default_presencial` | boolean | no | |
| `default_time_from` / `default_time_to` | timestamptz (ver nota) | sí | mismas reglas que `group_assignments.time_from/to` — ya no gateadas por `default_presencial`. **Conservan su nombre**: el prefijo `default_` no miente, siguen siendo los valores que el stamp copia |
| `default_location` | jsonb | sí | obligatorio si `default_presencial` |

> **Misma nota de tipo que arriba.** `DefaultTimeFrom`/`DefaultTimeTo` son `*time.Time` sin tag
> `type:` en `cmd/api/domains/dbs/plan_day.go`, y su comentario remite explícitamente al mismo
> caveat: *"mismo caveat de UTC que `GroupCalendarDay.PresencialTimeFrom/To` — siempre leer con
> `.UTC()` antes de extraer `Hour()`/`Minute()`"*. Estas tres columnas **no se renombran** en esta
> migración, así que no hay ni un `RENAME COLUMN` que las toque; tampoco un cambio de tipo.

`UNIQUE(plan_id, sequence_no, position)`.

**`training_plans` gana `day_count` smallint (2..31), autoritativo y mandado por el cliente.** Hoy
la cantidad de días se deriva de las filas (`sequence_no` cubre `1..N` sin huecos). Con slots que
pueden quedar vacíos eso deja de funcionar: un plan de 7 días con los días 3 y 6 vacíos tiene
filas solo para 5 `sequence_no`. Sin `day_count` explícito el plan se "acortaría" solo al vaciar
el último día.

**Nombre de tabla y modelo — parte del cambio, no cosmética.** El nombre `GroupCalendarDay`
afirma la invariante uno-por-día que este cambio elimina; dejarlo garantiza que alguien asuma esa
invariante leyendo el modelo dentro de seis meses. El renombre entra en la misma PR, incluidos los
scripts de seed/demo: `group_calendar_days` aparece en ~112 archivos Go, incluidos 10 DAOs que no
son de calendario (dashboard, leaderboard, achievements, KPIs del home del entrenador, asistencia,
comparación de actividades) y toda la familia de scripts de seed/demo
(`seed_dashboard.go`, `seed_runner1.go`, `delete_training_data.go`, los que usa `make
demo-reset`/`restore`). Esos scripts necesitan además **generar** al menos un día con 3
asignaciones y uno con una cancelada — si solo compilan, nadie ve el caso nuevo en el demo.

Se evaluó no renombrar los tres campos de horario (dejarlos con el prefijo `presencial_` aunque
ahora apliquen a asíncronas) para ahorrar ese barrido, y se descartó: el radio de explosión ya
está pagado por el renombre de tabla en la misma PR, y un campo `presencial_time_from` usado en
una asignación no presencial es exactamente la clase de nombre que miente.

`AutoMigrate` **no renombra columnas ni tablas**: cada renombre va con su `ALTER TABLE ... RENAME`
explícito, **antes** de que GORM vea el struct nuevo — si no, agrega la columna/tabla nueva vacía
y deja los datos en la vieja, sin ningún error.

### D3 — Horario desacoplado de la presencialidad

`time_from`/`time_to` pasan a ser válidos para cualquier `kind` y cualquier valor de
`is_presencial`. Reglas:

- O vienen los dos o ninguno. Uno solo → `422`.
- Si vienen los dos, `time_to > time_from` estricto. Igual → `422`. Sin ventanas que cruzan la
  medianoche: una asignación vive dentro de su `date`.
- Si `is_presencial = true`, los dos son obligatorios (comportamiento de hoy) y `location`
  también.
- Si `is_presencial = false`, los dos son opcionales. Sin ellos la asignación es "en algún
  momento del día".

**`is_presencial` tampoco sigue gateado por `kind`.** Pasa a valer también para `other` — una
charla presencial a las 19 en el club es presencial en todo sentido útil. `cancelled` hereda lo
que tenía la asignación antes de cancelarse y no se edita.

Consecuencia directa en la validación: **el rechazo duro de D5 mira `is_presencial`, no `kind`.**
Una charla presencial 19:00–20:00 y un entrenamiento presencial 19:30–20:30 del mismo grupo
colisionan y se rechazan — la restricción es física (el cuerpo del corredor en un lugar), y no le
importa de qué tipo sea la actividad que lo tiene ocupado.

### D4 — Qué pasa con `rest`

El valor `rest` **se elimina** del enum y de la base. La migración es
`DELETE FROM group_calendar_days WHERE kind = 'rest'` y el equivalente en `plan_days`: una fila
`rest` no tiene contenido propio (no hay sesión, no hay nombre, no hay horario), así que no se
pierde nada al borrarla. Un día/slot sin filas es un día de descanso.

Se evaluó guardar la fila `rest` como marcador explícito y se descartó: tendría exactamente la
misma pinta que un día vacío para cualquier consumidor, y a cambio cada uno (conteos del mes,
"¿este día tiene contenido?", el guard de día cerrado, el stamp) tendría que tratar dos estados
como uno.

### D5 — Superposición presencial intra-grupo, nueva y bloqueante

`POST`/`PUT`/`bulk`/`stamp`/`shift` rechazan con `409 {"message": "...", "conflicts": [...]}`
cuando la asignación que queda `is_presencial=true` se superpone en horario con otra presencial
**del mismo grupo en la misma fecha**. Sin `force` que lo salve.

- Intervalos **medio abiertos**: `[from, to)`. Una que termina 19:00 y otra que arranca 19:00 no
  colisionan. Mismo criterio que el guard cross-equipo ya existente (`presencialRangesOverlap`),
  no se inventa uno nuevo.
- `kind='cancelled'` **nunca participa**, ni como origen ni como víctima.
- Una asignación no colisiona consigo misma: el `PUT` excluye su propio `id` del conjunto
  consultado.
- Entre asíncronas, o entre una asíncrona y una presencial, **no se chequea nunca**: una
  asíncrona no implica estar en un lugar físico en un momento dado.

**La convención de error de este dominio se mantiene**: `{"message": "..."}` vía
`respondCatalogError` (`cmd/api/controllers/catalog_common.go`), no el `apierror.APIError`
SCREAMING_SNAKE del resto del backend. El `409` nuevo de superposición intra-grupo sigue esa
convención.

### D6 — Colisión entre grupos: qué cambia y qué no

| Caso | Hoy | Ahora |
|---|---|---|
| Dos grupos del mismo equipo, mismo dueño | se guarda + `same_team_warnings` | sin cambios |
| Dos grupos de equipos distintos, mismo dueño | `409` duro, sin `force` | sin cambios |
| Dos grupos de equipos distintos, dueños distintos, con un corredor en los dos | no se chequea | aviso de lectura, no bloqueo |

El tercer caso no puede ser bloqueante al escribir: el entrenador del equipo A no tiene
visibilidad del calendario del equipo B, y bloquear le daría a la agenda de B poder de veto sobre
la de A por un conflicto que no es de ninguno de los dos, sino de un corredor en particular.

Se resuelve del lado de la lectura: `GET /users/{id}/member-calendar` suma
`presencial_collision: {type, conflicts: [...]}` en cada asignación presencial que se superpone
con otra presencial de otro grupo del mismo corredor. Es el mismo campo y shape que
`administered-calendar` ya devuelve — se replica (`detectPresencialCollisions`,
`calendar.PresencialCollision`), no se diseña de cero.

### D7 — Guard de día cerrado: no cambia de regla, sí de granularidad

Desde Gap 39 del frontend / PR #133 de este backend (`calendario-zona-referencia-y-bypass-edicion`),
un día está cerrado **solo si su fecha es estrictamente anterior a hoy en la zona de referencia
del producto**. Esa regla se mantiene tal cual — `isCalendarDayClosed` conserva firma e
implementación. Lo que cambia es sobre qué se evalúa:

- Para crear, editar o borrar **una** asignación: se evalúa su `date`. Nada más.
- Para las operaciones de día o de lote (`DELETE .../{date}`, `bulk`, `bulk-clear`, `stamp`,
  `shift`): se evalúa cada fecha afectada, igual que hoy, y el lote se rechaza completo listando
  las fechas cerradas.
- Única excepción, sin cambios: la transición a `kind='cancelled'`.

Como la fecha es lo único que define el cierre, no hace falta derivar un "cerrado" de día a partir
de N asignaciones.

### D8 — `bulk` pasa a ser aditivo

Hoy `bulk` escribe el mismo contenido en N fechas y pisa lo que haya. Con multi-asignación "pisar"
es ambiguo. Decisión: **`bulk` agrega una asignación a cada fecha listada y no toca lo que ya
está.** Reemplazar es `bulk-clear` + `bulk`, dos acciones explícitas. All-or-nothing se mantiene:
si alguna fecha falla validación (superposición intra-grupo, colisión cross-equipo, día cerrado),
no se escribe ninguna, y el `409`/`422` lista todas las fechas conflictivas.

### D9 — `stamp`: `force` precisado, `sequence_no` vacío no es conflicto

Sin cambios de shape (`{plan_id, start_date, force?, exclude_dates?}`). Precisiones:

- El conflicto que dispara `409` sigue siendo "esta fecha ya tiene contenido", ahora definido como
  "tiene al menos una asignación".
- `force: true` significa **vaciar el día y escribir el del plan**, no fusionar. Fusionar dejaría
  al entrenador con duplicados silenciosos cada vez que reestampa un plan corregido.
- Un `sequence_no` vacío en el plan produce **cero filas** para esa fecha. Esa fecha no cuenta
  como conflicto y **no se vacía con `force`**: el plan no dice nada sobre ese día.

### D10 — Orden dentro del día y en los banners de "próxima sesión"

- Las asignaciones **con horario** se ordenan por `time_from`, y a horario igual por `position`.
- Las asignaciones **sin horario** se ordenan solo por `position`, y van siempre antes que las que
  tienen horario en cualquier listado lineal.
- `position` se asigna en el `POST` como `max(position) + 1` dentro de `(group_id, date)`. No se
  expone un endpoint de reordenamiento.
- `NextSession`/`NextPresencialSession` pasan a ordenar por `date, time_from NULLS FIRST,
  position` (antes solo por fecha): una asignación sin horario es "en cualquier momento del día",
  así que se considera antes que una de las 18:00 del mismo día. El `ORDER BY` va en el DAO, no
  ordenando en memoria después del fetch.

### D11 — Rutas

| | Antes | Ahora |
|---|---|---|
| Listar | `GET /groups/{id}/calendar?from&to` | igual, puede devolver **varias** entradas con la misma `date` |
| Crear | `PUT /groups/{id}/calendar/{date}` | `POST /groups/{id}/calendar` → `201` |
| Editar | (el mismo `PUT`) | `PUT /groups/{id}/calendar/assignments/{assignmentId}` → `200` |
| Borrar una | — | `DELETE /groups/{id}/calendar/assignments/{assignmentId}` → `204` |
| Vaciar el día | `DELETE /groups/{id}/calendar/{date}` | **igual** — borra todas las asignaciones de esa fecha |
| Lote | `POST /groups/{id}/calendar/bulk` | igual ruta, semántica aditiva (D8) |
| Vaciar lote | `POST /groups/{id}/calendar/bulk-clear` | sin cambios |
| Stamp | `POST /groups/{id}/calendar/stamp` | igual, semántica de `force` precisada (D9) |
| Corrimiento | `POST /groups/{id}/calendar/shift` | sin cambios de shape |
| Agregadas | `GET /users/{id}/member-calendar`, `/administered-calendar` | mismo shape, N por fecha; `member-calendar` suma `presencial_collision` (D6) |

Permisos: sin cambios. Lectura para el entrenador dueño del grupo o cualquier corredor miembro;
toda escritura solo para el entrenador dueño.

El `POST` de creación lleva `date` en el body (no en la ruta): la fecha es un campo de la
asignación como cualquier otro. El orden de registro en las rutas importa:
`calendar/assignments/:assignmentId` va **antes** que `calendar/:date`, si no Gin matchea
`assignments` como si fuera una fecha.

El `PUT` **no** permite mover una asignación de fecha: para eso se borra y se crea. `session_id`
sigue siendo el id de catálogo y sigue instanciando al escribir, sin cambios; la respuesta sigue
embebiendo `session_instance`, nunca un `session_id` crudo. `KEEP_CURRENT_SESSION` del frontend
sigue valiendo. `kind='cancelled'` sigue siendo alcanzable solo desde `training`, y conserva la
instancia.

### D12 — Planes del catálogo: `days` anidado

Las rutas no cambian (`POST`/`PUT`/`GET /training-plans`, `POST /training-plans/{id}/clone`).
Cambia el shape de `days`, que pasa a ser anidado:

```json
{
  "name": "Base 4 semanas",
  "day_count": 7,
  "days": [
    { "sequence_no": 1, "activities": [
        { "position": 1, "kind": "training", "session_id": 12,
          "default_presencial": false, "default_time_from": "08:00", "default_time_to": "09:00" },
        { "position": 2, "kind": "training", "session_id": 31,
          "default_presencial": true, "default_time_from": "18:00", "default_time_to": "19:30",
          "default_location": { "lat": -31.4, "lng": -64.2, "label": "Pista municipal" } }
      ] },
    { "sequence_no": 3, "activities": [] }
  ]
}
```

- **Anidado y no plano** porque es la forma que ya tiene el estado del formulario del lado del
  frontend. Un array plano obligaría a reagrupar en los dos lados del cable.
- **`day_count` lo manda el cliente y es autoritativo.** El server valida `2..31` y que todo
  `sequence_no` caiga en `1..day_count`, pero no lo deriva de las filas.
- Los `sequence_no` **pueden tener huecos** (un día sin entrada en `days` es un día de descanso).
  Mandar el slot con `activities: []` y omitirlo son equivalentes.
- El `PUT` sigue siendo **set completo**: reemplaza todas las actividades del plan. No hay
  endpoints por actividad.

## Risks / Trade-offs

**[El renombre toca ~112 archivos Go, incluidos DAOs que no son de calendario]** → Es un costo
grande que se paga una sola vez, en la misma PR que el resto. La alternativa (no renombrar) deja
un nombre que miente sobre la invariante eliminada, que es peor a largo plazo. Mitigado con la
Tarea 2 del plan de implementación, que incluye explícitamente los DAOs no-calendario y los
scripts de seed.

**[`bulk` cambia de semántica de forma que rompe cualquier consumidor que asumiera "pisa"]** → El
único consumidor es el frontend de este mismo cambio, que se actualiza en paralelo. No hay
terceros.

**[Con `rest` eliminado, cualquier dato histórico con esa fila se borra sin posibilidad de
recuperarlo]** → No hay datos de producción reales en este dominio todavía (ver "No alcance" de
`proposal.md`). Si eso cambia antes de implementar, revisar el plan de migración antes de
ejecutar el `DELETE`.

**[El `409` de superposición intra-grupo puede bloquear una edición que no toca el horario]** → Es
exactamente el caso que hay que probar explícito: un `PUT` que edita la ubicación de una
presencial sin tocarle el horario no debe colisionar consigo misma. El predicado excluye el propio
`id` del conjunto consultado — ver Review Focus 1 del plan de implementación.

## Migration Plan

El orden importa, porque `AutoMigrate` ni renombra ni borra: todo lo que no sea "agregar" va en
SQL explícito **antes** de que GORM vea los structs nuevos.

1. **SQL, antes de arrancar el binario nuevo** (`scripts/migrate_multi_assignment.sql`):
   - `DELETE FROM group_calendar_days WHERE kind = 'rest'` y el equivalente en `plan_days`.
   - `ALTER TABLE ... RENAME COLUMN presencial_time_from TO time_from` y los otros dos
     (`presencial_time_to`, `presencial_location`). **Solo renombre: el tipo NO cambia.**
     `presencial_time_from`/`_to` son `timestamptz` con fecha `0000-01-01` fija, no columnas
     `time` (ver la nota de tipo en D2). Un `ALTER COLUMN ... TYPE time` acá trunca la fecha,
     rompe el centinela y pierde datos en silencio — no hay ningún `ALTER COLUMN ... TYPE` en
     esta migración.
   - `ALTER TABLE group_calendar_days RENAME TO group_assignments`,
     `ALTER TABLE plan_days RENAME TO plan_activities`.
   - `DROP INDEX` del unique compuesto (`idx_group_calendar_day_group_date`), y sacar `rest` del
     enum si es un tipo de Postgres (confirmar con `\d` antes — si `kind` es `text` con validación
     en Go, el `DELETE` del paso 1 alcanza).
2. **Arrancar con los structs nuevos** para que `AutoMigrate` agregue lo que sí es aditivo:
   `position`, `id` en `plan_activities`, `day_count` en `training_plans`.
3. **Backfill**: `position` por `(group_id, date)` ordenando por `time_from` con nulls primero y
   después por `id`; `position` en `plan_activities` todo en 1; `day_count` por
   `max(sequence_no)` de cada plan.
4. Rutas nuevas + frontend.
5. Frontend y backend se despliegan **juntos**: el contrato de escritura no convive con el viejo.

No hay datos de producción reales todavía en este dominio, así que la migración no necesita
ventana ni rollback coordinado. Si eso cambia antes de implementar, revisar este punto.

## Open Questions

Ninguna que bloquee la implementación. El detalle de verificación y el orden de tareas vive en
`tasks.md` de este change y, con más granularidad, en el plan de implementación del frontend
(`docs/superpowers/plans/2026-11-21-multi-assignment-per-day.md` de `paceron-frontend`).
