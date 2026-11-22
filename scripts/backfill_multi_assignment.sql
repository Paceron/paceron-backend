-- Backfill de "múltiples asignaciones por día" (change
-- asignaciones-multiples-por-dia, design.md §7.4/§7.5): llena `position` en
-- group_assignments/plan_activities y `day_count` en training_plans con
-- datos derivados de las filas existentes.
--
-- CONTRATO DE ORDEN: correr DESPUÉS de scripts/migrate_multi_assignment.sql
-- Y DESPUÉS de que el binario con los structs nuevos (dbs.GroupAssignment/
-- dbs.PlanActivity/dbs.TrainingPlan.DayCount) arrancó al menos una vez —
-- recién ahí AutoMigrate agregó las columnas `position`/`day_count` que este
-- script escribe. Correrlo antes falla con "column does not exist".
--
-- Idempotente: las tres sentencias son UPDATE deterministas sobre datos ya
-- existentes (no INSERT), así que correrlo dos veces da el mismo resultado
-- la segunda vez.
--
-- group_assignments.position: con el UNIQUE(group_id, date) vigente hasta
-- la migración, cada partición (group_id, date) tiene exactamente una fila
-- hoy, así que ROW_NUMBER() da 1 en todos los casos — ya es el default de la
-- columna. Se deja igual por completitud y porque deja de ser un no-op en
-- cuanto existan filas reales con N asignaciones por día (que solo pueden
-- crearse después de este backfill, vía el código de la Tarea 3).
WITH ordenadas AS (
  SELECT id, ROW_NUMBER() OVER (
    PARTITION BY group_id, date ORDER BY time_from NULLS FIRST, id
  ) AS pos FROM group_assignments
)
UPDATE group_assignments a SET position = o.pos FROM ordenadas o WHERE a.id = o.id;

-- plan_activities.position: mismo motivo, no-op hoy (default ya es 1, y
-- sequence_no era único por plan antes de este change).
UPDATE plan_activities SET position = 1;

-- training_plans.day_count: sin esto, todo plan existente conserva el
-- default:7 de dbs.TrainingPlan, así que un plan real de 14 días se leería
-- como 7 — el acortamiento silencioso que day_count existe para evitar
-- (ver el comentario de dbs.TrainingPlan). GREATEST(2, ...) respeta el piso
-- de 2..31 días del modelo aun si un plan no tiene ninguna fila en
-- plan_activities todavía.
UPDATE training_plans p SET day_count = GREATEST(2, COALESCE(
  (SELECT MAX(sequence_no) FROM plan_activities WHERE plan_id = p.id), 7));
