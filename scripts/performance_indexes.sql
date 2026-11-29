-- Índices de performance (change optimizaciones-performance-audit, D7).
--
-- Manual e idempotente: NO se ejecuta desde el arranque de la app ni por
-- AutoMigrate. Aplicar una vez por base; volver a correrlo no hace nada.
-- Orden: la extensión pg_trgm va primero, porque los índices GIN con
-- gin_trgm_ops no existen sin ella.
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
