# Design

## Context

Ver `proposal.md` — Why. La pantalla en vivo del entrenador ya tiene el roster del grupo y usa WebSocket para eventos en vivo, pero el bootstrap y el polling de respaldo resuelven `runner_session` y feedback atleta por atleta. El backend ya cuenta con las piezas reutilizables: asignación de calendario por `session_instance_id`, `group_users` activos, `runner_session` por atleta y feedback activo por `assigned_session_id`.

## Goals / Non-Goals

**Goals:**

- Una sola llamada para estado, progreso y eventos mínimos de feedback.
- Autorización explícita de owner/entrenador sin reutilizar la matriz de atleta individual.
- Consultas constantes, con proyecciones mínimas y sin N+1.
- Contrato aditivo y estable para que el frontend reemplace el fan-out sin tocar los endpoints actuales.

**Non-Goals:**

- Reemplazar el WebSocket ni definir la frecuencia de polling del frontend.
- Incluir identidad visual (nombre, foto) o datos sensibles en la respuesta.
- Cachear respuestas o persistir un snapshot del estado.
- Cambiar `GET /session-instances/{id}/runner` o el endpoint de feedback.

## Decisions

### D1 — Servicio y controller dedicados

Se agrega un servicio `SessionParticipantsStatusService` y un controller propio para el endpoint, en lugar de ampliar `RunnerSessionService`. Así la autorización batch (owner/entrenador sobre un equipo) queda aislada de la autorización individual existente (self o owner sobre un atleta), y los tests de ambos caminos no se acoplan.

Alternativa descartada: agregar el método a `RunnerSessionService`; obligaría a inyectarle DAOs de calendario, grupos y feedback y mezclaría dos matrices de autorización.

### D2 — Resolver asignación y equipo en una lectura

Se agrega una lectura de asignación por `session_instance_id` que devuelve el día y el `team_id` del grupo en la misma consulta. Si no hay asignación, el grupo está soft-deleted o el equipo está soft-deleted, el endpoint responde `404`; `teams.status` no se filtra, igual que en el acceso existente a instancias. Se conserva el criterio existente de relación 1:1 por diseño (primera fila por `id` si hubiera una anomalía).

Alternativa descartada: resolver día y luego grupo/equipo con lecturas separadas; suma round-trips sin mejorar la corrección.

### D3 — Autorización por rol efectivo del equipo

Después de resolver el equipo, se usa el rol efectivo existente (`owner` o miembro no eliminado con `role_in_team = 'entrenador'`). `EffectiveTeamRole` no mira `team_users.status`, a propósito, para no cambiar quién queda autorizado: una membresía `inactive` con `deleted_at IS NULL` conserva el rol, igual que en asistencia y en el resto del acceso a instancias. Si el equipo no existe se responde `404`; si el rol no es `entrenador`, `403`. No se exige pertenencia al grupo: un owner o entrenador del equipo puede supervisar cualquier grupo del mismo equipo.

Alternativa descartada: reutilizar `HasInstanceAccess`, que autoriza también a corredores y a participantes de competencias; ese alcance es más amplio que el pedido.

### D4 — Roster activo del grupo

El roster son las membresías activas de `group_users` del grupo de la asignación (`deleted_at IS NULL` y `date_end` nulo o futuro). Se devuelve un elemento por miembro, aunque no tenga `runner_session`. El orden se fija por `athlete_user_id` ascendente para que la respuesta sea determinista; el frontend puede reordenar con su roster local.

Alternativa descartada: devolver solo atletas con `runner_session`; impediría distinguir “no empezó” de “no está en el roster”.

### D5 — `runner_session` batch

Se agrega una lectura de todas las filas de `runner_session` de la instancia. El servicio las indexa por `athlete_user_id`. El DTO `ParticipantRunnerSession` replica el shape actual de `RunnerSessionResponse` (incluido `competition_id` con `null` explícito), con `null` en `runner_session` cuando no existe fila.

Alternativa descartada: una consulta por atleta; es exactamente el N+1 que el cambio elimina.

### D6 — Feedback batch con proyección mínima

Se agrega una lectura de feedback activo por `assigned_session_id` con solo las columnas que necesita el feed: `id`, `assigned_session_id`, `assigned_exercise_id`, `athlete_user_id`, `set_number`, `completion_status`, `updated_at`, `ended_at`. `assigned_exercise_id` conserva la semántica actual: es el `exercise_instance_id` de la sesión, no el id del catálogo. El orden es determinista por `athlete_user_id`, `assigned_exercise_id`, `set_number` e `id`. El servicio filtra los eventos a los atletas del roster para no exponer feedback de exmiembros y mantener la paridad con el fan-out actual. Este array es un resumen para la pantalla en vivo; el DTO completo de revisión sigue saliendo del endpoint de feedback existente. No se agrega un contador de series: el frontend lo deriva de las filas.

Alternativa descartada: reutilizar el listado completo de feedback con todos los campos y `PointsCount`; agrega datos que la pantalla en vivo no usa y no aporta al objetivo.

### D7 — Contrato de respuesta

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

`participants` y `feedback` son arrays no nulos. `runner_session` es `null` o el objeto completo del contrato individual. Los eventos de feedback usan los mismos nombres que el DTO existente para que el normalizador del frontend pueda reutilizarse, pero son un subconjunto: la revisión detallada sigue usando `GET /session-instances/{id}/feedback?athlete_user_id=...`.

### D8 — Sin caché ni cambios de estado

La operación es de solo lectura. No se agregan cachés, snapshots, columnas ni migraciones. La fuente de verdad sigue siendo `runner_session` y `workout_feedback`; el frontend decide cuándo consultar y el WebSocket sigue siendo la vía de actualización inmediata.

### D9 — Verificación de costo constante

Los tests de servicio contarán las lecturas de los DAOs y comprobarán que el número no cambia entre un roster de 1 y uno de 50. Los tests de DAO con PostgreSQL real verifican las filas devueltas, el filtrado de membresías y el orden. Los tests de controller cubren 200/403/404 y la forma JSON.

## Risks / Trade-offs

- [Respuesta más grande que un GET individual] → Se proyectan solo los campos del feed y se evita `PointsCount`; el frontend puede seguir usando el WebSocket y ajustar su polling.
- [Un roster muy grande puede elevar el payload] → El número de queries es constante y los arrays son acotados al roster y al feedback de la sesión; no se agregan datos de perfil.
- [Un equipo o grupo soft-deleted deja la sesión inaccesible] → Se responde `404`, igual que otras lecturas de calendario; no se expone información de entidades borradas.
- [Cambios futuros en la forma de `RunnerSessionResponse`] → `ParticipantRunnerSession` replica los nombres actuales, con `competition_id` sin `omitempty`; el DTO mínimo de feedback conserva los nombres actuales.
- [Anomalía de más de una asignación por instancia] → Se conserva la primera por `id` y se documenta; el modelo mantiene la relación 1:1.

## Migration Plan

1. Agregar lecturas DAO y servicio con tests, sin tocar endpoints existentes.
2. Registrar el endpoint y regenerar Swagger.
3. Publicar backend; clientes viejos no se ven afectados.
4. El frontend puede migrar cuando quiera; si se revierte el backend, el endpoint deja de existir y el frontend vuelve a su fan-out actual.
5. No hay migración de datos ni rollback de esquema.

## Open Questions

Ninguna.
