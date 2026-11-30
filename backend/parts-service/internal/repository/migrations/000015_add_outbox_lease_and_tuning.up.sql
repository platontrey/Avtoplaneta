-- Claim-Lease для безопасного Outbox без удержания pgx.Tx поверх внешнего I/O,
-- экспоненциальный backoff ретраев и оптимизация HOT/autovacuum для очереди.
ALTER TABLE outbox_events
    ADD COLUMN IF NOT EXISTS locked_until TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS next_retry_at TIMESTAMPTZ;

ALTER TABLE outbox_events
    SET (
        fillfactor = 85,
        autovacuum_vacuum_threshold = 100,
        autovacuum_vacuum_scale_factor = 0.01
    );

CREATE INDEX IF NOT EXISTS idx_outbox_events_claimable
    ON outbox_events (status, next_retry_at, locked_until, id)
    WHERE status IN ('pending', 'processing');
