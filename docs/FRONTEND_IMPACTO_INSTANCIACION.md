# Impacto en `paceron-frontend` — instanciación del calendario (`asignacion-por-instanciacion`)

Cambios de contrato **confirmados en el código final** de la rama `feature/asignacion-por-instanciacion` (no son "pueden cambiar" — ya están implementados). Referencias: `cmd/api/services/calendar_service.go`, `cmd/api/domains/instance/instance_response.go`, `cmd/api/domains/calendar/*.go`, `cmd/api/domains/session/session_request.go`, swagger generado en `cmd/api/docs/`.

Spec: `openspec/changes/asignacion-por-instanciacion/` (design.md + specs/group-calendar/spec.md).

Este repo **no modifica el frontend** — coordinar con quien mantenga `paceron-frontend`.

## 1. `PUT /sessions/{id}` ya no acepta campos de clonado

`PUT /api/v1/sessions/{id}` ya no acepta `exclude_group_ids`, `clone_name` ni `clone_description`. El `SessionRequest` quedó solo con `owner_id`, `name`, `description`, `exercises`. Si el frontend todavía los manda, **se ignoran silenciosamente** (no hay 400 ni warning).

Edición de catálogo jamás repuntea asignaciones de calendario. La UI de "mostrá qué grupos tienen esta sesión asignada antes de editar" perdió su razón de ser.

## 2. `GET /sessions/{id}/assigned-groups` eliminado, sin reemplazo

Responde 404 (ruta no registrada). No hay endpoint alternativo, y tampoco hace falta: bajo el modelo nuevo, editar una sesión no puede afectar asignaciones existentes.

## 3. `CalendarDayResponse` / `NextSessionResponse`: `session_id` → `session_instance` embebido

`session_id` (ID bare de catálogo) ya no existe. Ahora el día embebe la copia congelada asignada. `session_instance: null` cuando el día no tiene instancia (`kind=rest`/`other`); con `kind=cancelled` la instancia **sigue embebida** (el código conserva el `session_instance_id` original al cancelar, ver abajo).

Ejemplo real (shape de `calendar.CalendarDayResponse` + `instance.SessionInstanceResponse`):

```json
{
  "id": 1,
  "group_id": 2,
  "date": "2026-09-21",
  "kind": "training",
  "other_name": null,
  "session_instance": {
    "id": 123,
    "name": "Fartlek 5K",
    "description": null,
    "created_at": "2026-09-20T10:00:00Z",
    "exercises": [
      {
        "id": 456,
        "name": "Trote",
        "kind": "jogging",
        "description": null,
        "intensity": null,
        "minutes": 10,
        "distance_m": null,
        "speed_kph": null,
        "muscle_group": null,
        "video_url": null,
        "role": "warmup",
        "repeat_count": 1,
        "rest_minutes": 0
      }
    ]
  },
  "cancelled_reason": null,
  "is_presencial": false,
  "presencial_time_from": null,
  "presencial_time_to": null,
  "presencial_location": null,
  "source_plan_id": null,
  "created_at": "2026-09-20T10:00:00Z",
  "updated_at": "2026-09-20T10:00:00Z"
}
```

`exercises` es un array (puede venir vacío, pero nunca `null`), y cada elemento es la `ExerciseInstance` congelada + el `role`/`repeat_count`/`rest_minutes` del vínculo (`session_exercise_instances`). Desde el change `instancia-referencia-catalogo` el objeto embebido trae además `session_id`/`exercise_id` (origen de catálogo, puede ser `null`) — ver §6, no requiere regenerar este ejemplo.

**IMPORTANTE — Rompe el contrato actual, no es aditivo:** el frontend (que ya no puede resolver contenido por `session_id`) debe renderizar el evento a partir del objeto embebido.

Notas:

- **Días con `kind=cancelled`** (solo alcanzable desde `training`) **conservan** el `session_instance_id` original como contexto — `session_instance` NO es `null` ahí: sigue embebida para que el alumno vea qué sesión se canceló.
- Los horarios `presencial_time_from`/`presencial_time_to` viajan `"HH:MM"` (UTC) como siempre — sin cambio. `stamp` con `force=true` reemplaza el contenido instanciando de nuevo y borrando la instancia vieja (salvo feedback, D10).

## 4. Guard de día cerrado: `422` con la lista de fechas

La regla de "día cerrado" (`calendario-asignacion-grupos` D13) es: `date` pasada, y hoy presencial después de `presencial_time_from`. **Hoy async ya no se cierra** (Gap 39): queda a discreción del entrenador, que decide si asigna hoy o espera a mañana. Cambia su uso: ya no clonea, **bloquea la escritura** de los días que sí están cerrados.

Aplica a todos los endpoints de escritura: `PUT /groups/{id}/calendar/{date}`, `DELETE`, `stamp`, `bulk`, `bulk-clear`, y a `shift` sobre las filas afectadas. En bulk es **todo-o-nada**: se validan todas las fechas antes de escribir y si alguna está cerrada se rechaza el lote completo con las fechas listadas:

```json
HTTP 422
{"message": "el día de calendario está cerrado: 2026-09-19, 2026-09-22"}
```

El mensaje del 422 **siempre incluye la fecha** también en el caso individual: `{"message": "el día de calendario está cerrado: 2026-09-19"}` — lo que cambia en lote es que el mensaje lista **todas** las fechas conflictivas, no una sola.

**La única operación exenta: la transición a `kind=cancelled`** (desde `training`). Sigue permitida incluso sobre un día ya cerrado — cancelar no repuntea nada, solo marca `cancelled_reason` y conserva la instancia. Reasignar, borrar o correr un día cerrado: prohibido, siempre.

## 5. Sobre `docs/BACKEND_CALENDAR_ASSIGNMENTS_SPEC.md` (repo frontend)

El **§5** de ese documento (clonado por divergencia al editar sesión) **queda obsoleto** — describe el mecanismo eliminado. Coordina su actualización/eliminación desde el repo de `paceron-frontend`; este repo no lo tocará. Su **Gap 7** (referencias al catálogo de origen + PUT sin `session_id` conservando instancia) **queda cerrado** por el change `instancia-referencia-catalogo` — ver §6 abajo, aditivo.

## 6. Cambio aditivo: origen de catálogo + `session_id` opcional (`instancia-referencia-catalogo`)

Cerrado el Gap 7. **Todo lo de esta sección es aditivo — clientes viejos no tienen acción obligatoria** (ningún campo existente cambió de nombre/semántica; nada que antes funcionaba deja de hacerlo).

1. **`session_instance.session_id` y `session_instance.exercises[].exercise_id`** (`int64 | null`): referencia al `Session`/`Exercise` del catálogo de origen. Poblada en toda instancia creada desde ahora; **`null` en instancias anteriores** al change (legado — no hay backfill). Informativa: no es FK, puede apuntar a una fila de catálogo soft-borrada (deja de figurar en `GET /sessions`/`GET /exercises` pero el ID sigue resolviendo por `GET /sessions/{id}` mientras no se borre físicamente).

   ```json
   "session_instance": {
     "id": 123,
     "session_id": 77,
     "name": "Fartlek 5K",
     "exercises": [ { "id": 456, "exercise_id": 501, "name": "Trote", "…": "…" } ]
   }
   ```

2. **`PUT /groups/{id}/calendar/{date}` con `kind=training` ya no exige `session_id` si el día ya tiene instancia**: omitirlo conserva la instancia tal cual (no reinstancia, no borra nada) — sirve para editar `is_presencial`/horarios/otros campos del día sin tocar el contenido. Si el día **no** tiene instancia y se omite, `422` (combinación de campos, como antes).
3. **`bulk` mismo criterio por fecha**: `kind=training` sin `session_id` conserva la instancia de cada fecha. Si **alguna** fecha no tiene instancia, se rechaza el lote entero (`422`, all-or-nothing) listando las fechas:

   ```json
   HTTP 422
   {"message": "los días indicados no tienen una sesión instanciada que conservar: 2026-09-22, 2026-09-23"}
   ```

4. **`stamp` invariable**: los días de plan de entrenamiento referencian el catálogo por definición, `session_id` sigue siendo requerido ahí.

## 7. Cambio aditivo: `exclude_dates` en stamp (`stamp-exclude-dates`)

Cerrado el Gap 8 ("evitar pisar selectivo" en el preview de estampado). **Aditivo — omitir el campo mantiene el comportamiento actual exacto.**

`POST /groups/{id}/calendar/stamp` acepta `exclude_dates` opcional: array de fechas `"YYYY-MM-DD"` del rango objetivo que se saltan por completo.

```json
{ "plan_id": 5, "start_date": "2026-10-05", "force": true, "exclude_dates": ["2026-10-07", "2026-10-09"] }
```

- Cada fecha excluida **no se toca**: si el día ya tenía fila/instancia, quedan intactas (mismo `session_instance_id`); si estaba vacío, sigue vacío.
- No cuenta para el `409` de conflictos ni para el `422` de día cerrado — se ignora antes de evaluar cualquier guarda. `force` sigue aplicando igual sobre las fechas **no** excluidas.
- La respuesta (`201`, wrapper `{days, same_team_warnings?}` — ver §8.2) no incluye las fechas excluidas.
- Casos borde: fecha excluida fuera del rango del plan → se ignora silenciosamente; formato inválido en el array (`"10/07/2026"`) → `422 "exclude_dates debe tener formato YYYY-MM-DD"` sin escribir nada; rango totalmente excluido → `201` con `{"days": []}` (no es error).

## 8. Colisión presencial, banners nuevos y calendario agregado (`colisiones-presenciales-y-calendario-agregado`)

Cambios de contrato **confirmados en el código final** de la rama `feature/colisiones-presenciales-y-calendario-agregado`. Referencias: `cmd/api/domains/calendar/*.go`, `cmd/api/controllers/calendar_controller.go`, `cmd/api/services/calendar_service.go`. Spec: `openspec/changes/colisiones-presenciales-y-calendario-agregado/`; doc de dominio: `docs/CATALOGO_Y_CALENDARIO.md` §8.7/§8.8.

Hay **2 cambios breaking** (§8.1 y §8.2) y el resto es aditivo/nuevo.

### 8.1 BREAKING — `GET /users/{id}/next-session`: shape nuevo, nunca 204

El shape anterior (una sola sesión con `session_instance` embebida, `204` si no había) **ya no existe**. Ahora siempre responde `200` con `{next_cancelled, next_training}`, cada uno el más próximo de su kind entre los grupos con membresía activa del usuario, independientes y nullable (`null` cuando no hay próxima de ese kind — ya no hay `204`):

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

- `next_cancelled`: plano `{group_id, group_name, date, session_name}`.
- `next_training`: agrega `is_presencial`, `presencial_time_from`/`to` (`"HH:MM"`, `null` si async) y `presencial_location` (`{lat, lng, label?}`, `null` si async).
- `session_name` puede ser `null` (instancia sin nombre resoluble).
- Filtro "hoy cuenta": hoy presencial **ya arrancado** no aparece; hoy presencial por arrancar y hoy async sí.

