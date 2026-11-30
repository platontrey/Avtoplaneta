-- name: GetMessagesByConversationID :many
WITH recent_messages AS (
    SELECT id, conversation_id, sender_id, created_at, message_type, voice_url, content, read_by, attachments, search_vector
    FROM messages
    WHERE conversation_id = sqlc.arg(conversation_id)
    ORDER BY id DESC
    LIMIT 500
)
SELECT id, conversation_id, sender_id, created_at, message_type, voice_url, content, read_by, attachments, search_vector
FROM recent_messages
ORDER BY created_at ASC, id ASC;

-- name: GetMessageByID :one
SELECT id, conversation_id, sender_id, created_at, message_type, voice_url, content, read_by, attachments, search_vector
FROM messages
WHERE id = sqlc.arg(id);

-- name: CreateMessage :one
INSERT INTO messages (conversation_id, sender_id, content, message_type, voice_url, created_at, read_by, attachments)
VALUES (
    sqlc.arg(conversation_id),
    sqlc.arg(sender_id),
    sqlc.arg(content),
    sqlc.arg(message_type),
    sqlc.arg(voice_url),
    sqlc.arg(created_at),
    sqlc.arg(read_by),
    sqlc.arg(attachments)
)
RETURNING id, conversation_id, sender_id, created_at, message_type, voice_url, content, read_by, attachments, search_vector;

-- name: DeleteMessage :exec
DELETE FROM messages
WHERE id = sqlc.arg(id);

-- name: DeleteMessagesByConversationID :exec
DELETE FROM messages
WHERE conversation_id = sqlc.arg(conversation_id);

-- name: AddUserToReadBy :exec
UPDATE messages
SET read_by = array_append(read_by, sqlc.arg(user_id)::bigint)
WHERE id = sqlc.arg(message_id) AND NOT (read_by @> ARRAY[sqlc.arg(user_id)::bigint]);

-- name: SearchMessagesWithUser :many
SELECT m.id, m.conversation_id, m.sender_id, m.created_at, m.message_type, m.voice_url, m.content, m.read_by, m.attachments, m.search_vector
FROM messages m
JOIN conversations c ON m.conversation_id = c.id
WHERE c.participants @> ARRAY[sqlc.arg(user_id)::bigint]
  AND (m.search_vector @@ plainto_tsquery('russian', sqlc.arg(query)::text) OR m.content ILIKE '%' || sqlc.arg(query)::text || '%')
ORDER BY m.created_at DESC
LIMIT sqlc.arg(limit_val)::integer OFFSET sqlc.arg(offset_val)::integer;

-- name: SearchMessagesAll :many
SELECT m.id, m.conversation_id, m.sender_id, m.created_at, m.message_type, m.voice_url, m.content, m.read_by, m.attachments, m.search_vector
FROM messages m
WHERE (m.search_vector @@ plainto_tsquery('russian', sqlc.arg(query)::text) OR m.content ILIKE '%' || sqlc.arg(query)::text || '%')
ORDER BY m.created_at DESC
LIMIT sqlc.arg(limit_val)::integer OFFSET sqlc.arg(offset_val)::integer;
