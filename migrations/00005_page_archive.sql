-- +goose Up
ALTER TABLE pages ADD COLUMN archived boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE pages DROP COLUMN archived;