Acción frontend: reemplazar el parseo del shape viejo (objeto único con `session_instance`) por los dos campos; eliminar cualquier manejo de `204` en este endpoint.

### 8.2 BREAKING — `stamp`/`bulk`/`shift`: wrapper `{days, same_team_warnings}` en vez de array crudo

Las 3 escrituras por lote devuelven ahora un objeto, no un array:

```json
{ "days": [ { "id": 1, "group_id": 2, "…": "…" } ], "same_team_warnings": [ { "…": "…" } ] }
```

- `days` siempre viaja (vacío solo en el caso "rango totalmente excluido" del stamp, `201` con `{"days": []}`).
- `same_team_warnings` es opcional (`omitempty`): solo aparece si la escritura guardó días presenciales que superponen con otros grupos **del mismo equipo** (ver §8.4). Los items son `PresencialConflict` (shape en §8.4).
- Códigos de éxito sin cambios: stamp `201`, bulk/shift `200`.

Acción frontend: dejar de iterar la respuesta como array; leer `.days`.

`PUT /groups/{id}/calendar/{date}` **no** cambia de shape: sigue devolviendo `CalendarDayResponse` plano, con `same_team_warnings` como campo extra opcional.

### 8.3 NUEVO — `GET /users/{id}/next-presencial-session` (banner del entrenador)

La próxima sesión `training`+`presencial` entre **todos** los grupos que administra el usuario (owner de sus equipos), la primera cronológicamente sin importar el equipo, mismo filtro "hoy cuenta" que next-session. `200` con:

```json
{
  "group_id": 2, "group_name": "Fondo B", "team_id": 1, "team_name": "Equipo A",
  "date": "2026-09-26", "session_name": "Fartlek 5K",
  "presencial_time_from": "18:00", "presencial_time_to": "19:00",
  "presencial_location": {"lat": -31.4, "lng": -64.2, "label": "Parque Sarmiento"}
}
```

o `204` si no hay ninguna (incluido el caso "no administra ningún grupo"). Guard `id == callerID` (`403` por id ajeno), como los demás endpoints de usuario.

### 8.4 409 de colisión presencial + `same_team_warnings`

Al escribir (PUT/stamp/bulk/shift), si lo que se guarda queda `training`+`presencial` y **superpone** (mismo día, overlap medio-abierto: terminar 09:00 y arrancar 09:00 **no** colisiona) con un día presencial de otro grupo del mismo entrenador:

- **Grupo de OTRO equipo → `409`**, escritura rechazada (all-or-nothing en lote; en shift rollback completo). Body JSON dedicado (no el string plano del resto de los errores):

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

  `conflicts` lista todos los colisionantes. `force=true` del stamp **no** la bypasea. Días `cancelled` (y cualquier no training+presencial) quedan fuera de la detección en ambos lados.

- **Grupo del MISMO equipo → warning no bloqueante**: la escritura tiene éxito y la respuesta trae `same_team_warnings` (en PUT, campo extra del `CalendarDayResponse`; en stamp/bulk/shift, campo del wrapper §8.2). Mismo shape que `conflicts` arriba.

Acción frontend: mostrar los conflictos del 409 (grupo, fecha, horario, equipo) para que el entrenador elija otro horario, y los warnings como aviso no bloqueante post-guardado.

### 8.5 NUEVOS — `member-calendar` y `administered-calendar` (calendario agregado)

- **`GET /users/{id}/member-calendar?from=&to=`**: días de todos los grupos con membresía activa del usuario, ordenados por fecha. `200` array (vacío si no hay). `from`/`to` obligatorios (`400`), `from <= to` (`400`), guard `id == callerID` (`403`).
- **`GET /users/{id}/administered-calendar?from=&to=`**: días de todos los grupos que administra el usuario (owner de los equipos), mismo shape y validaciones.

Item (ambos): `AggregateCalendarDayResponse` = los campos de `CalendarDayResponse` (con `session_instance` embebido, §3) + `group_id`/`group_name`/`team_id`/`team_name` embebidos planos:

```json
{
  "id": 1, "group_id": 2, "group_name": "Fondo B", "team_id": 1, "team_name": "Equipo A",
  "date": "2026-09-26", "kind": "training",
  "session_instance": { "…": "… (§3)" },
  "is_presencial": true,
  "presencial_time_from": "18:00", "presencial_time_to": "19:00",
  "presencial_location": {"lat": -31.4, "lng": -64.2, "label": "Parque Sarmiento"},
  "presencial_collision": {"type": "cross_team", "conflicts": [ { "…": "… (§8.4)" } ]}
}
```

**Cómo detectar colisiones viejas en `administered-calendar`:** los días guardados **antes** de que existiera el guard de colisión aparecen marcados igual que los nuevos — `presencial_collision` se calcula sobre los datos actuales del calendario, no sobre cuándo se guardó cada fila. Reglas del marcado:

- Solo días `training`+`presencial` participan; un día `cancelled` presencial nunca trae ni genera colisión.
- `presencial_collision` presente sii el día superpone con otro día presencial de **otro grupo administrado**. `type`: `"cross_team"` si algún colisionante es de otro equipo (gana si hay de ambos), `"same_team"` si todos son del mismo. `conflicts` lista todos los colisionantes (el día colisionante aparece marcado también en su propio item).
- `presencial_collision` ausente = sin colisión. `member-calendar` **nunca** lo trae (es exclusivo de la vista del entrenador).
- El backend solo **marca** — reprogramar o cancelar uno de los dos días es acción manual del entrenador.

## 9. NUEVOS — historial de feedback (Gap 13 + Gap 40, change `workout-feedback-history`)

Cierre del Gap 13 (`BACKEND_API_GAPS.md`): la pestaña "Historial" ya tiene endpoints. **Todo aditivo** — `GET /workout-feedback/search` sigue vivo e intacto (decisión: no se depreca); ningún shape existente cambió. Referencia completa: `docs/CATALOGO_Y_CALENDARIO.md` §8.9; shapes acá verificados contra `cmd/api/domains/workoutfeedback/workout_feedback_history.go` (DTOs con tags json), controller y service.

- **`GET /users/{id}/workout-feedback-history`** (corredor, self-only: `id` == token, `403` si no).
- **`GET /users/{id}/administered-workout-feedback-history?team_id=`** (entrenador: `id` == token, `team_id` obligatorio `400`, equipo inexistente `404`, no-owner `403`). Extra: `athlete_user_id` para filtrar a un atleta puntual.

Iteración de validaciones 400 (`apierror.APIError {status_code, code, message}`): `group_id` sin `team_id`; `date_from`/`date_to` pareados (uno solo → 400), `from > to` → 400 (iguales = 1 día, formato `YYYY-MM-DD`); `page` ≥ 1; `page_size` 1..100; `sort` ∈ {`feedback_date`, `set_number`, `exercise_name`}; `order` ∈ {`asc`, `desc`}.

Response `200 {items, total, page, page_size, available_athletes, available_exercises}` — ítem (todos los campos siempre presentes, los nullable van `null`, no hay omitempty):

```json
{
  "items": [
    {
      "id": 10,
      "athlete_user_id": 5,
      "athlete_name": "Ana Gómez",
      "team_id": 1,
      "team_name": "Equipo A",
      "group_id": 2,
      "group_name": "Fondo B",
      "is_presencial": true,
      "date": "2026-09-20",
      "session_name": "Fartlek 5K",
      "session_instance_id": 77,
      "exercise_id": 456,
      "exercise_name": "Trote",
      "catalog_exercise_id": 501,
      "set_number": 2,
      "completion_status": "completed",
      "duration_ms": 60000,
      "active_duration_ms": 58000,
      "distance_meters": 1200.5,
      "started_at": "2026-09-20T18:00:00Z",
      "ended_at": "2026-09-20T18:10:00Z"
    }
  ],
  "total": 25,
  "page": 2,
  "page_size": 10,
  "available_athletes": [{"id": 5, "name": "Ana Gómez"}],
  "available_exercises": [{"id": 456, "name": "Trote"}]
}
```

Decisiones que el frontend necesita conocer:

- **`is_presencial` (Gap 40)**: `true` si la sesión fue presencial, `false` si fue asíncrona o si el feedback es huérfano (sin día de calendario). Es aditivo y por ítem; todas las series de una misma sesión traen el mismo valor. Permite mostrar el badge presencial/async en Historial sin una segunda llamada.
- **`exercise_id` es id de instancia** (`assigned_exercise_id`), NO de catálogo. Para agrupar por ejercicio a través del tiempo usá `catalog_exercise_id` (nullable: `null` en instancias previas a la instanciación o si el feedback es huérfano sin fila de instancia).
- **`session_instance_id`** (siempre presente, > 0): es `assigned_session_id`, el id de la instancia de sesión — lo que hay que mandar a `GET /session-instances/:id/feedback` (junto al `athlete_user_id` del ítem) para la pantalla de revisión. Si la instancia fue borrada físicamente (huérfano), el id queda expuesto pero esa pantalla responderá 404.
- **Filtro `exercise_id` matchea por familia de catálogo:** el valor a mandar es el `id` de `available_exercises` (que es de catálogo): matchea todas las instancias de ese ejercicio de catálogo, con fallback a id de instancia propio para instancias legado sin origen. Los `id` del pool son directamente usables en el filtro; los `exercise_id` de los ítems siguen siendo de instancia (por fila).
- **Huérfanos se conservan en `items`** (no desaparecen del historial): `group_id`/`group_name` `null` = día de calendario borrado o instancia nunca asignada a un día; `team_id`/`team_name` `null` = feedback registrado sin equipo. `session_name`/`exercise_name` también pueden ser `null` si la instancia fue borrada. Sin campo extra de razón — los nulls lo comunican.
- **`sort=feedback_date` ordena por `session_date`** (la fecha del entrenamiento, no el timestamp de carga).
- **Pools ignoran de segundo nivel:** `available_athletes`/`available_exercises` ({id, name}) son DISTINCT sobre los matcheos del primer nivel solo (equipo/grupo/fechas + scope de autorización); `exercise_id`, `set_number` y `athlete_user_id` NO los recortan — así al elegir otro atleta/ejercicio no se achican las opciones. `available_exercises` va **dedupeado por familia**: un ítem por ejercicio de catálogo (`catalog_exercise_id`, fallback al id de instancia en instancias legado), no por instancia.
- `total` = matcheos de TODOS los filtros sin paginar; paginación `page`/`page_size` defaults 1/20.
- Sin agregados/sumarización server-side (por período/ejercicio): si el tab los necesita, por ahora se calculan client-side sobre `items`.

## 10. NUEVO — detalle standalone de instancia (Gap 14, change `session-instance-detail`)

`GET /api/v1/session-instances/{id}`: la instancia completa (el mismo objeto que el calendario embebe como `session_instance`) a partir de solo el id — el complemento del `session_instance_id` del historial (§9). Todo aditivo, nada de lo existente cambia.

