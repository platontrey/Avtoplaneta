DROP INDEX IF EXISTS idx_outbox_events_claimable;

ALTER TABLE outbox_events
    DROP COLUMN IF EXISTS next_retry_at,
    DROP COLUMN IF EXISTS locked_until;
