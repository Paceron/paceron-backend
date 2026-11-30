# Proposal

## Why

La pantalla en vivo del entrenador resuelve el estado de cada corredor con una consulta independiente por atleta (`GET /session-instances/{id}/runner`) cada 6 segundos, además de un fan-out de feedback al abrir la pantalla. Con rosters grandes eso escala linealmente en requests desde un solo teléfono y degrada el tiempo de respuesta y el consumo de datos. El WebSocket ya notifica cambios en vivo, pero el bootstrap y el refresco de respaldo siguen siendo N+1.

## Objetivo

Agregar un endpoint batch autenticado, exclusivo para owner/entrenador del equipo de la sesión, que devuelva en una sola respuesta el estado de `runner_session` de todos los atletas del roster, el progreso de series y los eventos mínimos de feedback necesarios para reconstruir el feed de la pantalla en vivo.

## Alcance

- Nuevo `GET /api/v1/session-instances/{id}/participants-status`.
- Autorización: solo owner del equipo o miembro con rol `entrenador`; un corredor, un miembro común o un usuario ajeno recibe 403.
- Resolución de la sesión a través de su asignación de calendario; sin asignación, o con grupo o equipo soft-deleted, se responde 404.
- Roster: miembros activos del grupo de la asignación (`group_users` con `deleted_at IS NULL` y `date_end` nulo o futuro).
- Por atleta: `runner_session` completo si existe (o `null`); los eventos de feedback de la sesión para los atletas del roster permiten derivar el progreso de series.
- Los eventos de feedback incluyen `id`, `assigned_session_id`, `assigned_exercise_id`, `athlete_user_id`, `set_number`, `completion_status`, `updated_at` y `ended_at`, suficientes para el feed existente del frontend.
- Lecturas batch: una asignación+equipo, una autorización de rol, un roster, una consulta de `runner_session` y una consulta de feedback por sesión; sin consultas por atleta.
- Tests de autorización, contrato, conteos de queries y DAO con PostgreSQL real; Swagger y documentación de impacto al frontend.
- Actualización de `docs/FRONTEND_IMPACTO_INSTANCIACION.md` con el contrato para que el frontend reemplace las N consultas.

## No alcance

- No se modifica el contrato ni el comportamiento de `GET /session-instances/{id}/runner`, `GET .../feedback` ni de ningún endpoint existente.
- No se agregan WebSockets, eventos nuevos ni cambios en la frecuencia de polling del frontend.
- No se incluyen nombres, emails, fotos ni otros datos de perfil en la respuesta; el frontend ya tiene el roster y resuelve identidad por `athlete_user_id`.
- No se agregan columnas, tablas, migraciones ni índices.
- No se implementa caché, persistencia de estados ni cambios en el modelo de sesión.
- No se toca la autorización de atletas sobre su propio `runner_session`.

## Métrica de éxito

- El endpoint resuelve la pantalla en vivo con un número constante de queries (máximo 5) independientemente de la cantidad de atletas.
- Tests nuevos cubren owner, entrenador, corredor, usuario ajeno, sesión sin calendario, roster vacío, atleta sin `runner_session`, feedback vacío y multiples atletas.
- `go test ./...`, `go test` con `TEST_DB_*`, `go vet ./...`, `go build ./...`, `openspec validate session-participants-status --strict` y `git diff --check` pasan.
- La cobertura total se mantiene por encima del umbral de 85%.

## What Changes

- Se agrega el endpoint batch y su controller/service/DTO.
- Se agregan lecturas DAO específicas para resolver asignación+equipo, roster, `runner_session` por instancia y feedback mínimo por instancia.
- Se reutiliza `EffectiveTeamRole` para autorizar owner o entrenador.
- Se actualizan Swagger y la documentación de impacto al frontend.
- No hay cambios breaking: los endpoints actuales y sus DTOs quedan intactos.

## Capabilities

### New Capabilities

- `session-participants-status`: contrato del endpoint batch de estado de participantes de una sesión en vivo y su autorización.

### Modified Capabilities

Ninguna.

## Impact

- Código: `cmd/api/controllers`, `cmd/api/services`, `cmd/api/daos`, `cmd/api/domains/runnersession`, `cmd/api/app` (wiring y ruta).
- API: nuevo `GET /api/v1/session-instances/{id}/participants-status`; no se modifica ningún contrato existente.
- Frontend: puede reemplazar el fan-out de `runner` y feedback por una sola llamada, manteniendo el WebSocket como actualización en vivo.
- Base de datos: solo lecturas; sin migraciones.
