# Tasks

## Restricciones globales

- No cambiar contrato HTTP/DTO/JSON/status/auth/orden/timezone ni mecanismos de negocio.
- Cambios internos; tests de paridad y query-count no vacíos.
- Coverage total ≥85%, sin bajar el umbral ni agregar exclusiones.
- Comentarios mínimos; no tocar `.superpowers/` ni stagear basura.
- Stagear rutas explícitas, commitear y pushear al terminar; el usuario mergea.

## 1. Contexto de request y hooks async

- [x] 1.1 Agregar helper de contexto en DAOs y aplicarlo a dashboard, gamificación, asistencia, workout feedback, leaderboard, pagos, usuarios, session instances y competencia. Verificar `go test ./cmd/api/daos -run 'Context|Contexto'` y que los tests existentes sigan verdes.
- [x] 1.2 Desacoplar los hooks async del `gin.Context` de la request (`context.WithoutCancel` o equivalente) y cubrir con test que una request cancelada no impide persistir gamificación/push. Verificar `go test ./cmd/api/services -run 'Async|Cancel|Gamification'`.

## 2. Scope del dashboard

- [x] 2.1 Agregar la query interna de grupos con flag `owned` y la de teams, preservando `ownedTeamByGroup`. Verificar paridad de `Filters/Summary/Leaderboard` y query-count del scope (4→2).
- [x] 2.2 Cubrir owner sin fila en `group_users`, miembro de grupo ajeno y grupos mixtos; verificar `go test ./cmd/api/services -run 'DashboardScope|TestDashboardService_Filters'` y `go test ./cmd/api/daos -run 'DashboardScope'`.

## 3. Rachas

- [x] 3.1 Proyectar `FindTrainingDaysUntil` a `date, group_id, session_instance_id` y `FindFinishedRunnerSessions` a IDs de instancia; adaptar firmas/mocks. Verificar SQL sin columnas extra y `go test ./cmd/api/services -run 'TestStreakService|TestGamification'`.
- [x] 3.2 Pasar cota inferior `date >= min(joinByGroup)` desde el service y cubrir dos grupos con altas distintas, día previo al alta, instancia NULL y usuario sin membresías. Verificar paridad de `GetStreaks` y `ComputeSnapshot`.

## 4. Autorización de asistencia

- [x] 4.1 Agregar método DAO que devuelva `exists/is_owner/role` en una query y usarlo en `attendanceService`, preservando 404/403 y `Select("role_in_team")` en el path suelto. Verificar `go test ./cmd/api/services -run 'Attendance|TeamRole'` y `go test ./cmd/api/daos -run 'TeamMembership'`.
- [x] 4.2 Agregar query-count de `BulkSaveAttendance` (auth 3→1) y matriz de autorización existente. Verificar tests con DB de test.

## 5. Búsqueda de usuarios

- [x] 5.1 Agregar `SearchActiveContacts` con proyección `UserContact` y usarlo en `userService`; test `DryRun`/`ToSQL` que no mencione `password` y paridad del JSON de `/users/search`.
- [x] 5.2 Eliminar `UsersByIDs` de la interfaz/implementación de workout feedback y sus mocks/tests si no tiene callers productivos; verificar `go test ./cmd/api/services ./cmd/api/daos`.

## 6. Open sessions

- [x] 6.1 Reescribir `CountOpenSessions` con `EXISTS` en lugar de los joins de ejercicio, preservando el caso “0 series pero wip”. Verificar paridad de `data_quality.open_sessions` y `go test ./cmd/api/daos -run 'Dashboard.*Open|CountOpen'`.

## 7. Índices

- [x] 7.1 Extender `scripts/performance_indexes.sql` con índices para competencia por atleta, par sesión/ejercicio y unseen por equipo (el índice de pagos por cuota se descartó: no evita el `ORDER BY` global); `IF NOT EXISTS`, sin ejecución automática. Verificar aplicar dos veces y `go test ./cmd/api/daos -run 'PerformanceIndexes'`.
- [x] 7.2 Actualizar `docs/PERFORMANCE_INDEXES.md` (orden/rollback) y los `EXPLAIN` del test; revisar que no cambie el umbral de coverage.

## 8. Verificación final

- [x] 8.1 Ejecutar `TEST_DB_* go test -count=1 ./...`, `go vet ./...`, `go build ./...`, `openspec validate optimizaciones-performance-wave-2 --strict` y `git diff --check`.
- [x] 8.2 Medir coverage CI-equivalente ≥85%, documentar resultado, commitear rutas explícitas y pushear la rama para crear/actualizar la PR.
