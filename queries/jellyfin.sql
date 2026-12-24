-- name: GetJellyfinConnection :one
SELECT owner_id, server_url, jellyfin_user_id, access_token
FROM jellyfin_connections WHERE owner_id = $1;

-- name: SaveJellyfinConnection :exec
INSERT INTO jellyfin_connections (owner_id, server_url, jellyfin_user_id, access_token)
VALUES ($1, $2, $3, $4)
ON CONFLICT (owner_id) DO UPDATE SET
    server_url = EXCLUDED.server_url,
    jellyfin_user_id = EXCLUDED.jellyfin_user_id,
    access_token = EXCLUDED.access_token;

-- name: DeleteJellyfinConnection :exec
DELETE FROM jellyfin_connections WHERE owner_id = $1;
