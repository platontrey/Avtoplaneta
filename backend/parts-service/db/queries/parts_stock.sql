-- name: DecreasePartQuantity :execrows
UPDATE parts
SET quantity = CASE
        WHEN quantity - sqlc.arg(amount)::integer <= 0 THEN -1
        ELSE quantity - sqlc.arg(amount)::integer
    END,
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND deleted_at IS NULL
  AND to_delete_at IS NULL
  AND quantity >= sqlc.arg(amount)::integer;

-- name: IncreasePartQuantity :execrows
UPDATE parts
SET quantity = CASE
        WHEN quantity = -1 THEN sqlc.arg(amount)::integer
        ELSE quantity + sqlc.arg(amount)::integer
    END,
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND deleted_at IS NULL;

-- name: GetPartStockState :one
SELECT id, quantity, to_delete_at, deleted_at
FROM parts
WHERE id = sqlc.arg(id);

-- name: RecordStockOperation :execrows
INSERT INTO part_stock_operations (operation_id, part_id, operation_type, amount)
VALUES (sqlc.arg(operation_id), sqlc.arg(part_id), sqlc.arg(operation_type), sqlc.arg(amount))
ON CONFLICT (operation_id, part_id, operation_type) DO NOTHING;

-- name: GetInventoryVersion :one
SELECT MAX(updated_at)::timestamptz AS last_change, COUNT(*)::bigint AS alive
FROM parts
WHERE deleted_at IS NULL;
