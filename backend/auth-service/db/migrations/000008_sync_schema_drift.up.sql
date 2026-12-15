-- Выравнивание накопившегося прод-дрифта в auth-service под каноническую схему db/schema/
ALTER TABLE outbox_events ALTER COLUMN aggregate_type SET DEFAULT 'user';

DROP INDEX IF EXISTS idx_orders_outbox_aggregate;
DROP INDEX IF EXISTS idx_orders_outbox_pending;
DROP INDEX IF EXISTS idx_outbox_events_aggregate;
DROP INDEX IF EXISTS idx_outbox_events_pending;

CREATE INDEX IF NOT EXISTS idx_user_activity_logs_created_at_brin ON user_activity_logs USING brin (created_at);
