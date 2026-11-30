-- name: GetNotificationsByUserID :many
SELECT id, user_id, related_id, created_at, read, type, message
FROM notifications
WHERE user_id = sqlc.arg(user_id)
ORDER BY created_at DESC
LIMIT 200;

-- name: CreateNotification :one
INSERT INTO notifications (user_id, type, message, read, created_at, related_id)
VALUES (
    sqlc.arg(user_id),
    sqlc.arg(type),
    sqlc.arg(message),
    sqlc.arg(read),
    sqlc.arg(created_at),
    sqlc.arg(related_id)
)
RETURNING id, user_id, related_id, created_at, read, type, message;

-- name: MarkNotificationRead :execrows
UPDATE notifications
SET read = TRUE
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);

-- name: MarkNotificationReadByID :execrows
UPDATE notifications
SET read = TRUE
WHERE id = sqlc.arg(id);

-- name: MarkAllNotificationsRead :exec
UPDATE notifications
SET read = TRUE
WHERE user_id = sqlc.arg(user_id);
