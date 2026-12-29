-- +goose Up
CREATE TABLE workspace_shares (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    page_id uuid REFERENCES pages(id) ON DELETE CASCADE,
    folder_id uuid REFERENCES folders(id) ON DELETE CASCADE,
    recipient_id uuid REFERENCES users(id) ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('view', 'edit')),
    invitation boolean NOT NULL DEFAULT false,
    single_use boolean NOT NULL DEFAULT false,
    expires_at timestamptz,
    consumed boolean NOT NULL DEFAULT false,
    source_id uuid REFERENCES workspace_shares(id) ON DELETE CASCADE,
    CHECK (num_nonnulls(page_id, folder_id) = 1),
    CHECK (invitation = (recipient_id IS NULL)),
    CHECK (source_id IS NULL OR NOT invitation)
);
CREATE INDEX workspace_shares_recipient_idx ON workspace_shares(recipient_id);
CREATE INDEX workspace_shares_page_idx ON workspace_shares(page_id);
CREATE INDEX workspace_shares_folder_idx ON workspace_shares(folder_id);
CREATE UNIQUE INDEX workspace_shares_direct_idx
    ON workspace_shares(page_id, folder_id, recipient_id) NULLS NOT DISTINCT WHERE NOT invitation AND source_id IS NULL;
CREATE UNIQUE INDEX workspace_shares_redemption_idx ON workspace_shares(source_id, recipient_id);

CREATE VIEW workspace_share_targets AS
SELECT id, owner_id, 'page'::text AS kind, title AS label, folder_id AS ancestor_id,
    NOT archived AND NOT workspace_folder_archived(owner_id, folder_id) AS visible FROM pages
UNION ALL
SELECT id, owner_id, 'folder'::text, name, id,
    NOT workspace_folder_archived(owner_id, id) FROM folders;

-- +goose StatementBegin
CREATE FUNCTION workspace_shared_page_role(account_id uuid, target_id uuid, target_folder uuid, target_owner uuid)
RETURNS text LANGUAGE sql STABLE AS $$
    WITH RECURSIVE ancestors AS (
        SELECT id, parent_id FROM folders WHERE owner_id = target_owner AND id = target_folder
        UNION ALL
        SELECT f.id, f.parent_id FROM folders f
        JOIN ancestors a ON f.id = a.parent_id WHERE f.owner_id = target_owner
    )
    SELECT CASE WHEN bool_or(role = 'edit') THEN 'edit' WHEN count(*) > 0 THEN 'view' ELSE '' END
    FROM workspace_shares
    WHERE recipient_id = account_id
      AND (page_id = target_id OR folder_id IN (SELECT id FROM ancestors));
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION workspace_shared_page_role(uuid, uuid, uuid, uuid);
DROP VIEW workspace_share_targets;
DROP TABLE workspace_shares;
