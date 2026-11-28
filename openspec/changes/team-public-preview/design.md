## Context

El frontend ya tiene un modal de vista previa de equipo (`TeamSearchPreviewModal`) que arma el detalle con tres llamadas: `GET /teams/{id}` para datos generales y cuota, `GET /groups?team_id&user_id` para grupos y `GET /teams/{id}/users` para el roster. Las dos últimas exigen que el caller sea miembro del equipo (`groupService.GetAll` valida membresía cuando llega `user_id`; `teamUserService.GetUsersByTeam` rechaza a un no-miembro), así que un usuario que todavía no se unió nunca ve grupos ni corredores.

La arquitectura del repo es Controller → Delegate → Service → DAO. `TeamDelegate` ya existe justamente para coordinar equipo + grupos (`CreateTeam` crea el grupo principal), y `teamUserService` ya es dueño del roster. El endpoint nuevo encaja ahí sin introducir imports service-to-service ni acceso a DAOs desde el controller.

## Goals / Non-Goals

**Goals:**

- Un solo endpoint autenticado que devuelva equipo, grupos y roster público para cualquier usuario, incluso no-miembro.
- Reutilizar los DTOs existentes (`team.TeamResponse`, `group.GroupResponse`) para no divergir del contrato que el frontend ya consume.
- Resolver el roster con lecturas batch: el endpoint es accesible a cualquier autenticado, así que el costo por request no puede crecer con la cantidad de miembros.
- No filtrar datos privados (email, rol, estado, suscripción) en el roster público.

**Non-Goals:**

- Cambiar la autorización de `GET /teams/{id}/users` o `GET /groups?team_id&user_id`.
- Agregar paginación o búsqueda al roster del preview.
- Incluir calendario, feedback, métricas ni otros datos privados.
- Exponer equipos no visibles: a diferencia de `GET /teams/{id}`, el preview exige `visible=true` porque está pensado para la decisión de unirse y no para administración.

## Decisions

### 1. `GET /api/v1/teams/{id}/preview`, autenticado y sin guard de membresía

Se registra detrás de `AuthMiddleware()` junto al resto de rutas de equipos, y el handler no consulta membresía. Es un contrato explícito: cualquier usuario autenticado puede ver la ficha pública de un equipo antes de unirse. La autorización real (quién puede modificar el equipo, ver el roster completo con rol/estado, etc.) sigue viviendo en los endpoints existentes, que no se tocan.

Inmediatamente después de `teamSvc.GetByID`, el delegate corta con `"equipo no encontrado"` si `!teamResp.Visible`. El guard va antes de leer grupos o roster: un equipo no visible no debe exponer ni siquiera la existencia de sus grupos ni de sus miembros, y así no se paga el costo de esas lecturas.

**Alternativa descartada:** relajar `GET /groups?team_id&user_id` y `GET /teams/{id}/users` para no-miembros devolviendo datos parciales. Eso cambia el shape de respuestas existentes según el caller y obliga a cada consumidor a distinguir dos modos; un endpoint dedicado con shape estable es más simple de consumir y de testear. Además, el roster existente incluye rol/estado y el público no debe incluirlos.

### 2. Orquestación en `TeamDelegate`; roster batch en `teamUserService`

`TeamDelegate.GetPublicPreview` compone:

1. `teamSvc.GetByID` → `team.TeamResponse` (incluye `can_receive_payments` resuelto por el service).
2. Si `visible=false` → error `"equipo no encontrado"` (no sigue).
3. Si `show_groups_to_runners=true`: `groupSvc.GetAll(teamID, nil)` → `group.GroupResponse[]` (sin `user_id`, así que no exige membresía). Si es `false`, `groups = []` y no se leen grupos.
4. `teamUserSvc.GetPublicRoster(teamID, groupIDs)` → `team.TeamPreviewMember[]`. Con `show_groups_to_runners=false`, `groupIDs` va vacío y el roster devuelve `group_ids: []`.

Los IDs de grupo ya resueltos en el paso 3 se pasan al roster para que la resolución de `group_ids` no repita la lectura de grupos. El delegate no toca DAOs y los services no se importan entre sí.

**Alternativa descartada:** implementar todo en `teamService` (ya tiene los DAOs de team/group/teamUser/groupUser/user). Funcionaría y ahorraría una query, pero mezcla responsabilidades: el roster es del dominio team-user y la composición multi-dominio es exactamente el rol del delegate.

### 3. DTOs nuevos en `cmd/api/domains/team`

- `TeamPreviewResponse{team, groups, members}`.
- `TeamPreviewMember{user_id, name, surname, photo_url, group_ids, joined_at}`.

`team` y `groups` reutilizan los DTOs existentes para que el frontend no tenga que mapear dos shapes. `members` es un DTO nuevo y mínimo: solo lo público. `group_ids` se emite siempre como array (nunca `null`) y ordenado ascendente para que el snapshot sea determinista. El delegate normaliza `groups` y `members` a slices vacíos cuando los services devuelven `nil`, para que el JSON sea `[]` y no `null` incluso con roster o grupos vacíos.

### 4. Perfiles en batch con `userDao.FindByIDs`

El roster resuelve nombre/apellido/foto con una sola consulta `userDao.FindByIDs` (devuelve el `dbs.User` completo, pero el DTO solo serializa los campos públicos). El email queda en memoria y nunca en el JSON. Se eligió sobre `FindNamesByIDs` porque esa proyección no trae `photo_key`/`photo_updated_at`, y sobre un DAO nuevo para no ampliar `UserDaoInterface` (y sus mocks) por un caso de uso.

### 5. Semántica del roster

- Solo `team_users` activos: `deleted_at IS NULL AND status = 'active'`. Se agrega `teamUserDao.FindActiveByTeamID` específicamente para el preview; `FindByTeamID` (roster member-only) queda igual para no cambiar su contrato. `subscription_status` no se filtra: una membresía con `first_payment_pending` sigue teniendo `status='active'` y aparece.
- `joined_at` = `team_users.assignment_date`.
- `group_ids` = membresías activas (`deleted_at IS NULL` y `date_end IS NULL OR date_end > NOW()`) dentro de los grupos activos del equipo, deduplicadas.
- Con `show_groups_to_runners=false`, `group_ids` es `[]` para todos: el flag es una decisión de privacidad del entrenador, no un detalle de UI.
- `photo_url` se deriva con `buildMediaURL`, igual que avatares e íconos.

### 6. Errores y mapeo HTTP

- ID no numérico → `400` (mismo mensaje que el resto de los endpoints de equipo).
- Equipo inexistente o no visible → `404` (`"equipo no encontrado"`).
- Cualquier fallo de lectura → `500` con `"error al ..."` genérico, sin filtrar detalles de DB.

## Risks / Trade-offs

- **Superficie pública nueva.** Cualquier autenticado puede enumerar grupos y nombres de un equipo visible. Es intencional (es una vista previa para decidir unirse) y el equipo ya era visible vía búsqueda/`GET /teams/{id}`; aun así, el DTO excluye todo dato privado y el flag `show_groups_to_runners` puede ocultar los grupos.
- **Costo por request.** El preview hace ~7 queries constantes (equipo, conexión MP, equipo de validación de grupos, grupos, miembros activos, membresías de grupo, usuarios); con `show_groups_to_runners=false` son ~5 (no lee grupos ni membresías de grupo). Se acepta a cambio de mantener los services desacoplados; el conteo no escala con miembros y hay un test que lo fija.
- **Duplicación del shape `team`.** Reutilizar `TeamResponse` acopla el preview a futuros campos del equipo. Es preferible a mantener un DTO espejo que se desincronice.
