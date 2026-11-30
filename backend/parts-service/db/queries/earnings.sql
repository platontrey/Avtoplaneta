-- name: GetEarnings :one
SELECT * FROM earnings ORDER BY id LIMIT 1;

-- name: UpdateEarnings :exec
UPDATE earnings SET total_amount = sqlc.arg(total_amount), updated_at = NOW() WHERE id = sqlc.arg(id);

-- name: IncrementEarnings :one
WITH target AS (
    SELECT id FROM earnings ORDER BY id LIMIT 1
)
UPDATE earnings
SET total_amount = earnings.total_amount + sqlc.arg(delta),
    updated_at = NOW()
FROM target
WHERE earnings.id = target.id
RETURNING earnings.total_amount;

-- name: UpsertEarnings :one
INSERT INTO earnings (total_amount, updated_at)
VALUES (sqlc.arg(total_amount), NOW())
ON CONFLICT (id) DO UPDATE SET total_amount = EXCLUDED.total_amount, updated_at = NOW()
RETURNING *;

-- name: CreateEarnings :one
INSERT INTO earnings (total_amount, updated_at) VALUES (sqlc.arg(total_amount), NOW()) RETURNING *;