```json
{
  "id": 88,
  "session_id": 12,
  "name": "Series de velocidad",
  "description": "...",
  "created_at": "2026-09-20T15:00:00Z",
  "exercises": [
    {
      "id": 501, "exercise_id": 44, "name": "Series 400m", "kind": "training",
      "description": null, "intensity": null, "minutes": null, "distance_m": null,
      "speed_kph": null, "muscle_group": null, "video_url": null,
      "role": "principal", "repeat_count": 4, "rest_minutes": 2
    }
  ]
}
```

- **Uso:** historial (§9) trae `session_instance_id` → este endpoint trae el objeto completo para la pantalla de revisión.
- **Códigos:** `404` instancia inexistente; `403` si el caller no tiene vínculo con ella. Acceso si: hay un día de calendario con esta instancia y el caller es miembro activo del grupo u owner del equipo; **o** hay un feedback activo sobre la instancia del caller (atleta/reportante/owner del equipo). Nada más.
- Los ejercicios vienen congelados por instancia (id de instancia en `id`; `exercise_id` = origen catálogo, nullable). `GET /session-instances/:id/feedback` y `/:id/runner` siguen intactos.

## 11. NUEVO — gateway WebSocket para sesiones (Gap 18, change `ws-gateway-sesiones`)

Contrato frontend del gateway WS. Referencia completa: **`docs/REALTIME_WS.md`** (shapes acá verificados contra `cmd/api/realtime/*.go` y `cmd/api/app/realtime.go`). Todo nuevo — nada de la API HTTP existente cambia.

> **NOTA — el endpoint WS NO está en el Swagger** (por diseño: el handshake WS no es OpenAPI-representable). Este doc y `REALTIME_WS.md` son su único contrato.

**Conexión:** `wss://host/api/v1/ws?token=<access_token>` — mismo access token JWT del resto de la API, en query param (no hay header `Authorization` en el handshake). Falta/inválido/expirado → `401` JSON `apierror.APIError` antes del upgrade (`code` ∈ {`unauthorized`, `token_expired`}). Clientes nativos sin header `Origin` pasan; browser con origin fuera de `CORS_ALLOWED_ORIGINS` → upgrade rechazado.

**Canales:** el único patrón es `session:{id}` con `{id}` = **session instance id** (el de `assigned_session_id` en feedback / `session_instance.id` en calendario — la copia congelada, no el id de catálogo). Suscribirse a una instancia que el usuario puede ver (misma regla de acceso de `GET /session-instances/{id}`) responde `{"type":"subscribed","channel":"session:123"}`; canal ajeno/desconocido responde `error` y la conexión sigue viva. Tope 20 canales por conexión; resubscribe idempotente. El ID va en decimal canónico (`session:7`, nunca `session:07`).

**Eventos:**

- `{"type":"presence","from":12,"payload":{...}}` / `{"type":"control","from":12,"payload":{...}}` — reenvíos de otros usuarios suscriptos al mismo canal (emisor excluido; `payload` opaco pero **debe ser un objeto JSON** al enviarlo — `null`/arreglo responden `error`). El destino se resuelve del `channel` del frame o de la única suscripción activa.
- `{"type":"update:set_event","channel":"session:<id>","data":{...}}` — server-originado: alguien creó feedback de esa sesión. **`data` es el MISMO body HTTP 201 de `POST /workout-feedback`** (`{message: "feedback registrado", data: {...WorkoutFeedbackResponse con athlete_user_id}}`) — reutilizar el normalizador HTTP. El frame incluye `channel` (el cliente rutea por `msg.channel` igual que los relayeados). Solo `Create` emite; nadie suscripto = evento no existe (no hay replay ni cola: lo que se perdió offline se recupera por fetch).

**Errores sin cortar conexión:** cualquier rechazo puntual (canal ajeno, canal desconocido, JSON inválido, `type` desconocido, tope de canales) llega como `{"type":"error","message":"..."}` y la conexión queda abierta y utilizable. No hacer retry-desconectar sobre `error`.

**Heartbeat JSON:** mandar `{"type":"ping"}` cada 20-30 s → responde `{"type":"pong"}`. Cualquier mensaje refresca el deadline de 45 s — sin tráfico en 45 s el servidor corta. Frames del cliente > 4 KB cortan la conexión (única excepción).

**Reconexión:** los deploys cortan las conexiones — reconectar con backoff y re-suscribirse; las suscripciones no sobreviven a la desconexión. El servidor también puede cortar por **overflow sostenido** del buffer de salida (cliente que no drena su cola): es un caso más de reconexión, no de error.

## 12. Sesión interrumpida y eventos en vivo (Gaps 19/23/25/26/27/28, change `sesion-interrumpida-y-eventos-en-vivo`)

Cambios de contrato **confirmados en el código final** de la rama `feature/sesion-interrumpida-y-eventos-en-vivo` (HEAD `1a10595`). Referencias: `cmd/api/controllers/runner_session_controller.go`, `cmd/api/controllers/attendance_controller.go`, `cmd/api/controllers/calendar_controller.go`, `cmd/api/domains/instance/instance_response.go`, `cmd/api/domains/user/search_response.go`, `cmd/api/realtime/*.go`, `cmd/api/daos/group_user_dao.go`. Doc de dominio: `docs/CATALOGO_Y_CALENDARIO.md` §8.11; contrato WS completo: `docs/REALTIME_WS.md` §6–§7.

**Marco general:** salvo Gap 25 (fix de elegibilidad, sin shape nuevo), todo es **aditivo o contrato nuevo** — `interrupted`, el gate 409, los 3 campos del detalle y los 2 eventos WS no pisan ningún shape existente. Nada de lo que hoy funciona cambia de significado.

### 12.1 Gap 19 — `PATCH /session-instances/:id/runner` con `status="interrupted"`

Nuevas transiciones (estado previo en columnas propias de runner session): `wip→interrupted` (`200`), `interrupted→finished` (`200`, re-setea `end_date` al now del server), `interrupted→interrupted` idempotente (`200`). `finished` segue siendo terminal: `finished→interrupted` → **`400`** (msg "no se puede interrumpir una sesión ya finalizada"), status inválido → `400`, fila inexistente → `404`.

```json
PATCH /api/v1/session-instances/88/runner
{"status": "interrupted"}
HTTP 200
{"message": "sesión marcada como interrumpida", "data": {"id": 1, "session_instance_id": 88, "athlete_user_id": 5, "status": "interrupted", "start_date": "2026-10-01T18:00:00Z", "end_date": null}}
```

El shape de la fila (`RunnerSessionResponse`) no cambió — solo se agregó el valor del enum de `status`.

### 12.2 Gap 26 — apertura/cierre presencial: gate 409 y detalle con 3 campos

**Gate de escritura del corredor no-owner** sobre día presencial (owner del team del grupo exento): día cerrado → `409 {"status_code":409,"code":"session_closed","message":...}`; día presencial nunca abierto → `409 {"status_code":409,"code":"session_not_opened","message":...}`. Orden de errores: `404` instancia → `403` atleta ajeno → `409` gate. Días no presenciales sin gate. Acción frontend: refetch del detalle (o consumo de `update:session_state`) para distinguir los dos slugs.

**Detalle de instancia** (`GET /session-instances/{id}`, §10): `session_instance` suma 3 campos `omitempty` — solo presentes en el path de detalle, solo para día presencial:

```json
"session_instance": {
  "id": 123, "name": "Fartlek 5K", "…": "…",
  "presencial_open": true,
  "opened_at": "2026-10-01T18:02:11Z",
  "closed_at": null
}
```

Cerrada: `presencial_open: false` + `closed_at` poblado (el cierre es final, no hay reopen). Instancia huérfana, día no presencial o paths de calendario (GetRange/NextSession/member-calendar): los 3 ausentes del JSON. El objeto standalone del detalle los trae igual al nivel raíz.

### 12.3 Gap 23 — `photo_url` en search y batch lookup

Aditivo: `SearchResultItem` trae `photo_url` nullable **sin `omitempty`** (siempre presente en el JSON; `null` sin foto o foto nunca actualizada):

```json
{"user_id": 5, "name": "Ana Gómez", "email": null, "photo_url": "https://cdn/…?v=1690000000"}
```

Con foto: URL firmada de `buildMediaURL(key, photo_updated_at)` (`?v=<unix de photo_updated_at>`); `null` cuando `photo_key` es `NULL`. Igual en `Search` y `BatchLookup`.

### 12.4 Gap 25 — roster/asistencia: elegibilidad por fecha

Fix de comportamiento, sin shape nuevo: la membresía activa se evalúa por **fecha de calendario** (`date_start::date <= fecha de la sesión` y `date_end::date >=fecha de la sesión`). Corredor con membresía que empieza el mismo día (a cualquier hora) ya aparece en `FindGroupRosterWithAttendance` y es elegible para attendance. Si el frontend filtraba roster por membresía propia, ya no hace falta compensarlo.

### 12.5 Gap 27 — relay dirigido por `to`

Nuevo mandato en presence/control: indicar el destino con `"to": <userID entero>` **dentro del payload** → entrega **solo a las conexiones de ese user** en el canal (todas, no una específica). Semántica completa:

- `to` entero en `[1, MaxInt64]` → dirigido. `to` = propio userID → el emisor **sí recibe con eco** (única forma de auto-eco en presence/control).
- `to` ausente o `"all"` → actual: todos los suscriptos menos el emisor.
- Otro tipo (`"to":"5"`, decimal `5.5`, overflow `> MaxInt64`, arreglo) → broadcast normal.
- El frame entregado lleva el payload completo, `to` incluido adentro (el backend no lo muta ni lo remueve) — el receptor puede ver a quién apuntaba.
- Nadie tiene ese userID suscripto → nadie lo recibe, la conexión del emisor sigue viva.

Vía HTTP no cambia nada: es semántica de entrega del WS.

### 12.6 Gap 28 — evento `update:attendance_event`

Server-originado, al canal `session:{training_session_id}` (que es el session instance id de la fila de attendance). Frame: `{"type":"update:attendance_event","channel":"session:88","data":{"user_id":5,"status":"attended","source":"qr","registered_at":"2026-10-01T18:05:00Z","attendance_id":42}}` — `data` es la fila del roster afectada igual que en la grilla (sin name/email; días 200 idempotente no emiten; cache offline = refetch del roster). Ver detalle completo de alcance por operador en `docs/REALTIME_WS.md` §6.

Eventos companion para el día: apertura/`finished` del entrenador → `update:session_state` con `{presencial_open, opened_at, closed_at}` (ver §6 de REALTIME_WS). El `interrupted` del entrenador no emite (no cierra).

## 13. Tiers/fees/pagos y mensajería de sesión (Gaps 5/15/16/17/27, change `permisos-tier-fees-y-mensajeria-sesion`)

Cambios de contrato **confirmados en el código final** de la rama `feature/tiers-fees-pagos-y-mensajeria` (HEAD `399dd1b`). Referencias: `cmd/api/controllers/tier_permission_controller.go`, `cmd/api/domains/team/team_search.go`/`team_response.go`, `cmd/api/domains/invitation/invitation_response.go`, `cmd/api/domains/sessionmessage/*.go`, `cmd/api/services/session_message_service.go`, `cmd/api/controllers/payment_controller.go`, `cmd/api/realtime/notifier.go`. Shapes verificados contra tags json de los DTOs.

