-- Lleva al precio vigente las cuotas sin pagar que quedaron con el precio del
-- alta, de antes de que teamDao.Update / tierDao.Update lo hicieran solos.
--
-- NO es una migración automática. Es una corrida de una sola vez, transaccional
-- e idempotente. No toca cuotas pagadas ni equipos o tiers con precio 0.
--
-- Uso:
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/sync_current_prices.sql

BEGIN;

UPDATE team_users tu SET init_amount = t.membership_fee
FROM teams t
WHERE t.id = tu.team_id AND t.deleted_at IS NULL AND tu.deleted_at IS NULL
  AND t.membership_fee > 0 AND tu.init_amount > 0 AND tu.init_amount <> t.membership_fee;

UPDATE installments i SET amount = t.membership_fee
FROM teams t
WHERE t.id = i.team_id AND t.deleted_at IS NULL AND i.status = 'pending'
  AND t.membership_fee > 0 AND i.amount <> t.membership_fee;

UPDATE user_role_tier_subscriptions s SET init_amount = tr.tier_amount
FROM tiers tr
WHERE tr.id = s.tier_id AND tr.deleted_at IS NULL AND s.status IN ('active', 'first_payment_pending')
  AND tr.payment_required AND tr.tier_amount > 0 AND s.init_amount > 0 AND s.init_amount <> tr.tier_amount;

UPDATE installments i SET amount = tr.tier_amount
FROM user_role_tier_subscriptions s JOIN tiers tr ON tr.id = s.tier_id
WHERE s.id = i.subscription_id AND tr.deleted_at IS NULL AND i.status = 'pending'
  AND s.status IN ('active', 'first_payment_pending')
  AND tr.payment_required AND tr.tier_amount > 0 AND s.init_amount > 0 AND i.amount <> tr.tier_amount;

COMMIT;
