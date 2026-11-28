## Why

`TeamSearchPreviewModal` (búsqueda de equipos) intenta mostrar el detalle completo de un equipo antes de unirse, pero hoy no tiene un contrato que garantice grupos ni roster: usa `GET /teams/{id}` para los datos generales y, para grupos y corredores, depende de `GET /groups?team_id&user_id` + `GET /teams/{id}/users`, ambos cerrados a miembros. La UI degrada mostrando "El equipo no expone sus grupos / corredores antes de unirte", así que la vista previa nunca es realmente completa para un no-miembro (Gap 46 de `paceron-frontend/docs/BACKEND_API_GAPS.md`).

## Objetivo

Agregar un endpoint autenticado `GET /api/v1/teams/{id}/preview` que devuelva, en una sola respuesta, el equipo, sus grupos y su roster público para cualquier usuario autenticado, incluido un no-miembro, sin relajar los permisos de los endpoints existentes.

## What Changes

- Nuevo `GET /api/v1/teams/{id}/preview` (auth requerida, membresía no requerida), solo para equipos `visible=true`: un equipo no visible responde `404` como si no existiera.
- Respuesta única: `team` (`team.TeamResponse`, incluye `can_receive_payments`), `groups` (`group.GroupResponse[]`) y `members` (roster público con `user_id`, `name`, `surname`, `photo_url`, `group_ids`, `joined_at`).
- El roster público NO expone `email`, `role_in_team` ni `status`, y solo incluye `team_users` activos (`deleted_at IS NULL AND status = 'active'`); una membresía con `subscription_status=first_payment_pending` sigue contando.
- Si `show_groups_to_runners` es `false`, el endpoint devuelve `groups: []` y `group_ids: []` para todos los miembros.
- `GET /teams/{id}/users` y `GET /groups?team_id&user_id` mantienen exactamente sus permisos actuales (solo miembros).
- Lecturas batch: equipo, grupos, membresías activas de equipo, membresías de grupo y perfiles de usuario; el costo no escala con la cantidad de miembros.
- Errores: `400` ID inválido, `404` equipo inexistente o no visible, `500` error interno.

## Capabilities

### Added Capabilities

- `team-public-preview`: vista previa pública y autenticada de un equipo (equipo + grupos + roster público).

## Alcance

- DTOs en `cmd/api/domains/team`, método en `TeamDelegate` + `teamUserService`, handler en `TeamController`, ruta y wiring en `app.go`.
- Swagger del endpoint nuevo.
- Tests de acceso de no-miembro, visibilidad, comportamiento de `show_groups_to_runners`, roster activo, errores, payload, listas vacías serializadas como `[]`, no filtración de email, conteo constante de queries y no regresión de los endpoints member-only.

## No alcance

- No se relaja ni se duplica la autorización de `GET /teams/{id}/users` ni de `GET /groups?team_id&user_id`.
- No se agrega paginación al roster: el preview es para el tamaño de un equipo (acotado por `max_members`).
- No se exponen estadísticas, calendario, feedback ni otros datos privados del equipo.
- No se cambia el contrato de `GET /teams/{id}` ni del DTO de búsqueda.

## Métrica de éxito

- Un usuario autenticado que no pertenece al equipo obtiene `200` con `team`, `groups` y `members` completos en una sola llamada, siempre que el equipo sea visible.
- Un equipo no visible responde `404` antes de leer grupos o roster.
- Con `show_groups_to_runners=false`, `groups` y todos los `group_ids` vuelven vacíos.
- El JSON de `members` no contiene `email`, `role_in_team` ni `status`; las filas inactivas o eliminadas no aparecen.
- `groups` y `members` vacíos serializan `[]`, nunca `null`.
- El roster resuelve cualquier cantidad de miembros activos con una cantidad constante de queries (3 para el roster, además del equipo y los grupos).
- `GET /teams/{id}/users` sigue devolviendo `403` a un no-miembro y los tests existentes siguen verdes.