**Marco general: aditivo.** Gap 16 solo corrige códigos de error de `CreatePreference` (el 500 genérico sigue existiendo para causas no identificables) y Gaps 15/17 agregan campos a responses existentes — ningún shape anterior pierde campos ni cambia de nombre; lo que hoy funciona sigue funcionando. Gap 5 y Gap 27 son endpoints/eventos nuevos.

### 13.1 Gap 5 — `GET /tiers/{id}/permissions`

Cualquier usuario autenticado (sin ownership). `404` si el tier no existe (message "tier no encontrado"); `500` ante error interno. `200` si existe — el shape:

```json
{"permissions": [{"permission_id": 3, "permission_name": "ver_asistencias"}]}
```

- Orden por `permission_id` ASC (siempre); sin permisos asignados → `{"permissions": []}` (array vacío, nunca `null`).
- Un permiso **soft-deleted** que aún tiene asignación activa (la asignación no se limpia) **se omite** del listado: el array expone solo permisos activos.

### 13.2 Gaps 15+17 — `membership_fee` y `can_receive_payments` en team/invitaciones

Campos **aditivos** (aparecen a la cola del objeto, sin `omitempty` — viajan siempre, `membership_fee` `0` = gratis):

- **`TeamSearchResult`** (`GET /teams/search`, también {teams, has_more}): `membership_fee` (float) + `can_receive_payments` (bool).
- **`InvitationResponse`** (listado/detalle de invitaciones): ambos. El fee es el **vigente del team al consultar** (no congelado al momento de invitar — puede diferir del fee que la invitación tenía al crearse).
- **`TeamResponse`**: `can_receive_payments` (bool). Fee ya existía en este shape. Derivado en **todas sus rutas**: GetAll (batch), GetByID, Create, Update, UpdateAddress.

**Criterio de `can_receive_payments`:** owner del team con `seller_connections` del app actual (`client_id` = config OAuth MP) en estado `authorized` **y** `public_key != ""` (el desconectado del pseudo-shape o conectado sin public_key da `false`). Fallo del lookup (error de DB) → `false` (nunca rompe la respuesta).

El frontend usa: cards de search que ocultan el botón de suscripción si `can_receive_payments = false`; detalle/invitación muestran la mensualidad real.

### 13.3 Gap 16 — códigos de error reales en `CreatePreference`

`POST /recommenders/pagos` (flujo team_subscription) hoy respondía 500 para todo. Ahora `mapPreferenceError` mapea (body siempre `apierror.APIError {status_code, code, message}`):

| Caso | HTTP | `code` | `message` |
|---|---|---|---|
| Owner desconectado de MP | `409` | `SELLER_NOT_CONNECTED` | "el entrenador debe conectar su cuenta de Mercado Pago" |
| Owner con conexión sin `public_key` (conectado antes de que se guardara) | `409` | `SELLER_NOT_CONNECTED` | "el entrenador debe **reconectar** su cuenta de Mercado Pago" |
| Cuota de suscripción inexistente / no es de equipo | `404` | `Not found` | message del sentinel ("cuota no encontrada" / "la cuota no pertenece a un equipo") |
| Equipo inexistente | `404` | `Not found` | "equipo no encontrado" |
| Request inválido (`installment_id` faltante para team_subscription, etc.) | `400` | `Bad request` | message del sentinel |
| Cualquier otro error (upstream MP, DAO, descifrado…) | `500` | `Internal server error` | "Error al crear la preferencia" (genérico, **sin exponer el error interno**) |

- El `409 SELLER_NOT_CONNECTED` **sustituye** el 500 previo para ese caso; el 500 sigue existiendo para causas no identificables — no es breaking de shapes.
- El chequeo de resolución del split corre **antes** de crear la fila de pago — un error tipado no deja fila huérfana.
- Acción frontend: el 409 mostrar el modal "conectá tu cuenta" (y si el message dice "reconectar", pedirla de vuelta y no solo conectar — la conexión previa quedó sin datos necesarios).

### 13.4 Gap 27 — mensajería de sesión (chat en vivo) + aviso WS

Chat por instancia de sesión, sobre `session-instances`. Doc de dominio completo: `docs/CATALOGO_Y_CALENDARIO.md` §8.12; frame WS: `docs/REALTIME_WS.md` (nuevo evento de tabla).

- **`POST /api/v1/session-instances/{id}/messages`** — `201` con:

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

  Todos los campos sin `omitempty` — `recipient_user_ids` va **`[]`** con `recipient_mode="all"`, `reply_to_message_id` `null` si no es respuesta a otro.
- `sender_role` **deriva el backend** (el request no lo acepta): `trainer` si el emisor es owner del team del grupo del día; `runner` en cualquier otro caso.
- **Request:** `{type, recipient_mode, recipient_user_ids?, body, reply_to_message_id?}` con bindings required en `type`/`recipient_mode`/`body`.
- **Códigos:** `404` instancia inexistente (message "sesión instancia no encontrada"); `403` sin acceso a la instancia (message "no autorizado"); `400` validaciones (ver §8.12 de CATALOGO_Y_CALENDARIO — `type` ∈ {info/aviso/alerta}, `recipient_mode` ∈ {all/multiple/direct} con `recipient_user_ids` vacío / 1 / ≥2 respectivamente; `body` no vacío tras trim, tope 2000; destinatarios deben **participar de la sesión**; reply válido: existe + misma sesión + visible para el emisor).
- **`GET /api/v1/session-instances/{id}/messages?since=<id>`** — `200`:

  ```json
  {"messages": [ { "id": 42, "session_instance_id": 88, "sender_user_id": 5, "sender_role": "trainer", "type": "aviso", "recipient_mode": "multiple", "recipient_user_ids": [7, 9], "body": "…", "reply_to_message_id": null, "created_at": "2026-10-09T18:05:00Z" } ]}
  ```

  Visibilidad (por mensaje): lo que emitió, todo `recipient_mode=all`, y los que lo tienen como destinatario. Orden por `id` ASC, sin paginación server-side. `since` es el cursor de catch-up: mensajes con `id > since`; ausente/`0` = historial completo; negativo o no numérico → `400`.
- **Aviso WS:** tras cada POST exitoso, a todos los suscriptos de `session:{id}` (sin exclusión de emisor):

  ```json
  {"type":"control:message_created","channel":"session:88","payload":{"sessionMessageId":42}}
  ```

  Payload mínimo, **sin contenido** del mensaje: es un "algo llegó" — el contenido se recupera por REST con `since` (fijar `since` al último `id` visto). Best-effort: nadie suscripto → no-op. Usar `payload.sessionMessageId` solo junto al refetch (ej. conteo de no-leídos).
- Acción frontend: al recibir el frame refetchear `?since=<último id>`, push a la lista; mantener el último `id` procesado por sesión.

## 14. Gap 29 — lat/lng de usuario y equipo, 500 genérico en feedback (change `latlng-optimizaciones-y-endurecimiento`)

Cambios **aditivos** de contrato confirmados en el código final de la rama `feature/latlng-optimizaciones-y-endurecimiento` (HEAD `87b5935`), salvo el punto 14.3 (cambio de texto del 500 — ver ahí). Doc de dominio: `docs/CATALOGO_Y_CALENDARIO.md` §8.13. Sin backfill: los usuarios/equipos existentes devuelven `lat`/`lng` `null` hasta que alguien los setee.

### 14.1 NUEVO — `lat`/`lng` en register/update de usuario

- **`lat`/`lng` aceptados en** `POST /register` y `PUT /users/{id}` (`*float64` opcional — solo se validan/setean si vienen en el payload).
- **Se devuelven siempre, nullable sin `omitempty`**: `"lat": null` si no están seteados, en register response y update response de usuario.

```json
{ "lat": -31.4178, "lng": -64.1873 }
```

- **Validación de rango (`400`, `apierror.APIError`):** `lat` fuera de [-90, 90] → message `"lat fuera de rango"`; `lng` fuera de [-180, 180] → `"lng fuera de rango"`. Solo se valida el campo que vino.

### 14.2 Charset relajado de dirección en register/update de usuario

Nombres/direcciones reales tipo "Maipú-O'Connor, St." ahora pasan: los 4 campos de dirección de registro (`country`/`city`/`street`/`number`, `province` de registro sin cambio) y los 5 de update (`country`/`province`/`city`/`street`/`number`) admiten **guion ASCII `-`, punto `.`, apóstrofe `'` y coma `,`**, además de lo ya admitido. NO hay soporte de guion tipográfico U+2013. Los mensajes de `400` por charset ahora listan los caracteres admitidos ("country solo acepta letras, espacios, guiones, puntos, apóstrofes y comas", etc.). Payload SQLi en estos campos sigue siendo `400` (con el mensaje nuevo).

### 14.3 AVISO — el 500 crudo del módulo feedback ahora devuelve `"error interno"` (único cambio NO aditivo de esta sección)

El mapper compartido `respondFeedbackError` (10 handlers del dominio workout-feedback: create/get/update/delete/points/search/history…): los errores **sin sentinel tipado** (crudos del DAO/driver) respondían con el `err.Error()` completo (SQLSTATE/texto pgx filtrado al cliente) — **ahora responden `Message: "error interno"`** con el mismo status `500`. El detalle de la causa ya NO viaja al frontend (perseguirlo en logs del backend, no en la respuesta).

Los códigos tipados intactos: `400 ErrWorkoutFeedbackInvalid`, `403 ErrWorkoutFeedbackForbidden`, `404 ErrWorkoutFeedbackNotFound`/`ErrTeamNotFound`, `409 ErrWorkoutFeedbackDuplicate` siguen devolviendo su message específico de siempre; respuestas exitosas no cambian.

### 14.4 NUEVOS — `lat`/`lng` de equipo en create/update-address

- **`POST /teams`** acepta `lat`/`lng` opcional (solo coordenadas — la dirección en sí se gestiona por el endpoint de address después).
- **`PUT /teams/{id}/address`** acepta `lat`/`lng` opcional: omitidos = sin cambio; enviados = setear el valor. No hay forma de volver a `null` vía este endpoint.
- **`lat`/`lng` devueltos en el team response** (nullable sin `omitempty`, `null` = no seteada). `TeamSearchResult` e `InvitationResponse` NO los exponen (siguen intactos).
- **Validación (`400`):** mismo rango/mensajes que usuario — `"lat fuera de rango"`/`"lng fuera de rango"`, en Create y UpdateAddress.

### 14.5 Nota — optimizaciones batch internas (sin cambio de API)

Los endpoints de calendario e invitaciones (stamp/bulk/shift/bulk-clear/administered-calendar/next-session/listados de invitaciones) redujeron su número de round-trips a la base de datos internamente (escritura batch de días/instancias, borrado en lote, colisiones e invitaciones resueltas con pocas queries fijas). **Ningún contrato, shape ni código de error cambió** — detalles técnicos en `docs/CATALOGO_Y_CALENDARIO.md` §9. Acción frontend: ninguna, salvo que sea notoriamente más rápido.

