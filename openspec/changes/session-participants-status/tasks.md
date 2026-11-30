# Tasks

## 1. Contrato, DTO y servicio

- [x] 1.1 Agregar pruebas RED del contrato en `cmd/api/services/session_participants_status_service_test.go`: owner y entrenador obtienen 200 con participantes; corredor y usuario ajeno reciben `ErrParticipantsForbidden`; instancia sin asignación recibe `ErrParticipantsNotFound`; atleta sin `runner_session` devuelve `null`; arrays vacíos se serializan como `[]`; y el conteo de lecturas no crece entre 1 y 50 atletas. Ejecutar `go test ./cmd/api/services -run TestSessionParticipantsStatusService -count=1` y confirmar que falla por ausencia de implementación.
- [x] 1.2 Crear `cmd/api/domains/runnersession/participants_status.go` y `cmd/api/services/session_participants_status_service.go` con el DTO, el servicio, la autorización por rol efectivo y el armado de participantes/feedback. Verificar que las pruebas de 1.1 pasan con `go test ./cmd/api/services -run TestSessionParticipantsStatusService -count=1`.

## 2. Lecturas DAO

- [x] 2.1 Agregar a `GroupAssignmentDaoInterface` una lectura por `session_instance_id` que devuelva la asignación y el `team_id` de su grupo en una sola consulta; cubrir asignación existente, sin asignación, grupo soft-deleted y equipo soft-deleted en `cmd/api/daos/group_assignment_dao_test.go`. Verificar con `TEST_DB_* go test ./cmd/api/daos -run TestGroupAssignmentDao_FindWithTeamBySessionInstanceID -count=1`.
- [x] 2.2 Agregar la proyección batch de `runner_session` por instancia y la proyección mínima de feedback activo por sesión (incluyendo `assigned_session_id`, atleta, ejercicio, serie, estado y timestamps) en los DAOs correspondientes; cubrir múltiples atletas, feedback soft-deleted, orden determinista y cero filas con `TEST_DB_* go test ./cmd/api/daos -run 'TestRunnerSessionDao_FindBySessionInstanceID|TestWorkoutFeedbackDao_FindMinimalBySession' -count=1`.
- [x] 2.3 Ajustar el servicio para usar las lecturas batch de 2.1 y 2.2, mantener el roster activo del grupo y verificar el conteo constante de queries con los mocks/contadores de 1.1. Ejecutar `go test ./cmd/api/services -run TestSessionParticipantsStatusService -count=1` y `TEST_DB_* go test ./cmd/api/daos -run 'TestGroupAssignmentDao_FindWithTeamBySessionInstanceID|TestRunnerSessionDao|TestWorkoutFeedbackDao' -count=1`.

## 3. HTTP, wiring y Swagger

- [x] 3.1 Agregar el controller, inyectar el servicio y sus DAOs en `cmd/api/app/app.go`, y registrar la ruta `GET /api/v1/session-instances/:id/participants-status` después del middleware de autenticación, con mapeo 400/403/404/500; cubrir 200 owner, 200 entrenador, 403 corredor y 404 sin asignación en `cmd/api/controllers/session_participants_status_controller_test.go`. Verificar con `go test ./cmd/api/controllers -run TestSessionParticipantsStatusController -count=1` y `go test ./cmd/api/app -count=1`.
- [x] 3.2 Regenerar Swagger con `swag init -g cmd/api/main.go --output cmd/api/docs` y verificar que el nuevo endpoint, request vacío y `ParticipantsStatusResponse` aparecen en `docs.go`, `swagger.json` y `swagger.yaml` sin cambios ajenos. Ejecutar `go build ./...` y `go test ./cmd/api/app -count=1`.

## 4. Documentación y verificación final

- [x] 4.1 Documentar el endpoint, la autorización, el shape de respuesta y el reemplazo del fan-out en `docs/FRONTEND_IMPACTO_INSTANCIACION.md`, preservando el contrato de los endpoints existentes. Verificar el ejemplo y ejecutar `git diff --check -- docs/FRONTEND_IMPACTO_INSTANCIACION.md`.
- [x] 4.2 Ejecutar la verificación final: `TEST_DB_* go test -count=1 ./...`, `go vet ./...`, `go build ./...`, `openspec validate session-participants-status --strict`, `git diff --check` y la cobertura CI-equivalente; confirmar que la cobertura total sigue en 85% o más.
