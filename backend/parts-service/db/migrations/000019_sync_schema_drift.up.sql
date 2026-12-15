-- Выравнивание накопившегося прод-дрифта в parts-service под каноническую схему db/schema/
DROP SEQUENCE IF EXISTS part_number_seq CASCADE;

DROP INDEX IF EXISTS idx_auth_outbox_aggregate;
DROP INDEX IF EXISTS idx_auth_outbox_pending;
DROP INDEX IF EXISTS idx_orders_outbox_aggregate;
DROP INDEX IF EXISTS idx_orders_outbox_pending;
