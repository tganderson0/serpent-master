-- name: OwnsShareTarget :one
SELECT EXISTS (
    SELECT 1 FROM workspace_share_targets
    WHERE owner_id = $1 AND kind = $2 AND id = $3
);

-- name: ListShares :many
SELECT s.id, coalesce(u.username, '')::text AS username, s.role, s.single_use, s.expires_at, s.consumed
FROM workspace_share_targets t
JOIN workspace_shares s ON (t.kind = 'page' AND s.page_id = t.id)
    OR (t.kind = 'folder' AND s.folder_id = t.id)
LEFT JOIN users u ON u.id = s.recipient_id
WHERE t.owner_id = $1 AND t.kind = $2 AND t.id = $3
ORDER BY lower(u.username) NULLS LAST, s.id;

-- name: ShareWithAccount :one
INSERT INTO workspace_shares (page_id, folder_id, recipient_id, role)
SELECT CASE WHEN t.kind = 'page' THEN t.id END, CASE WHEN t.kind = 'folder' THEN t.id END,
    u.id, sqlc.arg(role)::text
FROM workspace_share_targets t
JOIN users u ON lower(u.username) = lower(sqlc.arg(username)::text) AND u.is_active AND u.id <> t.owner_id
WHERE t.owner_id = $1 AND t.kind = $2 AND t.id = $3
ON CONFLICT (page_id, folder_id, recipient_id) WHERE NOT invitation AND source_id IS NULL DO UPDATE SET role = excluded.role
RETURNING id;

-- name: CreateShareLink :one
INSERT INTO workspace_shares (page_id, folder_id, invitation, role, single_use, expires_at)
SELECT CASE WHEN t.kind = 'page' THEN t.id END, CASE WHEN t.kind = 'folder' THEN t.id END, true, sqlc.arg(role)::text, sqlc.arg(single_use)::boolean, sqlc.narg(expires_at)::timestamptz
FROM workspace_share_targets t
WHERE t.owner_id = $1 AND t.kind = $2 AND t.id = $3
RETURNING workspace_shares.id;

-- name: UpdateShareRole :execrows
UPDATE workspace_shares s SET role = sqlc.arg(role)::text
FROM workspace_share_targets t
WHERE t.owner_id = sqlc.arg(owner_id) AND t.kind = sqlc.arg(kind) AND t.id = sqlc.arg(target_id)
  AND s.id = sqlc.arg(share_id) AND s.recipient_id IS NOT NULL
  AND ((t.kind = 'page' AND s.page_id = t.id) OR (t.kind = 'folder' AND s.folder_id = t.id));

-- name: RevokeShare :execrows
DELETE FROM workspace_shares s USING workspace_share_targets t
WHERE t.owner_id = $1 AND t.kind = $2 AND t.id = $3 AND s.id = $4
  AND ((t.kind = 'page' AND s.page_id = t.id) OR (t.kind = 'folder' AND s.folder_id = t.id));

-- name: GetShareDestination :one
SELECT t.id, t.kind, t.label, s.role AS link_role,
    CASE WHEN t.owner_id = sqlc.arg(account_id) THEN 'owner'
        ELSE workspace_shared_page_role(sqlc.arg(account_id), s.page_id, t.ancestor_id, t.owner_id)
    END::text AS current_role
FROM workspace_shares s
JOIN workspace_share_targets t ON (t.kind = 'page' AND t.id = s.page_id) OR (t.kind = 'folder' AND t.id = s.folder_id)
WHERE s.id = sqlc.arg(share_id) AND s.invitation AND t.visible;

-- name: RedeemShare :execrows
WITH claimed AS (
    UPDATE workspace_shares s SET consumed = s.single_use
    FROM workspace_share_targets t
    WHERE s.id = sqlc.arg(share_id) AND s.invitation AND NOT s.consumed
      AND (s.expires_at IS NULL OR s.expires_at > now())
      AND t.owner_id <> sqlc.arg(account_id)::uuid AND t.visible
      AND ((t.kind = 'page' AND t.id = s.page_id) OR (t.kind = 'folder' AND t.id = s.folder_id))
    RETURNING s.id, s.page_id, s.folder_id, s.role
)
INSERT INTO workspace_shares (page_id, folder_id, recipient_id, role, source_id)
SELECT page_id, folder_id, sqlc.arg(account_id), role, id FROM claimed
ON CONFLICT (source_id, recipient_id) DO UPDATE SET role = 'edit'
WHERE excluded.role = 'edit' AND workspace_shares.role = 'view';

-- name: ListSharedWorkspace :many
WITH RECURSIVE grants AS (
    SELECT page_id, folder_id, role FROM workspace_shares WHERE recipient_id = $1
), accessible_folders AS (
    SELECT f.id, f.owner_id, g.role FROM grants g JOIN folders f ON f.id = g.folder_id
    WHERE NOT f.archived AND NOT workspace_folder_archived(f.owner_id, f.parent_id)
    UNION
    SELECT f.id, f.owner_id, a.role FROM accessible_folders a
    JOIN folders f ON f.owner_id = a.owner_id AND f.parent_id = a.id
    WHERE NOT f.archived
), items AS (
    SELECT f.id, f.owner_id, f.parent_id, f.name AS label, f.sort_order, true AS is_folder,
        bool_or(a.role = 'edit') AS can_edit
    FROM accessible_folders a JOIN folders f ON f.owner_id = a.owner_id AND f.id = a.id
    GROUP BY f.id
    UNION ALL
    SELECT p.id, p.owner_id, p.folder_id, p.title, p.sort_order, false, bool_or(access.role = 'edit')
    FROM (
        SELECT g.page_id, g.role FROM grants g WHERE g.page_id IS NOT NULL
        UNION ALL
        SELECT p.id, a.role FROM accessible_folders a JOIN pages p ON p.owner_id = a.owner_id AND p.folder_id = a.id
    ) access JOIN pages p ON p.id = access.page_id
    WHERE NOT p.archived AND NOT workspace_folder_archived(p.owner_id, p.folder_id)
    GROUP BY p.id
)
SELECT items.id, parent.id AS parent_id, items.label, items.is_folder, items.can_edit, u.username AS owner_name
FROM items
JOIN users u ON u.id = items.owner_id
LEFT JOIN folders parent ON parent.id = items.parent_id AND parent.owner_id = items.owner_id
    AND EXISTS (SELECT 1 FROM accessible_folders a WHERE a.id = parent.id)
ORDER BY items.sort_order NULLS LAST, lower(items.label), items.id;

-- name: GetAccessiblePage :one
SELECT sqlc.embed(pages), CASE WHEN owner_id = sqlc.arg(account_id) THEN 'owner'
    ELSE workspace_shared_page_role(sqlc.arg(account_id), id, folder_id, owner_id) END::text AS role
FROM pages
WHERE id = sqlc.arg(id) AND NOT workspace_folder_archived(owner_id, folder_id)
  AND (owner_id = sqlc.arg(account_id) OR
      (NOT archived AND workspace_shared_page_role(sqlc.arg(account_id), id, folder_id, owner_id) <> ''));

-- name: UpdateSharedPage :one
UPDATE pages
SET title = sqlc.arg(title), markdown = sqlc.arg(markdown), revision = revision + 1
WHERE id = sqlc.arg(id) AND revision = sqlc.arg(revision) AND NOT archived
  AND NOT workspace_folder_archived(owner_id, folder_id)
  AND workspace_shared_page_role(sqlc.arg(account_id), id, folder_id, owner_id) = 'edit'
RETURNING *;
