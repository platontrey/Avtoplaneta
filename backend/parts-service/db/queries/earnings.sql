-- name: GetEarnings :one
SELECT * FROM earnings WHERE id = 1;

-- name: GetEarningsVersion :one
SELECT updated_at FROM earnings WHERE id = 1;

-- name: UpdateEarnings :exec
INSERT INTO earnings (id, total_amount, updated_at)
VALUES (1, sqlc.arg(total_amount), NOW())
ON CONFLICT (id) DO UPDATE
SET total_amount = EXCLUDED.total_amount,
    updated_at = NOW();

-- name: IncrementEarnings :one
INSERT INTO earnings (id, total_amount, updated_at)
VALUES (1, GREATEST(0, sqlc.arg(delta)::double precision), NOW())
ON CONFLICT (id) DO UPDATE
SET total_amount = GREATEST(0, earnings.total_amount + sqlc.arg(delta)::double precision),
    updated_at = NOW()
RETURNING total_amount;

-- name: UpsertEarnings :one
INSERT INTO earnings (id, total_amount, updated_at)
VALUES (1, sqlc.arg(total_amount), NOW())
ON CONFLICT (id) DO UPDATE SET total_amount = EXCLUDED.total_amount, updated_at = NOW()
RETURNING *;

-- name: CreateEarnings :one
INSERT INTO earnings (id, total_amount, updated_at)
VALUES (1, sqlc.arg(total_amount), NOW())
ON CONFLICT (id) DO UPDATE SET updated_at = earnings.updated_at
RETURNING *;

-- name: RecordOrderEarnings :execrows
INSERT INTO processed_order_earnings (order_id, amount, processed_at, reversed_at)
VALUES (sqlc.arg(order_id), sqlc.arg(amount), NOW(), NULL)
ON CONFLICT (order_id) DO NOTHING;

-- name: ReverseOrderEarnings :one
UPDATE processed_order_earnings
SET reversed_at = NOW()
WHERE order_id = sqlc.arg(order_id)
  AND reversed_at IS NULL
RETURNING amount;
