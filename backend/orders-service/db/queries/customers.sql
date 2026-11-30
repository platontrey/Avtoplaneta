-- name: CreateCustomer :one
INSERT INTO customers (
    name, phone, city, preferred_tk, passport_or_inn,
    category, discount_percent, notes, created_at, updated_at
)
VALUES (sqlc.arg(name), sqlc.arg(phone), sqlc.arg(city), sqlc.arg(preferred_tk), sqlc.arg(passport_or_inn), sqlc.arg(category), sqlc.arg(discount_percent), sqlc.arg(notes), sqlc.arg(created_at), sqlc.arg(updated_at))
RETURNING *;

-- name: GetCustomerByID :one
SELECT * FROM customers
WHERE id = sqlc.arg(id);

-- name: GetCustomerByPhone :one
SELECT * FROM customers
WHERE phone = sqlc.arg(phone)
LIMIT 1;

-- name: ListCustomersWithStats :many
WITH order_totals AS (
    SELECT order_id, SUM(price * quantity) AS total
    FROM order_items
    GROUP BY order_id
)
SELECT c.id, c.name, c.phone, c.city, c.preferred_tk, c.passport_or_inn,
       c.category, c.discount_percent, c.notes, c.created_at, c.updated_at,
       COUNT(o.id) FILTER (WHERE o.status NOT IN ('cancelled', 'Отменен', 'Возврат'))::bigint AS total_orders,
       COALESCE(SUM(
           CASE
               WHEN o.status NOT IN ('cancelled', 'Отменен', 'Возврат')
                    AND (o.auto_deleted = TRUE OR o.status IN ('green', 'completed') OR o.payment_status = 'paid')
               THEN GREATEST(COALESCE(order_totals.total, 0) - COALESCE(o.discount, 0), 0)
               ELSE 0
           END
       ), 0)::double precision AS total_spent,
       MAX(o.created_at) FILTER (WHERE o.status NOT IN ('cancelled', 'Отменен', 'Возврат'))::timestamptz AS last_order_at
FROM customers c
LEFT JOIN orders o ON o.customer_id = c.id
LEFT JOIN order_totals ON order_totals.order_id = o.id
WHERE (sqlc.arg(category)::text = '' OR c.category = sqlc.arg(category)::text)
  AND (sqlc.arg(search)::text = '' OR
       c.name ILIKE '%' || sqlc.arg(search)::text || '%' OR
       c.phone ILIKE '%' || sqlc.arg(search)::text || '%' OR
       c.city ILIKE '%' || sqlc.arg(search)::text || '%' OR
       c.preferred_tk ILIKE '%' || sqlc.arg(search)::text || '%')
GROUP BY c.id
ORDER BY c.updated_at DESC
LIMIT sqlc.arg(limit_val)::int OFFSET sqlc.arg(offset_val)::int;

-- name: UpdateCustomer :one
UPDATE customers
SET name = sqlc.arg(name),
    phone = sqlc.arg(phone),
    city = sqlc.arg(city),
    preferred_tk = sqlc.arg(preferred_tk),
    passport_or_inn = sqlc.arg(passport_or_inn),
    category = sqlc.arg(category),
    discount_percent = sqlc.arg(discount_percent),
    notes = sqlc.arg(notes),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteCustomer :exec
DELETE FROM customers
WHERE id = sqlc.arg(id);
