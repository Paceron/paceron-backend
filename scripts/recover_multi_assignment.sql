-- Recupera el calendario y los planes que quedaron en las tablas viejas
-- (group_calendar_days / plan_days) cuando el binario con las nuevas
-- (group_assignments / plan_activities) arrancó antes de correr
-- migrate_multi_assignment.sql. En ese caso AutoMigrate creó las nuevas vacías y
-- los RENAME ya no aplican.
--
-- Copia lo que falta y no toca lo que ya se cargó en las tablas nuevas. No borra
-- las viejas. Transaccional e idempotente. Los descansos no se copian: hoy un
-- día sin asignaciones es descanso.
--
-- Uso:
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/recover_multi_assignment.sql

BEGIN;

INSERT INTO group_assignments (group_id, date, kind, other_name, cancelled_reason, is_presencial, location,
  source_plan_id, created_at, updated_at, time_from, time_to, session_instance_id,
  presencial_opened_at, presencial_closed_at, position)
SELECT d.group_id, d.date, d.kind, d.other_name, d.cancelled_reason, d.is_presencial, d.presencial_location,
  d.source_plan_id, d.created_at, d.updated_at, d.presencial_time_from, d.presencial_time_to, d.session_instance_id,
  d.presencial_opened_at, d.presencial_closed_at,
  1 + COALESCE((SELECT max(a.position) FROM group_assignments a WHERE a.group_id = d.group_id AND a.date = d.date), 0)
FROM group_calendar_days d
WHERE d.kind <> 'rest'
  AND NOT EXISTS (
    SELECT 1 FROM group_assignments a
    WHERE a.group_id = d.group_id AND a.date = d.date AND a.kind = d.kind
      AND a.session_instance_id IS NOT DISTINCT FROM d.session_instance_id
      AND a.other_name IS NOT DISTINCT FROM d.other_name)
ORDER BY d.date, d.id;

-- Un plan que ya tiene actividades nuevas se editó después: no se mezcla con lo viejo.
WITH pendientes AS (
  SELECT p.id FROM training_plans p WHERE NOT EXISTS (SELECT 1 FROM plan_activities a WHERE a.plan_id = p.id)
), dias AS (
  UPDATE training_plans p SET day_count = GREATEST(2, x.n)
  FROM (SELECT plan_id, max(sequence_no) AS n FROM plan_days GROUP BY plan_id) x
  WHERE x.plan_id = p.id AND p.id IN (SELECT id FROM pendientes)
)
INSERT INTO plan_activities (plan_id, sequence_no, kind, other_name, session_id, default_presencial,
  default_location, default_time_from, default_time_to, position)
SELECT d.plan_id, d.sequence_no, d.kind, d.other_name, d.session_id, d.default_presencial,
  d.default_location, d.default_time_from, d.default_time_to, 1
FROM plan_days d
WHERE d.kind <> 'rest' AND d.plan_id IN (SELECT id FROM pendientes)
ORDER BY d.plan_id, d.sequence_no;

COMMIT;

SELECT (SELECT count(*) FROM group_calendar_days WHERE kind <> 'rest') AS calendario_viejo,
       (SELECT count(*) FROM group_assignments) AS calendario_nuevo,
       (SELECT count(*) FROM plan_days WHERE kind <> 'rest') AS planes_viejo,
       (SELECT count(*) FROM plan_activities) AS planes_nuevo;
