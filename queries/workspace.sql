-- name: ListWorkspaceItems :many
SELECT * FROM (
    SELECT id, parent_id, name AS label, archived, sort_order, true AS is_folder
    FROM folders f WHERE f.owner_id = $1 AND NOT workspace_folder_archived(f.owner_id, f.parent_id)
    UNION ALL
    SELECT id, folder_id, title, archived, sort_order, false
    FROM pages p WHERE p.owner_id = $1 AND NOT workspace_folder_archived(p.owner_id, p.folder_id)
) AS items
ORDER BY sort_order NULLS LAST, lower(label), id;

-- name: CreateFolder :one
INSERT INTO folders (owner_id, parent_id, name)
SELECT sqlc.arg(owner_id)::uuid, sqlc.narg(parent_id)::uuid, sqlc.arg(name)::text
WHERE NOT workspace_folder_archived(sqlc.arg(owner_id), sqlc.narg(parent_id))
RETURNING id, parent_id, name, archived, sort_order;

-- name: CreatePage :one
INSERT INTO pages (owner_id, folder_id, title)
SELECT sqlc.arg(owner_id)::uuid, sqlc.narg(folder_id)::uuid, sqlc.arg(title)::text
WHERE NOT workspace_folder_archived(sqlc.arg(owner_id), sqlc.narg(folder_id))
RETURNING *;

-- name: GetPage :one
SELECT * FROM pages WHERE owner_id = $1 AND id = $2 AND NOT workspace_folder_archived(owner_id, folder_id);

-- name: UpdatePage :one
UPDATE pages
SET title = sqlc.arg(title), folder_id = sqlc.narg(folder_id), markdown = sqlc.arg(markdown),
    revision = revision + 1,
    sort_order = CASE WHEN pages.folder_id IS NOT DISTINCT FROM sqlc.narg(folder_id)::uuid THEN sort_order END
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND revision = sqlc.arg(revision) AND NOT archived
  AND NOT workspace_folder_archived(owner_id, pages.folder_id)
  AND NOT workspace_folder_archived(owner_id, sqlc.narg(folder_id))
RETURNING *;

-- name: RenamePage :one
UPDATE pages SET title = sqlc.arg(title), revision = revision + 1
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND revision = sqlc.arg(revision)
  AND NOT workspace_folder_archived(owner_id, folder_id)
RETURNING *;

-- name: RenameFolder :one
UPDATE folders SET name = sqlc.arg(name)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id)
  AND NOT workspace_folder_archived(owner_id, parent_id)
RETURNING id, parent_id, name, archived, sort_order;

-- name: SetPageArchived :one
UPDATE pages
SET archived = sqlc.arg(archived), revision = revision + 1
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND revision = sqlc.arg(revision)
  AND NOT workspace_folder_archived(owner_id, folder_id)
RETURNING *;

-- name: DeletePage :execrows
DELETE FROM pages WHERE owner_id = $1 AND id = $2 AND revision = $3 AND NOT workspace_folder_archived(owner_id, folder_id);

-- name: SetFolderArchived :one
UPDATE folders SET archived = sqlc.arg(archived)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id)
  AND NOT workspace_folder_archived(owner_id, parent_id)
RETURNING id, parent_id, name, archived, sort_order;

-- name: DeleteFolder :execrows
DELETE FROM folders WHERE owner_id = $1 AND id = $2
  AND NOT workspace_folder_archived(owner_id, parent_id);

-- name: ReorderWorkspace :one
WITH RECURSIVE ancestors AS (
    SELECT f.id, f.parent_id, f.archived FROM folders f
    WHERE f.owner_id = sqlc.arg(owner_id) AND f.id = sqlc.narg(destination_id)::uuid
    UNION
    SELECT f.id, f.parent_id, f.archived FROM folders f
    JOIN ancestors a ON f.id = a.parent_id
    WHERE f.owner_id = sqlc.arg(owner_id)
), candidate_folders AS MATERIALIZED (
    SELECT f.id FROM folders f
    WHERE f.owner_id = sqlc.arg(owner_id) AND NOT f.archived
      AND NOT workspace_folder_archived(f.owner_id, f.parent_id)
      AND CASE WHEN sqlc.arg(is_folder)::boolean AND f.id = sqlc.arg(item_id)
          THEN f.parent_id IS NOT DISTINCT FROM sqlc.narg(source_id)::uuid
          ELSE f.parent_id IS NOT DISTINCT FROM sqlc.narg(destination_id)::uuid END
    ORDER BY f.id FOR UPDATE
), candidate_pages AS MATERIALIZED (
    SELECT p.id FROM pages p
    WHERE p.owner_id = sqlc.arg(owner_id) AND NOT p.archived
      AND NOT workspace_folder_archived(p.owner_id, p.folder_id)
      AND CASE WHEN NOT sqlc.arg(is_folder)::boolean AND p.id = sqlc.arg(item_id)
          THEN p.folder_id IS NOT DISTINCT FROM sqlc.narg(source_id)::uuid
          ELSE p.folder_id IS NOT DISTINCT FROM sqlc.narg(destination_id)::uuid END
    ORDER BY p.id FOR UPDATE
), candidates AS (
    SELECT f.id, true AS is_folder FROM candidate_folders f
    UNION ALL
    SELECT p.id, false FROM candidate_pages p
), requested AS (
    SELECT id, position FROM unnest(sqlc.arg(item_ids)::uuid[]) WITH ORDINALITY AS items(id, position)
), placements AS MATERIALIZED (
    SELECT c.id, c.is_folder, r.position
    FROM candidates c JOIN requested r ON r.id = c.id
    WHERE EXISTS (
        SELECT 1 FROM candidates item WHERE item.id = sqlc.arg(item_id) AND item.is_folder = sqlc.arg(is_folder)
    )
    AND (sqlc.narg(destination_id)::uuid IS NULL OR EXISTS (SELECT 1 FROM ancestors))
    AND NOT EXISTS (
        SELECT 1 FROM ancestors a WHERE a.archived OR (sqlc.arg(is_folder) AND a.id = sqlc.arg(item_id))
    )
    AND (SELECT count(*) FROM candidates) = (SELECT count(*) FROM requested)
    AND (SELECT count(*) FROM candidates) = (
        SELECT count(DISTINCT sibling.id) FROM candidates sibling JOIN requested r ON r.id = sibling.id
    )
), updated_folders AS (
    UPDATE folders SET parent_id = sqlc.narg(destination_id)::uuid, sort_order = placements.position
    FROM placements
    WHERE folders.owner_id = sqlc.arg(owner_id) AND placements.is_folder AND folders.id = placements.id
    RETURNING folders.id
), updated_pages AS (
    UPDATE pages
    SET sort_order = placements.position,
        folder_id = sqlc.narg(destination_id)::uuid,
        revision = revision + CASE WHEN folder_id IS DISTINCT FROM sqlc.narg(destination_id)::uuid THEN 1 ELSE 0 END
    FROM placements
    WHERE pages.owner_id = sqlc.arg(owner_id) AND NOT placements.is_folder AND pages.id = placements.id
    RETURNING CASE WHEN NOT sqlc.arg(is_folder) AND pages.id = sqlc.arg(item_id) THEN pages.revision ELSE 0 END AS moved_revision
)
SELECT CASE WHEN EXISTS (SELECT 1 FROM updated_folders) OR EXISTS (SELECT 1 FROM updated_pages)
    THEN coalesce((SELECT max(moved_revision) FROM updated_pages), 0) ELSE -1 END::int;

-- name: LockWorkspaceOrder :one
SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE;
