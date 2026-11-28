## ADDED Requirements

### Requirement: Vista previa autenticada de un equipo visible para cualquier usuario

El sistema SHALL exponer `GET /api/v1/teams/{id}/preview` detrás de autenticación, sin exigir que el caller sea miembro del equipo, y SHALL aceptar únicamente equipos con `visible=true`. La respuesta SHALL incluir en una sola llamada el equipo (`team`), sus grupos activos (`groups`) y su roster público (`members`).

#### Scenario: Usuario autenticado que no es miembro obtiene la vista previa completa

- **WHEN** un usuario autenticado que no pertenece a un equipo visible llama `GET /api/v1/teams/{id}/preview`
- **THEN** el sistema responde `200` con `team` (incluyendo `can_receive_payments`), `groups` con los grupos activos del equipo y `members` con el roster público

#### Scenario: Equipo no visible responde como inexistente

- **WHEN** se llama `GET /api/v1/teams/{id}/preview` para un equipo con `visible=false`
- **THEN** el sistema responde `404` con `"equipo no encontrado"`
- **AND** no lee grupos ni roster del equipo

#### Scenario: Equipo inexistente

- **WHEN** se llama `GET /api/v1/teams/{id}/preview` con un ID que no corresponde a un equipo activo
- **THEN** el sistema responde `404` con `"equipo no encontrado"`

#### Scenario: ID inválido

- **WHEN** se llama `GET /api/v1/teams/abc/preview`
- **THEN** el sistema responde `400` con `"team id debe ser un número válido"` y no ejecuta ninguna lectura de datos

#### Scenario: Error interno de lectura

- **WHEN** falla la lectura del equipo, los grupos o el roster
- **THEN** el sistema responde `500` con un mensaje genérico, sin detalles de la base de datos

### Requirement: Los grupos se ocultan cuando el equipo no los expone a corredores

Cuando `team.show_groups_to_runners` es `false`, la vista previa SHALL devolver `groups` como lista vacía y `group_ids` vacío para todos los miembros, sin leer grupos ni membresías de grupo. Cuando es `true`, SHALL devolver los grupos activos y los `group_ids` correspondientes.

#### Scenario: Flag apagado oculta grupos y group_ids

- **WHEN** se llama `GET /api/v1/teams/{id}/preview` y `show_groups_to_runners=false`
- **THEN** `groups` es `[]`
- **AND** todos los `members[].group_ids` son `[]`
- **AND** no se ejecutan lecturas de grupos ni de membresías de grupo

#### Scenario: Flag encendido expone los grupos

- **WHEN** se llama `GET /api/v1/teams/{id}/preview` y `show_groups_to_runners=true`
- **THEN** `groups` contiene los grupos activos del equipo
- **AND** cada `members[].group_ids` lista los grupos activos a los que pertenece

### Requirement: Roster público activo y sin datos privados

El roster de la vista previa SHALL incluir únicamente `team_users` con `deleted_at IS NULL AND status = 'active'`, incluyendo las membresías con `subscription_status = first_payment_pending`. SHALL exponer únicamente `user_id`, `name`, `surname`, `photo_url`, `group_ids` y `joined_at` por miembro. NO SHALL exponer email, rol en el equipo ni estado de la membresía.

#### Scenario: Miembros inactivos o eliminados quedan fuera

- **WHEN** un equipo tiene un `team_user` con `status='inactive'` o con `deleted_at` seteado
- **THEN** ese usuario no aparece en `members`

#### Scenario: Primera cuota pendiente sigue apareciendo

- **WHEN** un `team_user` tiene `status='active'` y `subscription_status='first_payment_pending'`
- **THEN** el usuario aparece en `members`

#### Scenario: El JSON del roster no contiene datos privados

- **WHEN** se serializa la respuesta de la vista previa
- **THEN** los miembros no incluyen `email`, `role_in_team` ni `status`

#### Scenario: Miembro sin foto o sin grupo

- **WHEN** un miembro no tiene foto cargada
- **THEN** `photo_url` es `null`
- **AND** si no pertenece a ningún grupo del equipo, `group_ids` es un array vacío (no `null`)

#### Scenario: Membresías de grupo vencidas o eliminadas quedan fuera

- **WHEN** un miembro tuvo una membresía de grupo con `date_end` vencido o `deleted_at` seteado
- **THEN** ese grupo no aparece en su `group_ids`

#### Scenario: Roster y grupos vacíos serializan como arrays

- **WHEN** un equipo visible no tiene miembros activos o no tiene grupos
- **THEN** `members` y/o `groups` se serializan como `[]`, nunca `null`

### Requirement: Lecturas batch con costo independiente del tamaño del roster

La vista previa SHALL resolver equipo, grupos, membresías activas de equipo, membresías de grupo y perfiles de usuario con lecturas batch, sin una consulta por miembro. El número de queries del roster NO SHALL crecer al aumentar la cantidad de miembros.

#### Scenario: El conteo de queries del roster es constante

- **WHEN** se calcula el roster público de un equipo con 2 miembros activos y luego con 7 miembros activos
- **THEN** ambas llamadas ejecutan la misma cantidad de queries (miembros activos + membresías de grupo + usuarios)

### Requirement: Los endpoints member-only conservan sus permisos

La existencia de la vista previa NO SHALL relajar `GET /api/v1/teams/{id}/users` ni `GET /api/v1/groups?team_id&user_id`: ambos siguen exigiendo que el caller pertenezca al equipo y mantienen sus respuestas y errores actuales.

#### Scenario: No-miembro sigue rechazado en el roster completo

- **WHEN** un usuario autenticado que no es miembro llama `GET /api/v1/teams/{id}/users`
- **THEN** el sistema responde `403` con el mensaje existente, igual que antes del cambio

#### Scenario: Miembro sigue viendo el roster completo con rol y estado

- **WHEN** un miembro del equipo llama `GET /api/v1/teams/{id}/users`
- **THEN** recibe las mismas filas `teamuser.TeamUserResponse` con `role_in_team` y `status` que antes del cambio
