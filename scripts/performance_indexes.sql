-- Índices de performance (changes optimizaciones-performance-audit D7 y
-- optimizaciones-performance-wave-2 H10; el H7 —pagos por cuota— se descartó,
-- ver docs/PERFORMANCE_INDEXES.md).
--
-- Manual e idempotente: NO se ejecuta desde el arranque de la app ni por
-- AutoMigrate. Aplicar una vez por base; volver a correrlo no hace nada.
-- Orden: la extensión pg_trgm va primero, porque los índices GIN con
-- gin_trgm_ops no existen sin ella.
--
-- Ningún índice de acá reemplaza ni borra uno existente: todos complementan
-- índices simples de AutoMigrate (ver docs/PERFORMANCE_INDEXES.md).
--
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/performance_indexes.sql
--
-- Rollback y detalles operativos: docs/PERFORMANCE_INDEXES.md.

CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Búsquedas ILIKE '%texto%' de userDao.SearchActive y teamDao.SearchPublic.
CREATE INDEX IF NOT EXISTS idx_users_name_trgm ON users USING gin (name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_users_surname_trgm ON users USING gin (surname gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_users_email_trgm ON users USING gin (email gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_teams_name_trgm ON teams USING gin (name gin_trgm_ops);

-- Complementa idx_payments_installment_id (no lo reemplaza): cubre el
-- historial de cobros por vendedor ordenado por fecha descendente.
CREATE INDEX IF NOT EXISTS idx_payments_seller_concept_created_at_id
  ON payments (seller_user_id, concept, created_at DESC, id DESC);

-- competitionDao.ExistsAttemptByCompetitionAndAthlete y
-- CountAttemptsByCompetitionAndAthlete: competencia + atleta. Complementa
-- idx_runner_session_competition (parcial, sólo competencia) e
-- idx_runner_session_athlete.
CREATE INDEX IF NOT EXISTS idx_runner_session_competition_athlete
  ON runner_session (competition_id, athlete_user_id)
  WHERE competition_id IS NOT NULL;

-- sessionInstanceDao.ExerciseBelongsToSessionInstance y el join del dashboard
-- por el par (sesión, ejercicio). Complementa los dos índices simples de
-- session_exercise_instances.
CREATE INDEX IF NOT EXISTS idx_session_exercise_instances_session_exercise
  ON session_exercise_instances (session_instance_id, exercise_instance_id);

-- competitionDao.HasUnseenTeam: user_id + section + team_id. Complementa
-- idx_gamification_unseen_user_section, que no incluye team_id.
CREATE INDEX IF NOT EXISTS idx_gamification_unseen_user_section_team
  ON gamification_unseen (user_id, section, team_id)
  WHERE team_id IS NOT NULL;
