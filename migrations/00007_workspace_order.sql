-- +goose Up
ALTER TABLE folders ADD COLUMN sort_order bigint;
ALTER TABLE pages ADD COLUMN sort_order bigint;

-- +goose Down
ALTER TABLE pages DROP COLUMN sort_order;
ALTER TABLE folders DROP COLUMN sort_order;
