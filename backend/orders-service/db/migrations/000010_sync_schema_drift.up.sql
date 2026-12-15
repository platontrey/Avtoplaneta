-- Выравнивание накопившегося прод-дрифта в orders-service под каноническую схему db/schema/
ALTER TABLE outbox_events ALTER COLUMN aggregate_type SET DEFAULT 'order';

DROP INDEX IF EXISTS idx_auth_outbox_aggregate;
DROP INDEX IF EXISTS idx_auth_outbox_pending;
DROP INDEX IF EXISTS idx_outbox_events_aggregate;
DROP INDEX IF EXISTS idx_outbox_events_pending;
