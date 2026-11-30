-- name: CreateOrderItem :one
INSERT INTO order_items (order_id, part_id, quantity, price, part_name_snapshot)
VALUES (sqlc.arg(order_id), sqlc.arg(part_id), sqlc.arg(quantity), sqlc.arg(price), sqlc.arg(part_name_snapshot))
RETURNING *;

-- name: GetOrderItemsByOrderID :many
SELECT * FROM order_items
WHERE order_id = sqlc.arg(order_id)
ORDER BY id ASC;

-- name: GetOrderItemsByOrderIDs :many
SELECT * FROM order_items
WHERE order_id = ANY(sqlc.arg(order_ids)::bigint[])
ORDER BY id ASC;

-- name: FindOrderItem :one
SELECT * FROM order_items
WHERE order_id = sqlc.arg(order_id) AND part_id = sqlc.arg(part_id);

-- name: GetOrderItemByIDForUpdate :one
SELECT * FROM order_items
WHERE id = sqlc.arg(id) AND order_id = sqlc.arg(order_id)
FOR UPDATE;

-- name: UpdateOrderItem :execrows
UPDATE order_items
SET quantity = sqlc.arg(quantity),
    price = sqlc.arg(price)
WHERE id = sqlc.arg(id);

-- name: DeleteOrderItem :execrows
DELETE FROM order_items
WHERE id = sqlc.arg(id) AND order_id = sqlc.arg(order_id);

-- name: DeleteOrderItemsByOrderID :exec
DELETE FROM order_items
WHERE order_id = sqlc.arg(order_id);
