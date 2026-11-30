-- name: GetConversations :many
SELECT c.id, c.created_at, c.last_message_at, c.title, c.last_message, c.participants,
       COALESCE(u.unread_count, 0)::bigint AS unread_count
FROM conversations c
LEFT JOIN LATERAL (
    SELECT COUNT(*) AS unread_count
    FROM messages m
    WHERE m.conversation_id = c.id
      AND m.sender_id != sqlc.arg(user_id)::bigint
      AND NOT (m.read_by @> ARRAY[sqlc.arg(user_id)::bigint])
) u ON TRUE
WHERE c.participants @> ARRAY[sqlc.arg(user_id)::bigint]
ORDER BY c.last_message_at DESC
LIMIT 200;

-- name: GetConversation :one
SELECT id, created_at, last_message_at, title, last_message, participants
FROM conversations
WHERE id = sqlc.arg(id);

-- name: CreateConversation :one
INSERT INTO conversations (participants, title, created_at, last_message_at, last_message)
VALUES (
    sqlc.arg(participants),
    sqlc.arg(title),
    sqlc.arg(created_at),
    sqlc.arg(last_message_at),
    sqlc.arg(last_message)
)
RETURNING id, created_at, last_message_at, title, last_message, participants;

-- name: UpdateConversation :one
UPDATE conversations
SET title = sqlc.arg(title),
    last_message_at = sqlc.arg(last_message_at),
    last_message = sqlc.arg(last_message),
    participants = sqlc.arg(participants)
WHERE id = sqlc.arg(id)
RETURNING id, created_at, last_message_at, title, last_message, participants;

-- name: UpdateConversationLastMessage :exec
UPDATE conversations
SET last_message_at = sqlc.arg(last_message_at),
    last_message = sqlc.arg(last_message)
WHERE id = sqlc.arg(id);

-- name: DeleteConversation :exec
DELETE FROM conversations
WHERE id = sqlc.arg(id);
