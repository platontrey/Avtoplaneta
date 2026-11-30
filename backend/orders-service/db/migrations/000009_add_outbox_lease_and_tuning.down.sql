DROP INDEX IF EXISTS idx_orders_outbox_claimable;

ALTER TABLE outbox_events
    DROP COLUMN IF EXISTS next_retry_at,
    DROP COLUMN IF EXISTS locked_until;
