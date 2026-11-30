-- name: CreateActivityLog :one
INSERT INTO user_activity_logs (user_id, user_name, user_email, action, resource_type, resource_id, details, ip_address, user_agent)
VALUES (
    sqlc.arg(user_id)::bigint,
    sqlc.arg(user_name)::text,
    sqlc.arg(user_email)::text,
    sqlc.arg(action)::text,
    sqlc.arg(resource_type)::text,
    sqlc.narg(resource_id)::bigint,
    sqlc.narg(details)::text,
    sqlc.narg(ip_address)::text,
    sqlc.narg(user_agent)::text
)
RETURNING id, user_id, user_name, user_email, action, resource_type, resource_id, details, ip_address, user_agent, created_at;
