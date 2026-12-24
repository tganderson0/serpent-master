-- +goose Up
CREATE TABLE jellyfin_connections (
    owner_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    server_url TEXT NOT NULL,
    jellyfin_user_id TEXT NOT NULL,
    access_token TEXT NOT NULL
);

-- +goose Down
DROP TABLE jellyfin_connections;
