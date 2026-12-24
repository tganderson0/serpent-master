-- +goose Up
ALTER TABLE folders ADD COLUMN archived boolean NOT NULL DEFAULT false;

ALTER TABLE folders DROP CONSTRAINT folders_owner_id_parent_id_fkey,
    ADD FOREIGN KEY (owner_id, parent_id) REFERENCES folders(owner_id, id) ON DELETE CASCADE;
ALTER TABLE pages DROP CONSTRAINT pages_owner_id_folder_id_fkey,
    ADD FOREIGN KEY (owner_id, folder_id) REFERENCES folders(owner_id, id) ON DELETE CASCADE;

-- +goose StatementBegin
CREATE FUNCTION workspace_folder_archived(account_id uuid, start_id uuid)
RETURNS boolean LANGUAGE sql STABLE AS $$
    WITH RECURSIVE ancestors AS (
        SELECT parent_id, archived FROM folders WHERE owner_id = account_id AND id = start_id
        UNION ALL
        SELECT f.parent_id, f.archived FROM folders f
        JOIN ancestors a ON f.id = a.parent_id WHERE f.owner_id = account_id
    )
    SELECT EXISTS (SELECT 1 FROM ancestors WHERE archived);
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION workspace_folder_archived(uuid, uuid);
ALTER TABLE pages DROP CONSTRAINT pages_owner_id_folder_id_fkey,
    ADD FOREIGN KEY (owner_id, folder_id) REFERENCES folders(owner_id, id);
ALTER TABLE folders DROP CONSTRAINT folders_owner_id_parent_id_fkey,
    ADD FOREIGN KEY (owner_id, parent_id) REFERENCES folders(owner_id, id);
ALTER TABLE folders DROP COLUMN archived;
