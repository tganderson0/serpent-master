-- +goose Up
CREATE TABLE folders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    parent_id UUID,
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    UNIQUE (owner_id, id),
    FOREIGN KEY (owner_id, parent_id) REFERENCES folders(owner_id, id)
);
CREATE INDEX folders_owner_parent_idx ON folders (owner_id, parent_id);

CREATE TABLE pages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder_id UUID,
    title TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    markdown TEXT NOT NULL DEFAULT '' CHECK (octet_length(markdown) <= 1048576),
    revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0),
    FOREIGN KEY (owner_id, folder_id) REFERENCES folders(owner_id, id)
);
CREATE INDEX pages_owner_folder_idx ON pages (owner_id, folder_id);

-- +goose Down
DROP TABLE pages;
DROP TABLE folders;
