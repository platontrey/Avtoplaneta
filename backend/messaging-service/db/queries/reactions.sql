-- name: GetReactionByID :one
SELECT id, message_id, user_id, emoji
FROM reactions
WHERE id = sqlc.arg(id);

-- name: CreateReaction :one
WITH inserted AS (
    INSERT INTO reactions (message_id, user_id, emoji)
    VALUES (
        sqlc.arg(message_id),
        sqlc.arg(user_id),
        sqlc.arg(emoji)
    )
    ON CONFLICT (message_id, user_id, emoji) DO NOTHING
    RETURNING id, message_id, user_id, emoji
)
SELECT id, message_id, user_id, emoji FROM inserted
UNION ALL
SELECT r.id, r.message_id, r.user_id, r.emoji
FROM reactions r
WHERE r.message_id = sqlc.arg(message_id)
  AND r.user_id = sqlc.arg(user_id)
  AND r.emoji = sqlc.arg(emoji)
  AND NOT EXISTS (SELECT 1 FROM inserted)
LIMIT 1;

-- name: DeleteReaction :exec
DELETE FROM reactions
WHERE id = sqlc.arg(id);

-- name: DeleteReactionByFields :exec
DELETE FROM reactions
WHERE message_id = sqlc.arg(message_id)
  AND user_id = sqlc.arg(user_id)
  AND emoji = sqlc.arg(emoji);

-- name: GetReactionsByMessageIDs :many
SELECT id, message_id, user_id, emoji
FROM reactions
WHERE message_id = ANY(sqlc.arg(message_ids)::bigint[]);

-- name: GetMentionsByMessageIDs :many
SELECT id, message_id, resource_id, type, text
FROM mentions
WHERE message_id = ANY(sqlc.arg(message_ids)::bigint[]);

-- name: CreateMention :one
INSERT INTO mentions (message_id, type, resource_id, text)
VALUES (
    sqlc.arg(message_id),
    sqlc.arg(type),
    sqlc.arg(resource_id),
    sqlc.arg(text)
)
RETURNING id, message_id, resource_id, type, text;