## 15. `GET /auth/permissions?user_id=` — decisión de producto: sin guard

`GET /auth/permissions?user_id=` no aplica guard self/owner sobre `user_id` — cualquier usuario autenticado puede consultar los permisos (metadata del tier) de otro. **Decisión de producto (2026-10-11): se deja SIN guard a propósito** — consultar esa metadata de otros users es aceptado (expone nombre de permisos del tier, nada de datos personales ni de pago). Si el producto cambia de criterio más adelante, el cambio es mete un guard en el handler; mientras tanto contracto estables, no es bug ni deuda.

## 16. Gamificación: rachas, logros, leaderboard y competencias (Gaps 30-34, change `gamificacion-core`)

Cambios de contrato **confirmados en el código final** de la rama `feature/gamificacion-core` (HEAD `21a5e84`). Referencias: `cmd/api/controllers/{streak,gamification_seen,achievements,leaderboard,competition}_controller.go`, servicios homónimos en `cmd/api/services/`, DTOs en `cmd/api/domains/gamification/` y `cmd/api/domains/competition/`, frames en `cmd/api/realtime/protocol.go`. Doc de dominio (mecánica, no shapes): `docs/CATALOGO_Y_CALENDARIO.md` §8.14. Contrato WS completo: `docs/REALTIME_WS.md` §6.4/§6.5.

**Marco general: `breaking = NINGUNO` — todo es endpoint/evento nuevo o campo aditivo.** La única modificación de un endpoint existente es `POST /session-instances/:id/runner` aceptando `competition_id` opcional (§16.6); sin el campo, el flujo y la respuesta quedan byte-idénticos. Todas las fechas/horas de gamificación operan en TZ fija `America/Argentina/Cordoba`.

Los errores `4xx/5xx` de los endpoints nuevos viajan como `apierror.APIError {status_code, code, message}`; los errores internos de DB son **500 genéricos** (`"error interno"`) sin filtrar detalles del driver, en todos los casos.

### 16.1 NUEVO — `GET /users/{id}/streaks` (rachas)

Self-only (`id` == token, `403` si no). `days` opcional: default `42`, válido `1..365`, fuera de rango → `400`. `200` con:

```json
{
  "strict": {"current": 4, "best": 12},
  "flexible": {"current": 9, "best": 30},
  "days": [
    {"date": "2026-10-11", "strict_status": "completed", "flexible_status": "completed"},
    {"date": "2026-10-12", "strict_status": "failed", "flexible_status": "completed"},
    {"date": "2026-10-13", "strict_status": "pending", "flexible_status": "pending"}
  ],
  "has_unseen": false
}
```

- Dos rachas: `strict` (día con training asignado exige TODAS sus runner sessions `finished`) y `flexible` (al menos una finished). Cada día trae DOS estados `completed|failed|skipped|pending`: `skipped` = día sin training asignado, sin instancia o **previo al alta del corredor en ese grupo** (no corta racha); `pending` = solo el día de hoy, en curso (no corta ni rompe).
- **`current`/`best` se computan sobre TODO el histórico hasta ayer**; `days` solo recorta el array de la ventana (que incluye HOY, siempre `pending`). La ventana de cálculo termina en ayer: hoy nunca modifica las rachas.
- `has_unseen` es de la sección `streaks` (ver §16.8).

### 16.2 NUEVO — `POST /users/{id}/gamification/seen` (marcar novedades vistas)

Self-only. Body: `{"section": "streaks|achievements|competitions", "team_id": 1}` — `section` obligatorio (whitelist, otro valor `400`), `team_id` **solo** se admite con `section="competitions"` (`400` en otra sección). Con `team_id` borra solo las filas de ese equipo; sin `team_id` limpia todas las de la sección. Cero filas por borrar = `200` no-op igual. `200` con:

```json
{"message": "novedades marcadas como vistas"}
```

### 16.3 NUEVOS — logros (catálogo, vitrina, estampas)

- **`GET /achievements/catalog`** — cualquier usuario autenticado (sin ownership). `200` con las 21 filas del catálogo (`{"data": [...]}`), cada fila `{id, family, name, description, icon_key, icon_name, threshold, unit}`:

  ```json
  {"data": [
    {"id": "streak_7", "family": "consistency", "name": "Racha de 7", "description": "7 días seguidos con entrenamiento completo", "icon_key": "streak_7", "icon_name": "fire", "threshold": 7, "unit": "days"}
  ]}
  ```

  `icon_key` es la clave semántica del logro (igual a `id`); `icon_name` es el nombre exacto de un glyph de `MaterialCommunityIcons` disponible en `@expo/vector-icons` `^15.0.3`, listo para pasar a la prop `name` (ej. `streak_7` → `fire`).

- **`GET /users/{id}/achievements`** — self-only. Merge catálogo + progreso: las 21 filas **siempre presentes**, con `unlocked_at: null` si no desbloqueado. `200`:

  ```json
  {
    "data": [
      {"achievement_id": "first_session", "current_level": null, "count": null, "unlocked_at": "2026-10-01T15:04:05Z", "last_unlocked_at": "2026-10-01T15:04:05Z"},
      {"achievement_id": "sessions_5", "current_level": null, "count": null, "unlocked_at": null, "last_unlocked_at": null}
    ],
    "has_unseen": true
  }
  ```

  Sin `omitempty`: `current_level` y `count` viajan **siempre `null` en v1** (regla de niveles es futura) y `last_unlocked_at` **replica** `unlocked_at` en v1.
- **`GET /users/{id}/stamps`** — self-only. `200` con `{"data": [{"id": 1, "type": "competition", "source_id": 3, "source_name": "Competencia 3", "granted_at": "2026-10-13T21:00:00Z", "count": 1}]}`. Vacía hasta que existan competencias cerradas (E4). **Nota: este GET no trae `has_unseen`** (único de la vitrina sin él).
- Los logros son **una vez, sin revoke**: una fila desbloqueada nunca se quita ni se re-timestampa. Al desbloquear llega un push best-effort (tipo `achievement_unlocked`) con `data.route "/achievements"` (placeholder).

### 16.4 NUEVO — `GET /teams/{id}/leaderboard`

Guard: miembro de algún grupo del team O owner (`403` otro caso). Query params **obligatorios** `metric` (`distance|duration|pace|peak_speed|sessions_count|attendance_count`, otro valor `400`) y `period` (`week|month|year|custom|all`, otro valor `400`); `custom` exige además `from` y `to` (`YYYY-MM-DD`, `from <= to`, `400`). Los demás períodos se derivan de "hoy" en TZ Cordoba (semana desde el lunes). `200`:

```json
{
  "rows": [
    {"user_id": 6, "name": "Ana Gómez", "avatar_url": "https://…?v=1690000000", "value": 21540.0, "rank": 1},
    {"user_id": 7, "name": "Ben Ruiz", "avatar_url": null, "value": 21540.0, "rank": 1},
    {"user_id": 8, "name": "Cara Diaz", "avatar_url": null, "value": 18000.0, "rank": 3}
  ],
  "viewer_rank": {"user_id": 9, "value": 5000.0, "rank": 7},
  "record": {"user_id": 6, "name": "Ana Gómez", "value": 21540.0, "achieved_at": "2026-10-06"}
}
```

- `rows`: **top 5**; ranks compartidos a igual valor exacto y la posición siguiente saltea N (1, 1, 3).
- Desempates: métricas de feedback a igual valor gana quien usó **menos entrenamientos contribuyentes**; `sessions_count` (empezó antes) y `attendance_count` (registró antes) desempatan por el instante de su última actividad.
- `viewer_rank`: posición del caller en el ranking completo; **`null` si no contribuyó al período** (incluye al owner, que nunca genera fila propia).
- `record` **solo con `period=all`** (ausente en los demás). Para `pace` el record es el **MEJOR ritmo — el más bajo**, no el máximo (las demás métricas sí son máximo). `achieved_at` es date-only `YYYY-MM-DD`.
- Unidades de `value`: distance = metros (SUM), duration = ms (SUM), pace = **s/km** (SUM duration / SUM distance del período, no promedio de ritmos), peak_speed = km/h (MAX), sessions/attendance = conteo. Sin actividad en el período: `200` con `rows: []` y `viewer_rank: null`.

### 16.5 NUEVOS — competencias (E4)

Máquina de estados: `pending_approval → active | rejected` (moderación del owner), `active → finished` (cierre manual). Tabla shape completa en `CompetitionResponse`:

```json
{
  "id": 3, "team_id": 1, "group_id": 2, "type": "metric", "metric": "distance",
  "start_at": "2026-10-01T00:00:00Z", "end_at": "2026-10-15T00:00:00Z",
  "route": null, "acceptance_radius_meters": null,
  "participants": [6, 7, 8], "created_by_user_id": 7, "created_by_role": "runner",
  "status": "active", "approved_by_user_id": 5, "rejection_reason": null,
  "winner_user_ids": [], "finished_at": null
}
```

- `type="metric"`: exige `metric` (distance|duration|pace|peak_speed) y `end_at` posterior a `start_at`; **NO** admite `route`/`acceptance_radius_meters`. `type="route"`: exige `route_geojson` (GeoJSON LineString) y `acceptance_radius_meters > 0`; **NO** admite `metric`. Todo eso es `400`.
- **`POST /teams/{id}/competitions`** → `200` con `{data: {…}}` (creador owner → `active` directo; corredor miembro → `pending_approval`). Participantes: mínimo 2, todos miembros activos del team, sin el trainer (`400` si falla). Caller fuera del team: `403`.
- **`PATCH /competitions/{id}/approve`** / **`/reject`** (body opcional `{"reason": "…"}`) → `200` con `{data}`; solo sobre `pending_approval` (`400` otro estado), guard owner del team (`403`). Push best-effort al creador en ambos casos (`competition_approved`/`competition_rejected`, `data.route "/teams/{id}"` placeholder).
- **`DELETE /competitions/{id}/cancel`** → `200 {"message": "competencia cancelada"}`; **solo el creador corredor**, solo sobre `pending_approval`; borrado físico.
- **`GET /teams/{id}/competitions?status=&group_id=`** → `200 {data: [CompetitionResponse], has_unseen}` — filtros opcionales (`status` fuera de whitelist `400`); `has_unseen` de la sección competitions **filtrado por ese team_id**. **El listado NO trae `progress`** (solo el detalle).
- **`GET /competitions/{id}`** → `200 {data: {…, progress}}`; `404` si no existe, `403` ajeno. Progreso en vivo on-demand: `type=metric` acumulado de la métrica por participante en `[start_at, end_at o now]` (`null` si no aportó); `type=route` mejor % de match hasta ahora (`0` sin intentos/GPS). Sin broadcast WS en esta consulta. **(§19 corrige la parte route:** mejor intento por atleta en el shape `{user_id, compliance_ratio, duration_ms, session_instance_id}`, y **los tres nulls cuando no hay intentos finished** — un `0` solo aparece si terminó sin puntos GPS; ver §19.6.)
- **`PATCH /competitions/{id}/close`** → `200` con `{data: {…, winner_user_ids, finished_at}}`. **Cierre SIEMPRE manual** (no hay cron): caller creador (trainer o runner) u owner; solo sobre `active` (`400` otro estado) y **solo cuando la ventana ya terminó** si hay `end_at` (`400` "no puede cerrarse todavía"). Winners: metric = mejor valor en ventana (para `pace` el más bajo) con **empate exacto = todos ganan**; route = mejor % de match con tie-break menor duración (duración exacta igual = todos ganan). Sin intentos → `finished` con `winner_user_ids: []` sin stamps ni pushes. El ganador recibe **stamp** (visible en `GET /users/{id}/stamps`, §16.3) y **todos los participantes** reciben unseen + push best-effort (`competition_finished`, `data.route "/competencias/{id}"`).

