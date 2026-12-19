-- Seed del rol "admin" (modulo-administrador-sistema, Fase 0).
--
-- Manual e idempotente: NO se ejecuta desde el arranque de la app ni por
-- AutoMigrate. AutoMigrate solo crea/ajusta ESQUEMA (tablas/columnas); esto
-- es DATA, igual que el resto de roles/tiers ya seedeados en cada ambiente.
-- Aplicar una vez por base; volver a correrlo no hace nada (ON CONFLICT).
--
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/seed_admin_role.sql
--
-- Después de correrlo, otorgar el rol a la primera cuenta admin vía
-- POST /api/v1/admin/roles/grant (no insertando en user_roles a mano, para
-- que quede auditado desde el primer otorgamiento) -- salvo el bootstrap
-- inicial, que no tiene a nadie admin todavía para otorgárselo: ese primer
-- INSERT en user_roles sí es manual, una única vez por ambiente.

INSERT INTO roles (name, description, created_at, updated_at)
VALUES ('admin', 'Administrador de plataforma (moderación, no es un rol de negocio)', NOW(), NOW())
ON CONFLICT (name) DO NOTHING;

-- Tier base del rol admin: no hay catálogo de tiers de verdad para este rol
-- (a diferencia de corredor/entrenador), pero user_roles.tier_id es NOT NULL,
-- así que hace falta un tier "base" con hierarchy=1 para poder asignar el
-- rol (ver daos.TierDaoInterface#FindLowestByRole, usado tal cual por
-- AdminRoleService.GrantAdminRole). `tiers` no tiene un unique constraint
-- sobre (role_id, name) -- ON CONFLICT no alcanzaría para idempotencia acá,
-- de ahí el WHERE NOT EXISTS explícito.
INSERT INTO tiers (name, description, role_id, role_name, payment_required, tier_amount, hierarchy, created_at, updated_at)
SELECT 'base', 'Tier único del rol admin, sin costo', r.id, 'admin', false, 0, 1, NOW(), NOW()
FROM roles r
WHERE r.name = 'admin'
  AND NOT EXISTS (
    SELECT 1 FROM tiers t WHERE t.role_id = r.id AND t.name = 'base' AND t.deleted_at IS NULL
  );
