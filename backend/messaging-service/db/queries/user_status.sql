-- name: GetUserStatuses :many
SELECT id, user_id, last_seen, is_online
FROM user_status
ORDER BY last_seen DESC
LIMIT 500;

-- name: GetUserStatusesByUserIDs :many
SELECT id, user_id, last_seen, is_online
FROM user_status
WHERE user_id = ANY(sqlc.arg(user_ids)::bigint[]);

-- name: GetUserStatusByUserID :one
SELECT id, user_id, last_seen, is_online
FROM user_status
WHERE user_id = sqlc.arg(user_id);

-- name: UpsertUserStatus :one
INSERT INTO user_status (user_id, is_online, last_seen)
VALUES (
    sqlc.arg(user_id),
    sqlc.arg(is_online),
    sqlc.arg(last_seen)
)
ON CONFLICT (user_id)
DO UPDATE SET is_online = EXCLUDED.is_online,
              last_seen = EXCLUDED.last_seen
RETURNING id, user_id, last_seen, is_online;