### 16.6 MODIFICADO (aditivo) — `POST /session-instances/:id/runner` acepta `competition_id`

Body suma `competition_id` **opcional** (int64). Si **no** viene: byte-idéntico a lo publicado en §12.1. Si viene, valida **antes de crear el intento** y cualquier falla es **`400`** (con `message` específico; nota: competencia inexistente es `400`, **no** `404`):

- "la competencia indicada no existe" / "la competencia no está activa" / "no sos participante de la competencia" / "la competencia todavía no empezó" / "la competencia ya terminó".

El intento queda tagueado en `runner_session.competition_id` (FK opaca). Al terminar el intento (`finished`) se emite el frame WS de §16.7.

### 16.7 NUEVOS frames WS de competencia

Por los canales `session:{id}` (el id es el **session instance id** del intento, mismo patrón de siempre):

```json
{"type":"update:competition_progress","channel":"session:88","payload":{"competition_id":3,"user_id":7}}
{"type":"control:competition_finished","channel":"session:88","payload":{"competitionId":3}}
```

- **`update:competition_progress`** — al terminar un intento tagueado; payload mínimo `{competition_id, user_id}` en **snake_case**; **sin exclusión del emisor** (el actor también lo recibe); sin contenido de métrica — refetch del detalle.
- **`control:competition_finished`** — al cerrar la competencia, por los canales de **todos los intentos registrados**; payload `{competitionId}` en **camelCase**; solo se emite si hay intentos (sin intentos, el push alcanza).
- **Convención distinta por familia de frame, a propósito:** los frames `update:*` server-originados usan snake_case, mientras que los `control:*` usan camelCase (igual que `control:message_created` con `{sessionMessageId}`, §13.4). No normalizar un lado contra el otro.

### 16.8 Catch-up de `has_unseen` (resumen por sección)

| Sección | Embebido en | Borra el punto rojo |
|---|---|---|
| `streaks` | `GET /users/{id}/streaks` | `seen {section:"streaks"}` |
| `achievements` | `GET /users/{id}/achievements` | `seen {section:"achievements"}` |
| `competitions` | `GET /teams/{id}/competitions` (por `team_id`) | `seen {section:"competitions", team_id}` (o sin `team_id` para todos) |

El punto rojo se **deriva de la existencia de filas unseen** — no hay contador ni estado extra. Las fuentes de filas: triggers de racha (reset o cruce de hito 10/20/50/100 hacia arriba), desbloqueo de logros, y cierre de competencias (todos los participantes, ganen o no).

## 17. Competencias de ruta: intake `POST /competitions/{id}/attempts` e instancia sintética (change `competencias-ruta-intake`)

Se superpone a §16.5/16.6/16.7: es aditivo para `metric` (sin cambios) y redefine cómo se abre y cierra el intento de una competencia `type="route"`. Todo lo del close/winners/stamps/unseen de §16.5 sigue valiendo salvo lo que se aclara acá.

### 17.1 Create route: validaciones de ruta (reemplaza el shape laxo de §16.5)

En `POST /teams/{id}/competitions` con `type="route"`, además del shape de §16.5:

- `route_geojson` debe ser un **LineString GeoJSON parseable** (`400` "la ruta GeoJSON no es válida" si no).
- **≤ 500 vértices** (`400` "la ruta admite hasta 500 puntos").
- Longitud total **≤ 100 km** (Haversine sumada sobre los vértices; `400` "la ruta no puede superar los 100 km").
- `acceptance_radius_meters`: **requerido**, rango válido **[5, 500] metros** (`400` "el radio de aceptación debe estar entre 5 y 500 metros") — **sin default backend-mandado**: si falta, `400`. El front debe **sugerir 50 m** en su UI.
- La ruta es **inmutable post-create**: no hay endpoint de edición de ruta (cambiarla = crear otra competencia).

Estas validaciones sustituyen el enunciado anterior "`acceptance_radius_meters > 0`" de §16.5 y el comportamiento previo de GeoJSON inválido detectado recién al matching (hoy rechaza con `400` en el alta).

### 17.2 NUEVO — instancia sintética compartida de la competencia route

Al crear una competencia route, **el backend** crea en la MISMA transacción una `session_instance` sintética (name "Competencia ruta N", description "Instancia sintética de la competencia de ruta", **sin día de calendario** — no aparece en ningún calendario ni banner) con un único `exercise_instance` "Corrida" (kind `velocidad_distancia`) y su link. El id se persiste en `competition.route_session_instance_id` (FK opaca, `NULL` en metric). Esa columna **viaja en `CompetitionResponse` como `session_instance_id` (nullable, `null` en metric — Gap 35, 2026-10-20)**: sirve para pedir `GET /session-instances/:id/feedback` de un intento viejo ya sincronizado (borrado de SQLite local) desde cualquier dispositivo. En listado y detalle.

Consecuencia clave: **todos los participantes corren sobre la MISMA session_instance** → el canal WS de la competencia es común — suscribirse a `session:{route_session_instance_id}` alcanza a todos los intentos (frames de §17.5).

### 17.3 NUEVO — `POST /competitions/{id}/attempts` (intake del intento)

Guards **en este orden**, cada uno sin tocar la escritura:

| Orden | Error | Mensaje |
|---|---|---|
| 1 | `404` | competencia inexistente |
| 2 | `400` | "solo las competencias de ruta admiten intentos" (`type != route`) |
| 3 | `400` | "la competencia no está activa" (`status != active`) |
| 4 | `403` | caller no está en `competition_participant` |
| 5 | `400` | doble intento (ver abajo) |

Acción: inserta la runner session `{session_instance_id: instancia sintética, athlete_user_id: caller, status: "wip", competition_id: id}` directamente, **sin gate presencial** (la instancia no pertenece a ningún día) y **sin ventana temporal** (route no usa `start_at`/`end_at` para el intento).

```json
{
  "message": "intento registrado",
  "data": {
    "id": 120,
    "session_instance_id": 88,
    "athlete_user_id": 7,
    "status": "wip",
    "start_date": "2026-10-13T18:30:00Z",
    "end_date": null,
    "competition_id": 3
  }
}
```

OJO: `data` es el runner session plano — la clave del recurso es **`id`**, no `runner_session_id`. Mismo shape que `POST /session-instances/:id/runner` (§12.1) con `competition_id` poblado.

- **Sin reintentos:** un intento por participante. El `400` de doble intento ("ya tenés un intento registrado en esta competencia") aplica tanto por pre-check como ante una segunda request repetida; la unicidad real la garantiza el unique `(session_instance_id, athlete_user_id)` de runner_session (todos los intentos comparten instancia, así que el unique de siempre ya arbitra). Un intento `interrupted` también bloquea: **no hay reset ni re-apertura** en v1.
- **El finish sigue siendo `PATCH /session-instances/:id/runner`** (§12.1/§16.6): nada nuevo en el servicio de feedback; al quedar `finished` con `competition_id` poblado se emite el frame de §17.5.
- La competencia `metric` **NO cambia**: sigue abriendo intentos vía §16.6 (runner session normal con `competition_id`); `POST attempts` sobre una metric responde `400` (order 2).

### 17.4 MODIFICADO — cierre route sin guard de ventana

El guard "no puede cerrarse todavía" (cerrar con `end_at` en el futuro → `400`) ahora aplica **SOLO a `type="metric"`**. En route **no hay guard de `end_at` para cerrar**: el creador/owner cierra cuando decide, con la ventana llena de intentos o antes. El resto del close de §16.5 es byte-idéntico (winners por match %, stamps, unseen, pushes, `400` fuera de `active`, `403` ajeno, sin intentos → winners vacía).

### 17.5 Frames WS sin canal nuevo

Los 2 frames de §16.7 siguen siendo todos los del intento; **no se agrega canal ni frame nuevo** para el intento en curso:

- `update:competition_progress {competition_id, user_id}` — al terminar cada intento, por el canal común `session:{route_session_instance_id}` (todos los participes lo ven, sin exclusión del emisor).
- `control:competition_finished {competitionId}` — al cerrar, por el canal de la instancia (único, compartido por los intentos).
- **Sin leaderboard en vivo mid-attempt**: mientras el intento está en `wip` no hay broadcast de nada (ni ranking ni traza GPS); el resultado live del detalle sale on-demand en `GET /competitions/{id}` (§16.5) y el resultado final viaja post-close con `control:competition_finished` + refetch.

## 18. Seguridad y límites: pagos, rate limit, body limit y revocación de sesiones (change `optimizaciones-y-seguridad-api`)

Cambios de comportamiento que el front puede chocar. Verificados contra el código final de la rama. **Todo lo que no está acá NO cambia**: `/auth/user` sigue público y con su shape, `POST /payments/test-card-token` sigue vivo (sandbox), los webhooks de MP siguen exentos de rate limit, y ninguna respuesta de éxito cambió de shape.

### 18.1 `GET /payments/:id` y `GET /payments/mp/:id`: nuevo `404` para pagos ajenos

Estos GET ahora exigen que el caller sea parte del pago (pagador o vendedor). Un usuario autenticado que consulta el pago de otro recibe `404` `"Pago no encontrado"` (no 403 — no se confirma la existencia).

- **El polling del pagador NO cambia**: su ownership viaja por la cuota (`installment.user_id`), así que el flujo de Checkout Brick (consultar el estado de un pago recién creado) sigue funcionando igual.
- Dónde SÍ puede chocar: si el front usa estos endpoints para mostrar pagos de un **tercero** (ej. listados del entrenador ya cubiertos por `GET /payments/received` — no tocar), hoy recibiría 404. No hay caso legítimo conocido; los 404 nuevos solo afectan consultas de pagos ajenos.

### 18.2 Rate limit en rutas públicas sensibles: `429`

`POST /auth/register`, `POST /auth/login`, `POST /auth/refresh`, `GET /auth/user`, `POST /auth/forgot-password` y `POST /auth/reset-password` llevan un rate limiter por IP: **30 requests/minuto, burst 10** (hardcodeado, sin env). Superado el cupo → `429`:

```json
HTTP 429
{"status_code": 429, "code": "too_many_requests", "message": "demasiadas solicitudes, intentá de nuevo más tarde"}
```

