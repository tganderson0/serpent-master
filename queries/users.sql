-- name: FindUserByUsername :one
SELECT id, username, password_hash, is_admin, is_active, must_change_password, created_at, updated_at, session_version
FROM users
WHERE lower(username) = lower(sqlc.arg(username)::text);

-- name: CreateUser :one
INSERT INTO users (username, password_hash)
VALUES ($1, $2)
ON CONFLICT (lower(username)) DO NOTHING
RETURNING *;

-- name: GetUser :one
SELECT * FROM users WHERE id = $1;

-- name: RehashPassword :execrows
UPDATE users SET password_hash = sqlc.arg(new_hash), updated_at = NOW()
WHERE id = sqlc.arg(id) AND password_hash = sqlc.arg(old_hash) AND is_active;

-- name: RevokeUserSessions :exec
UPDATE users SET session_version = session_version + 1 WHERE id = $1;
