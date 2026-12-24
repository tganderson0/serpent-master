-- +goose Up
ALTER TABLE pages
    DROP CONSTRAINT pages_markdown_check,
    ADD CONSTRAINT pages_markdown_check CHECK (octet_length(markdown) <= 16777216);

-- +goose Down
-- Refuse to roll back if larger documents exist. Never truncate a page.
ALTER TABLE pages
    DROP CONSTRAINT pages_markdown_check,
    ADD CONSTRAINT pages_markdown_check CHECK (octet_length(markdown) <= 1048576);