- La cuenta es **por IP y en memoria del proceso**: un deploy/restart la resetea, y retries automáticos del front ante 429 deben ir con backoff (el límite es fijo, no negociable por request).
- Webhooks de MP (`/payments/webhook`, `/mercadopago/webhook/connect`) y el gateway WS **no** pasan por el limiter — sin cambio ahí.

### 18.3 Body > 10MB: `413` crudo (sin shape `apierror`)

Todo request con body de más de **10 MB** es rechazado globalmente por middleware antes del routing. El `413` lo emite gin directamente con **body vacío** (no el shape `apierror.APIError` habitual): el front no debe intentar parsear el body del error como APIError. Los uploads de foto/ícono tienen su propio límite menor (5 MB) que sigue cortando antes — para ellos nada cambia.

### 18.4 Cambio/restablecimiento de contraseña revoca TODOS los refresh tokens

`PATCH /users/{id}/password` (cambio con sesión) y `POST /auth/reset-password` (restablecimiento por OTP) ahora revocan todos los refresh tokens activos del usuario (todos los dispositivos). El refresh siguiente → rechazo genérico (mismo error que un token inválido cualquiera).

- El front debe: al fallar el refresh, **cerrar sesión y mandar a re-loguear** (no reintentar).
- Si el usuario cambia su contraseña, sus **otros dispositivos** también quedan fuera: es a propósito (S6). Si la UI muestra "cambiaste tu contraseña", puede avisar que se cerraron las demás sesiones.

### 18.5 Mensajería de sesión: tope de 100 destinatarios

`POST /session-instances/:id/messages` con `recipient_mode="multiple"` y más de **100** `recipient_user_ids` → `400` con message `"datos inválidos: los destinatarios no pueden superar 100"`. Antes no había tope. `all` y `direct` sin cambio.


## 19. NUEVOS — intentos múltiples en competencias de ruta (Gap 36, change `competencias-ruta-intentos-multiples`)

Modifica §17 (`competencias-ruta-intake`): de "un intento por atleta sobre una instancia compartida" a "N intentos por atleta (según límite), cada uno su instancia". Shapes verificados contra el código de la rama. Lo de metric NO cambia en nada de esto.

### 19.1 Create con `max_attempts` (solo route)

`POST /teams/{id}/competitions` con `type="route"` acepta `max_attempts` opcional (entero **≥ 1**, sin tope superior; `0` o negativo → `400` "max_attempts debe ser un entero mayor o igual a 1"; **no-entero → `400` de binding** de Gin, sin el message de validación de negocio). **Ausente o null = sin límite.** En `type="metric"` el campo NO puede venir: `400` "type=metric no admite max_attempts". **Inmutable post-create** (no hay edición de competencia).

### 19.2 `CompetitionResponse`: `max_attempts`, `attempts_used`, `can_attempt`

Tres campos nuevos en detalle y listado (y en las mutaciones: approve/reject/close, y en el create — **no** en `DELETE /cancel`, que responde solo `{"message"}`):

- `max_attempts` (`number|null`): el límite seteado en el create; `null` = sin límite; siempre `null` en metric.
- `attempts_used` (`number|null`): **caller-scoped** — cantidad de intentos (cualquier status) del caller sobre la competencia. `0` si es participante sin intentos; `null` si la competencia no es route **o** el caller no participa. En el listado es batch (1 query extra, mismo significado por competencia).
- `can_attempt` (`boolean`): **SIEMPRE presente** (nunca omitted). `true` solo si type=route && status=active && caller participante && no llegó al límite. En cualquier otra combinación `false` (incluye metric y no-participante).

### 19.3 `POST /competitions/{id}/attempts`: N intentos

El `400` "doble intento" de §17.3 **desaparece** (solo queda como rama física del ON CONFLICT del intento 1). Mecánica nueva, dentro de UNA transacción:

1. `SELECT ... FOR UPDATE` de la fila de competencia (serializa intentos concurrentes — el límite ya no lo arbitra el unique de runner_session, porque los intentos 2+ viven en instancias distintas).
2. COUNT de runner sessions con `competition_id` del caller (**cualquier status**: wip, finished, interrupted — un intento trunco consume turno y no hay reset).
3. Si `max_attempts` está seteado y count ≥ límite → `400` **"llegaste al límite de intentos de esta competencia"**.
4. Intento 1 (`count == 0`): reuse de la instancia compartida de §17.2, semántica idéntica a antes (incluido el `ON CONFLICT DO NOTHING` como respaldo).
5. Intento 2+: crea una **session_instance NUEVA** en la misma transacción — name `"Competencia ruta N (intento M)"` (N = id de la competencia, M = count+1), description "Instancia sintética de la competencia de ruta", sin día de calendario, con su propio `exercise_instance` "Corrida" (velocidad_distancia, link main/repeat 1/rest 0) — e inserta la runner session sobre esa instancia nueva.

Cualquier fallo posterior a la creación de la instancia → **rollback total** (no queda instancia huérfana). Respuesta 201 con runner session plano sin cambios (§17.3). La respuesta de intento 2 viaja con el `session_instance_id` de la instancia nueva (no el de la compartida).

### 19.4 Autorización WS por instancia de intento

La 3ª rama de acceso a instancia (`HasInstanceAccess`, §11/§12) se extiende con un `OR EXISTS`: además del ancla `route_session_instance_id` (ruta de siempre), ahora el **atleta dueño** del `runner_session` tagueado con `competition_id` accede a la instancia de **su propio intento** (**cualquier status del intento**, sin filtro). La instancia compartida del intento 1 sigue accesible a todos los participantes por el ancla. Cada lado del OR mantiene su participant-check propio. Singular y batch espejo idénticos (no pueden divergir). Efecto: el canal `session:{session_instance_id}` de **cada intento 2+** es accesible solo para el atleta dueño de ese intento con la misma suscripción de §11 — otro participante no accede a la instancia ajena; el cierre le llega por los canales de sus propios intentos (o por el push/refetch).

### 19.5 NUEVO — `GET /competitions/{id}/attempts`

Guard: `404` si la competencia no existe (antes de todo), `403` si el caller no es miembro del group del team ni owner. Sin query `athlete_user_id` lista los intentos del **caller**; con `?athlete_user_id=X` (entero positivo, `400` si inválido) los de X — cualquier miembro puede consultar los de otro. **Atleta pedido que no es participante** → `200` con `data: []` (no es error). Orden **id ASC** (cronológico = número de intento).

```json
{
  "data": [
    {
      "id": 120,
      "session_instance_id": 88,
      "status": "finished",
      "started_at": "2026-10-13T18:30:00Z",
      "ended_at": "2026-10-13T19:05:12Z",
      "distance_meters": 5234.5,
      "compliance_ratio": 92,
      "duration_ms": 2112000
    }
  ]
}
```

Null-rules por ítem:

- `distance_meters`: SUM de la distancia del feedback (workout_feedback activo) del atleta sobre esa instancia; **null si no hay feedback**.
- `compliance_ratio`: matching on-demand de §17 (mismos samples/MatchPercent), **escala 0..100** (fracción × 100; `100` = match perfecto); **null salvo `status="finished"` y `type=route`** (en competencias metric el matching no computa aunque el intento esté finished — no hay ruta que matchear); `0` si terminó sin puntos GPS.
- `duration_ms`: `ended_at - started_at` calculado server-side; **null en wip** (o si falta `ended_at`).
- `started_at`/`ended_at` equivalen a `start_date`/`end_date` de runner session.

Sin `has_unseen` (el unseen de competencias es por team y lo cubre el listado de §16).

### 19.6 `progress` del detalle (route): shape nuevo

En `GET /competitions/{id}` con `type="route"`, cada ítem de `progress` dejó de ser `{user_id, value}` y ahora es **el mejor intento del atleta** (máximo compliance_ratio de sus intentos; empate intra-atleta → menor duration_ms):

```json
{
  "user_id": 31,
  "compliance_ratio": 95,
  "duration_ms": 2112000,
  "session_instance_id": 90
}
```

- Participante sin intentos finished (un intento wip/interrupted ya registrado también da los tres nulls): `{user_id, compliance_ratio: null, duration_ms: null, session_instance_id: null}` — sigue apareciendo.
- Ordenado por `user_id` ASC. `compliance_ratio` en **escala 0..100** (`100` = match perfecto — es una fracción de match × 100).
- `metric` queda byte-idéntico: `{user_id, value}`.

Como swag no resuelve la interfaz de `progress`, el swagger documenta el shape exacto de ambas variantes en la **description** del endpoint de detalle.

### 19.7 `winner_user_ids` al cerrar

Close route: primero se reduce al mejor intento de cada atleta (un atleta **nunca** duplica aunque 2 de sus intentos alcancen el mejor pct — antes habría duplicado); comparación entre atletas: mayor pct, empate → menor duración; **empate exacto en (pct, duración) entre atletas → todos ganan**. `winner_user_ids` es **determinista, ordenado por user_id ASC**.

### 19.8 Lo que NO cambia

- **Frames WS de competencia** (§17.5): ni canal ni frame nuevos; siguen `update:competition_progress` post-finish y `control:competition_finished` al close, por el canal de la instancia implicada (post-19.4 el participante puede estar suscripto a la de su propio intento).
- **Finish del intento**: sigue `PATCH /session-instances/:id/runner`; nada nuevo en feedback/runner (§12.1/§16.6).
- **Cancel/reject**: solo sobre `pending_approval`; limpian ÚNICAMENTE la instancia compartida (para entonces nunca hubo intentos — intentos solo existen en `active`). No se crean instancias a limpiar post-close.
- **Epílogo UI**: los intentos (limitados o no) no borran/reabren la instancia compartida; los intentos 2+ son instancias nuevas sin día de calendario (no aparecen en banner ni calendar — solo vía feedback/WS/attempts).
- **Unseen/stamps/pushes del close**: byte-idénticos a §16.5 (winners nuevo cálculo, efectos iguales).


## 20. NUEVO — estado de cuota batch por equipo (Gap 41, change `gap-41-team-subscriptions-batch`)

`GET /api/v1/teams/{id}/subscriptions` devuelve, en una sola consulta, el estado de cuota de todos los corredores activos del equipo. Solo lo puede llamar el owner del equipo o un `team_user` activo con `role_in_team='entrenador'`; cualquier otro usuario recibe `403`. Equipo inexistente → `404`.

```json
{
  "team_id": 3,
  "membership_fee": 1500,
  "members": [
    {
      "user_id": 12,
      "status": "active",
      "subscription_status": "active",
      "has_debt": false,
      "init_amount": 1500,
      "paid_installments": 2
    },
    {
      "user_id": 15,
      "status": "overdue",
      "subscription_status": "active",
      "has_debt": true,
      "init_amount": 1500,
      "paid_installments": 1
    },
    {
      "user_id": 18,
      "status": "first_payment_pending",
      "subscription_status": "first_payment_pending",
      "has_debt": false,
      "init_amount": 1500,
      "paid_installments": 0
    }
  ]
}
```

