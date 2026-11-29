# Design

## Context

La rama base ya optimizó leaderboards, rosters, resumen de pagos, `SessionComparison`, pools de feedback, gzip/timeouts/pool y agregó un script de índices. La segunda auditoría encontró mejoras restantes en caminos calientes. No hay cambio de contrato: se preservan valores, JSON, auth, status, orden y timezone.

## Goals / Non-Goals

- Goal: reducir queries y filas leídas en dashboard, rachas, asistencia, búsqueda y métricas.
- Goal: hacer que una request cancelada libere conexiones del pool.
- Goal: dejar índices operativos idempotentes y documentados.
- Non-goal: cambiar mecanismos, agregar cachés, asincronía de mail/push o persistir snapshots de rachas.

## Decisions

### D1 — Contexto de request con hooks async desacoplados

Agregar un helper interno `contextDB(ctx, db)` que use `ctx.Request.Context()` cuando exista y `db` cuando no. Aplicarlo primero a DAOs calientes (dashboard, gamificación, asistencia, workout feedback, leaderboard, pagos, usuarios, session instances, competencia). Antes, los hooks que corren en goroutine después de responder deben usar un contexto derivado sin cancelación (`context.WithoutCancel` o equivalente) para que gamificación/push sigan persistiendo. No se cambia el orden ni el resultado de las queries; solo se asocia el contexto.

### D2 — Scope del dashboard en 2 queries

Un método interno de grupos devuelve grupo + team + flag `owned` calculado como `team.owner_id = caller OR el grupo llegó por ownership`, preservando `ownedTeamByGroup`. Un segundo método devuelve los teams del scope por owner o por IDs de los grupos. `DashboardScope` mantiene su forma.

### D3 — Rachas con proyección y cota inferior

`FindTrainingDaysUntil` selecciona solo `date, group_id, session_instance_id`; `FindFinishedRunnerSessions` solo los IDs de instancia. El service calcula `min(joinByGroup)` y pasa `date >= min` porque todo día anterior al alta de su grupo ya se descarta y no afecta `current`, `best` ni `earliest`. No se agrega caché ni se persiste `best`.

### D4 — Autorización de asistencia en una query

Un método del DAO de membresía devuelve `exists`, `is_owner` y `role` en una sola sentencia con `EXISTS`/`LEFT JOIN`. El service conserva 404 para team inexistente y 403 para no miembro; no se combinan ambos estados en un booleano. El path suelto de rol usa `Select("role_in_team")`.

### D5 — Búsqueda de usuarios proyectada

`SearchActive` pasa a devolver `UserContact` con `id, name, surname, email, photo_key, photo_updated_at`; el JSON no cambia. Se elimina `UsersByIDs` de la interfaz de workout feedback y su implementación/test si no tiene callers productivos.

### D6 — Open sessions con EXISTS

`CountOpenSessions` reemplaza los joins de `exercise_instances` y `session_exercise_instances` por `EXISTS` equivalentes. Se preserva el conteo, incluido el caso “0 series pero sesiones wip”. No se toca el `ORDER BY` de `FindSeries`.

### D7 — Índices idempotentes

Extender `scripts/performance_indexes.sql` con:
- `runner_session (competition_id, athlete_user_id) WHERE competition_id IS NOT NULL`;
- `session_exercise_instances (session_instance_id, exercise_instance_id)`;
- `gamification_unseen (user_id, section, team_id)`.

H7 (`payments (installment_id, created_at DESC, id DESC)`) se descartó: `paymentHistoryDao.ListHistory` filtra por `installments.user_id` y ordena globalmente por `p.created_at, p.id`, así que un prefijo `installment_id` no evita el `Sort` y duplicaría `idx_payments_installment_id`. El conjunto final no agrega índice de pagos por cuota. Todos `IF NOT EXISTS`, sin ejecución automática en producción. Documentar orden y rollback; tests aplican el script dos veces y verifican `EXPLAIN`/catálogo.

## Risks / Trade-offs

- [Cancelar queries de una request puede cancelar trabajo async que comparte el `gin.Context`] → desacoplar hooks async antes de propagar contexto y cubrirlo con test de request cancelada.
- [El scope del dashboard tiene semántica sutil de `ownedTeamByGroup`] → tests de paridad para owner sin `group_users`, miembro de grupo ajeno y grupos mixtos.
- [La cota de rachas puede perder histórico si se usa una fecha equivocada] → usar el mínimo de las altas, no `NOW()` ni una membresía puntual; tests con dos grupos y altas distintas.
- [La autorización de asistencia puede colapsar 404/403] → devolver columnas separadas y cubrir la matriz existente.
- [Un índice nuevo puede no usarse con tablas chicas] → verificar catálogo y `EXPLAIN` con `enable_seqscan=off`; no cambiar el umbral de coverage.

## Migration Plan

Sin migración de datos ni schema GORM. El script de índices es manual e idempotente; se puede aplicar dos veces y rollback con `DROP INDEX IF EXISTS`. El código es compatible con la base actual y no requiere orden de despliegue especial.

## Open Questions

None.
