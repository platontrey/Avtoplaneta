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

-- name: AcquireOrderStockLock :exec
SELECT pg_advisory_xact_lock(sqlc.arg(order_id)::bigint);

-- name: GetPartStockStateForUpdate :one
SELECT id, quantity, to_delete_at, deleted_at
FROM parts
WHERE id = sqlc.arg(id)
FOR UPDATE;

-- name: GetOrderPartNetDeducted :one
SELECT COALESCE(SUM(
    CASE
        WHEN operation_type = 'decrease' THEN amount
        WHEN operation_type = 'increase' THEN -amount
        ELSE 0
    END
), 0)::bigint AS net_deducted
FROM part_stock_operations
WHERE part_id = sqlc.arg(part_id)
  AND (
    operation_id LIKE 'create-order-' || sqlc.arg(order_id)::bigint || '-%'
    OR operation_id LIKE 'compensate-create-order-' || sqlc.arg(order_id)::bigint || '-%'
    OR operation_id LIKE 'order-' || sqlc.arg(order_id)::bigint || '-%'
    OR operation_id LIKE 'cancel-order-' || sqlc.arg(order_id)::bigint || '-%'
    OR operation_id LIKE 'delete-order-' || sqlc.arg(order_id)::bigint || '-%'
    OR operation_id LIKE 'reconcile-order-' || sqlc.arg(order_id)::bigint || '-%'
    OR operation_id LIKE 'complete-order-' || sqlc.arg(order_id)::bigint || '-%'
  );
