-- name: CreateOrder :one
INSERT INTO orders (
    customer_id, seller_id, seller, part, part_id, location, buyer_number,
    status, status_text, auto_deleted, created_at,
    order_number, source, payment_status, warehouse_status, delivery_method,
    transport_company, tracking_number, notes, discount, completed_at, updated_at
)
VALUES (
    sqlc.arg(customer_id), sqlc.arg(seller_id), sqlc.arg(seller), sqlc.arg(part), sqlc.arg(part_id), sqlc.arg(location), sqlc.arg(buyer_number),
    sqlc.arg(status), sqlc.arg(status_text), sqlc.arg(auto_deleted), sqlc.arg(created_at),
    sqlc.arg(order_number), sqlc.arg(source), sqlc.arg(payment_status), sqlc.arg(warehouse_status), sqlc.arg(delivery_method),
    sqlc.arg(transport_company), sqlc.arg(tracking_number), sqlc.arg(notes), sqlc.arg(discount), sqlc.arg(completed_at), sqlc.arg(updated_at)
)
RETURNING *;

-- name: GetOrderByID :one
SELECT * FROM orders
WHERE id = sqlc.arg(id);

-- name: GetOrderByIDForUpdate :one
SELECT * FROM orders
WHERE id = sqlc.arg(id)
FOR UPDATE;

-- name: FindAllOrders :many
SELECT * FROM orders
WHERE auto_deleted = FALSE
  AND status NOT IN ('completed', 'green')
ORDER BY created_at DESC;

-- name: FindCompletedOrders :many
SELECT * FROM orders
WHERE auto_deleted = TRUE
ORDER BY COALESCE(completed_at, created_at) DESC
LIMIT 200;

-- name: UpdateOrderStatus :execrows
UPDATE orders
SET status = sqlc.arg(status),
    status_text = sqlc.arg(status_text),
    updated_at = NOW()
WHERE id = sqlc.arg(id);

-- name: CompleteOrderRecord :execrows
UPDATE orders
SET status = 'completed',
    status_text = 'Выдан / Завершён',
    payment_status = 'paid',
    warehouse_status = 'shipped',
    auto_deleted = TRUE,
    completed_at = NOW(),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND auto_deleted = FALSE
  AND status NOT IN ('completed', 'green', 'cancelled', 'Отменен', 'Возврат');

-- name: DeleteOrder :execrows
DELETE FROM orders
WHERE id = sqlc.arg(id);

-- name: MarkExpiredAsAutoDeleted :exec
UPDATE orders
SET auto_deleted = TRUE
WHERE created_at <= sqlc.arg(before) AND auto_deleted = FALSE;

-- name: UpdateSellerName :exec
UPDATE orders
SET seller = sqlc.arg(seller)
WHERE seller_id = sqlc.arg(seller_id);

-- name: GetOrdersByCustomerID :many
SELECT * FROM orders
WHERE customer_id = sqlc.arg(customer_id)
ORDER BY created_at DESC;