- `status` es el valor listo para el badge: `active`, `overdue` o `first_payment_pending`. Mapeo frontend: `active` → activo, `overdue` → vencido, `first_payment_pending` → en prueba.
- `subscription_status` es el valor crudo de la membresía (`active`/`first_payment_pending`; legado vacío se normaliza a `active`).
- `has_debt` es `true` si hay una cuota pendiente vencida o el ciclo de membresía ya venció. Un equipo gratis devuelve `status='active'` y `has_debt=false`.
- `members` incluye **solo corredores activos** (no owner ni entrenadores) y puede venir vacío (`[]`). No trae nombres: el frontend ya los tiene en el roster.
- El endpoint self-only `GET /api/v1/users/{id}/teams/{team_id}/subscription` no cambia.

## 21. Tiers del corredor: sin catálogo ni cambio de tier (Gap 42, change `gap-42-tiers-corredor`)

El rol `corredor` deja de tener tiers pagos y suscripciones de tier. Los shapes HTTP no cambian; cambian las respuestas y los errores de los endpoints de tiers.

- `GET /api/v1/tiers?role_id=<corredor>` devuelve `200` con `[]`. El frontend no debe mostrar catálogo, badge de tier ni la acción “Mejorar tier” para el corredor.
- `GET /api/v1/tiers` sin `role_id` tampoco incluye tiers del corredor (el tier base es soporte interno y no se expone).
- `POST`/`PUT`/`DELETE /api/v1/tiers` para corredor responden `400` con `"el rol corredor no admite tiers"`.
- `POST /api/v1/users/:id/roles` con `tier_id` explícito para corredor responde `400` con `"el rol corredor no admite tiers"`. Sin `tier_id` sigue asignando el tier base interno.
- `PUT /api/v1/users/:id/roles/:role_id/tier` para corredor responde `400` con `"el rol corredor no admite cambios de tier"`.
- `GET /api/v1/auth/permissions` no cambia: el corredor sigue resolviendo los permisos de su tier base interno.
- **El entrenador no cambia:** conserva catálogo de tiers, asignación con `tier_id` y cambio de tier sin modificaciones.

Acción frontend: ocultar el catálogo/badge/acción de tier para usuarios con rol corredor y manejar `[]` como estado normal (no como error). El cambio de UI se hace en `paceron-frontend`; este repo solo garantiza el contrato de arriba.

## 22. Performance y estabilidad: autorización y montos (change `optimizaciones-performance-estabilidad`)

Cambios de comportamiento **confirmados en el código final** de la rama `feature/gap-42-y-performance` (base `e01166b`). Spec: `openspec/changes/optimizaciones-performance-estabilidad/`. **Ningún shape HTTP/DTO cambió**: las respuestas exitosas y los bodies de error mantienen su estructura (`apierror.APIError` donde ya se usaba). Lo observable son **códigos nuevos** en escrituras que antes no validaban acceso/monto, y el mismo push de cierre con menor latencia.

### 22.1 Feedback: acceso a la instancia en create/update/lectura

- `POST /workout-feedback`: ahora exige que el caller **y** el atleta efectivo tengan acceso a `assigned_session_id` → `403` (`"no tenés permisos para operar sobre este feedback"`). Además:
  - `assigned_exercise_id` debe pertenecer a la instancia → `400` (`"datos inválidos: assigned_exercise_id no pertenece a la sesión asignada"`).
  - Si viene `team_id`, debe coincidir con el equipo efectivo derivado de la instancia; si no coincide (o la instancia no tiene equipo) → `400` (`"datos inválidos: team_id no coincide con el equipo de la sesión asignada"`). Si no viene, el backend persiste el derivado. El equipo efectivo ahora se deriva, en este orden: día de calendario → competencia route que ancla la instancia compartida (`route_session_instance_id`) → competencia route del `runner_session` del intento 2+. Por eso el feedback de un intento route (incluidos los intentos 2+) ya persiste `team_id` y el entrenador dueño puede leerlo con `GET /session-instances/:id/feedback` sin cambios de shape.
- `PUT /workout-feedback/:id`: si el payload cambia `assigned_session_id`, `assigned_exercise_id` o `team_id`, aplica los **mismos guards** (`403`/`400`). Cierra el bypass que permitía mover un feedback a una instancia ajena. Si no cambia ninguno, no hay validación extra ni cambio de comportamiento.
- `GET /session-instances/:id/feedback`: ahora exige que el caller tenga acceso a la instancia → `403` (antes no validaba el acceso del caller). El shape y los filtros (`athlete_user_id`) no cambian.

### 22.2 Runner sessions: acceso del atleta efectivo

`POST`, `PATCH` y `GET /session-instances/:id/runner` exigen que el atleta efectivo (self o el que indica un entrenador) tenga acceso a la instancia → `403` con `"no tenés permisos para operar sobre este estado de sesión"`. Cuando el caller actúa sobre otro atleta, además se exige el acceso **propio** del caller: un coach sin acceso a la instancia ya no puede operar sobre el atleta → `403`, aunque el atleta tenga acceso. La autorización es la misma de `HasInstanceAccess` (día/grupo, feedback activo o competencia route; en intentos 2+ solo el atleta dueño del intento).

Orden exacto de guards en `POST`: `404` instancia inexistente → `403` atleta ajeno (regla previa) → `403` caller/atleta sin acceso a la instancia → `409` del gate presencial (`session_closed`/`session_not_opened`, §12.2). En `PATCH`/`GET`, el `404` de instancia inexistente va **antes** del `403` de acceso (y de resolver el atleta), y el `403` de acceso va antes de leer/escribir. Los intentos de competencia siguen funcionando (la regla de acceso incluye las instancias de ruta). Shapes y transiciones sin cambios (§12.1/§16.6).

### 22.3 Pagos: ownership de preferencia y montos de cuota

- **`POST /payments` con `preference_id` ajeno:** ahora `404` genérico (`{"status_code":404,"code":"Not found","message":"Error al procesar el pago"}`) sin mutar el pago. Antes podía marcarlo `in_process`. El polling legítimo del pagador no cambia (el ownership viaja por la cuota).
- **`POST /payments` con cuota:** si `transaction_amount` no coincide con el monto de la cuota (tolerancia ±0.01), `400` **antes** de crear el pago o llamar a MP. Body: `"Error al procesar el pago"`.
- **`POST /payments/preference` con `installment_id`:** la suma de `items` debe coincidir con el monto de la cuota (tolerancia ±0.01); si no, `400` (`"el monto del pago no coincide con el de la cuota"`) y no se crea preferencia ni fila de pago.
- **Webhook de MP:** si un pago **aprobado** con `installment_id` trae un monto distinto al de la cuota (under u over), el backend **no marca el pago como `approved`**, no aplica la cuota y responde `500 {"message":"error processing"}` para que MP reintente/alerte. El resto de errores del webhook conserva el `200` histórico. Consecuencia frontend: un pago puede quedar en su estado previo hasta conciliación; no asumir que "MP aprobó" implica "cuota pagada" sin releer el estado local.
- Flujos sin cuota (`concept=order`) y Checkout Brick con montos correctos quedan iguales.

### 22.4 Lo que NO cambia

- Shapes de éxito y bodies de error `apierror.APIError` existentes; ningún campo se renombró ni se quitó.
- Push del cierre de competencia: mismo contenido, solo se envía en lotes (límite Expo de 100) y fuera del request.
- Endpoints de calendario, permisos, dashboard y gamificación: mismos contratos; las optimizaciones (lecturas batch, menos round-trips) son internas y no alteran valores ni códigos.

## 23. NUEVO — estado batch de participantes de una sesión en vivo (Gap 47, change `session-participants-status`)

Cierre del Gap 47: la pantalla en vivo del entrenador ya no necesita resolver `runner_session` y feedback atleta por atleta. **Todo aditivo** — `GET /session-instances/{id}/runner` y `GET /session-instances/{id}/feedback` siguen vivos e intactos; ningún shape existente cambió. El endpoint nuevo hace un número constante de lecturas (5), independiente del tamaño del roster.

### 23.1 Endpoint y autorización

**`GET /api/v1/session-instances/{id}/participants-status`** — autenticado.

- Solo owner del equipo de la sesión o miembro no eliminado con rol efectivo `entrenador`. Un corredor, un miembro común o un usuario ajeno recibe `403`.
- `id` inválido o no positivo → `400` (`apierror.APIError`).
- Instancia sin asignación de calendario, o con grupo/equipo soft-deleted → `404`. `teams.status` no es gate, igual que en el resto de las lecturas de instancias.
- Errores internos → `500` con mensaje genérico (`"error interno"`), sin filtrar detalles de SQL.
- La convención de rol es la de `EffectiveTeamRole`: una membresía `team_users.status='inactive'` con `deleted_at IS NULL` conserva el rol, consistente con asistencia y feedback.

### 23.2 Respuesta

```json
{
  "data": {
    "session_instance_id": 123,
    "team_id": 45,
    "group_id": 67,
    "participants": [
      {
        "athlete_user_id": 1001,
        "runner_session": {
          "id": 9001,
          "session_instance_id": 123,
          "athlete_user_id": 1001,
          "status": "wip",
          "start_date": "2026-11-30T18:00:00Z",
          "end_date": null,
          "competition_id": null
        }
      },
      {
        "athlete_user_id": 1002,
        "runner_session": null
      }
    ],
    "feedback": [
      {
        "id": 7001,
        "assigned_session_id": 123,
        "assigned_exercise_id": 55,
        "athlete_user_id": 1001,
        "set_number": 1,
        "completion_status": "completed",
        "updated_at": "2026-11-30T18:04:00Z",
        "ended_at": "2026-11-30T18:03:00Z"
      }
    ]
  }
}
```

- `participants` tiene **un elemento por miembro activo del grupo** de la asignación (`group_users` con `deleted_at IS NULL` y `date_end` nulo o futuro), deduplicado y ordenado por `athlete_user_id`. Incluye atletas que todavía no iniciaron: `runner_session` viene `null`.
- `runner_session` replica el shape individual (`id`, `session_instance_id`, `athlete_user_id`, `status`, `start_date`, `end_date`, `competition_id`); `competition_id` viaja `null` explícito.
- `feedback` es un **resumen mínimo** de los feedbacks activos de la sesión, filtrado a atletas del roster y ordenado por `athlete_user_id`, `assigned_exercise_id`, `set_number`, `id`. No incluye nombre, email, foto ni otros datos de perfil.
- `assigned_exercise_id` es el `exercise_instance_id` de la sesión (misma semántica que el feedback actual), no el id del catálogo.
- No hay `resolved_set_count` ni contador redundante: el frontend deriva el progreso de las filas de `feedback`.
- `participants` y `feedback` siempre son arrays (`[]`), nunca `null`.
- Para la revisión detallada de una serie sigue usándose `GET /session-instances/{id}/feedback?athlete_user_id=<id>`; este endpoint es sólo el feed en vivo.

**Acción frontend:** reemplazar el fan-out de bootstrap/polling por esta llamada y conservar el WebSocket como vía de actualización inmediata. Un roster grande ya no multiplica requests desde el teléfono.
