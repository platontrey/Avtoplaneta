-- name: CreateOutboxEvent :one
INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type, payload, status)
VALUES (
    sqlc.arg(aggregate_type),
    sqlc.arg(aggregate_id),
    sqlc.arg(event_type),
    sqlc.arg(payload),
    'pending'
)
RETURNING id, aggregate_id, created_at, processed_at, retry_count, status, aggregate_type, event_type, payload, last_error, locked_until, next_retry_at;

-- name: CreateOutboxEventsBatch :batchexec
INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type, payload, status)
VALUES (
    sqlc.arg(aggregate_type),
    sqlc.arg(aggregate_id),
    sqlc.arg(event_type),
    sqlc.arg(payload),
    'pending'
);

-- name: FetchPendingOutboxEvents :many
WITH claimed AS (
    SELECT id
    FROM outbox_events
    WHERE aggregate_type = 'part'
      AND (
          (status = 'pending' AND (next_retry_at IS NULL OR next_retry_at <= NOW()))
          OR (status = 'processing' AND locked_until IS NOT NULL AND locked_until <= NOW())
      )
    ORDER BY id ASC
    LIMIT sqlc.arg(limit_count)
    FOR UPDATE SKIP LOCKED
)
UPDATE outbox_events AS o
SET status = 'processing',
    locked_until = NOW() + INTERVAL '60 seconds'
FROM claimed
WHERE o.id = claimed.id
RETURNING o.id, o.aggregate_id, o.created_at, o.processed_at, o.retry_count, o.status, o.aggregate_type, o.event_type, o.payload, o.last_error, o.locked_until, o.next_retry_at;

-- name: MarkOutboxEventProcessed :exec
UPDATE outbox_events
SET status = 'processed',
    processed_at = NOW(),
    locked_until = NULL,
    next_retry_at = NULL,
    last_error = NULL
WHERE id = sqlc.arg(id);

-- name: MarkOutboxEventsProcessed :exec
UPDATE outbox_events
SET status = 'processed',
    processed_at = NOW(),
    locked_until = NULL,
    next_retry_at = NULL,
    last_error = NULL
WHERE id = ANY(sqlc.arg(ids)::bigint[]);

-- name: MarkOutboxEventFailed :exec
UPDATE outbox_events
SET retry_count = retry_count + 1,
    status = 'pending',
    locked_until = NULL,
    next_retry_at = NOW() + make_interval(secs => LEAST(600, (2 * POWER(2, LEAST(retry_count, 9)))::int)),
    last_error = sqlc.arg(last_error)
WHERE id = sqlc.arg(id);

-- name: CleanupProcessedOutboxEvents :exec
DELETE FROM outbox_events
WHERE status = 'processed' AND processed_at < NOW() - INTERVAL '7 days';
