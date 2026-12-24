-- name: ListFolders :many
SELECT id, parent_id, name, archived FROM folders WHERE owner_id = $1 AND NOT workspace_folder_archived(owner_id, parent_id) ORDER BY sort_order NULLS LAST, lower(name), id;

-- name: CreateFolder :one
INSERT INTO folders (owner_id, parent_id, name)
SELECT sqlc.arg(owner_id)::uuid, sqlc.narg(parent_id)::uuid, sqlc.arg(name)::text
WHERE NOT workspace_folder_archived(sqlc.arg(owner_id), sqlc.narg(parent_id))
RETURNING id, parent_id, name, archived;

-- name: ListPages :many
SELECT id, folder_id, title, archived FROM pages WHERE owner_id = $1 AND NOT workspace_folder_archived(owner_id, folder_id) ORDER BY sort_order NULLS LAST, lower(title), id;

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
RETURNING id, parent_id, name, archived;

-- name: DeleteFolder :execrows
DELETE FROM folders WHERE owner_id = $1 AND id = $2
  AND NOT workspace_folder_archived(owner_id, parent_id);

-- name: ReorderFolders :one
WITH RECURSIVE ancestors AS (
    SELECT f.id, f.parent_id, f.archived FROM folders f
    WHERE f.owner_id = sqlc.arg(owner_id) AND f.id = sqlc.narg(destination_id)::uuid
    UNION
    SELECT f.id, f.parent_id, f.archived FROM folders f
    JOIN ancestors a ON f.id = a.parent_id
    WHERE f.owner_id = sqlc.arg(owner_id)
), candidates AS MATERIALIZED (
    SELECT f.id FROM folders f
    WHERE f.owner_id = sqlc.arg(owner_id) AND NOT f.archived
      AND NOT workspace_folder_archived(f.owner_id, f.parent_id)
      AND (f.parent_id IS NOT DISTINCT FROM sqlc.narg(destination_id)::uuid OR f.id = sqlc.arg(item_id))
      AND (f.id <> sqlc.arg(item_id) OR f.parent_id IS NOT DISTINCT FROM sqlc.narg(source_id)::uuid)
    ORDER BY f.id FOR UPDATE
), requested AS (
    SELECT id, position FROM unnest(sqlc.arg(item_ids)::uuid[]) WITH ORDINALITY AS items(id, position)
), updated AS (
    UPDATE folders SET parent_id = sqlc.narg(destination_id)::uuid, sort_order = requested.position
    FROM requested JOIN candidates USING (id)
    WHERE folders.owner_id = sqlc.arg(owner_id) AND folders.id = candidates.id
      AND sqlc.arg(item_id) IN (SELECT candidates.id FROM candidates)
      AND (sqlc.narg(destination_id)::uuid IS NULL OR EXISTS (SELECT 1 FROM ancestors))
      AND NOT EXISTS (SELECT 1 FROM ancestors a WHERE a.archived OR a.id = sqlc.arg(item_id))
      AND (SELECT count(*) FROM candidates) = (SELECT count(*) FROM requested)
      AND (SELECT count(*) FROM candidates) = (SELECT count(DISTINCT id) FROM requested JOIN candidates USING (id))
    RETURNING folders.id
)
SELECT count(*) FROM updated;

-- name: ReorderPages :one
WITH candidates AS MATERIALIZED (
    SELECT p.id FROM pages p
    WHERE p.owner_id = sqlc.arg(owner_id) AND NOT p.archived
      AND NOT workspace_folder_archived(p.owner_id, p.folder_id)
      AND (p.folder_id IS NOT DISTINCT FROM sqlc.narg(destination_id)::uuid OR p.id = sqlc.arg(item_id))
      AND (p.id <> sqlc.arg(item_id) OR p.folder_id IS NOT DISTINCT FROM sqlc.narg(source_id)::uuid)
    ORDER BY p.id FOR UPDATE
), requested AS (
    SELECT id, position FROM unnest(sqlc.arg(item_ids)::uuid[]) WITH ORDINALITY AS items(id, position)
), updated AS (
    UPDATE pages
    SET sort_order = requested.position,
        folder_id = sqlc.narg(destination_id)::uuid,
        revision = revision + CASE WHEN folder_id IS DISTINCT FROM sqlc.narg(destination_id)::uuid THEN 1 ELSE 0 END
    FROM requested JOIN candidates USING (id)
    WHERE pages.owner_id = sqlc.arg(owner_id) AND pages.id = candidates.id
      AND sqlc.arg(item_id) IN (SELECT candidates.id FROM candidates)
      AND (SELECT count(*) FROM candidates) = (SELECT count(*) FROM requested)
      AND (SELECT count(*) FROM candidates) = (SELECT count(DISTINCT id) FROM requested JOIN candidates USING (id))
      AND (sqlc.narg(destination_id)::uuid IS NULL OR EXISTS (
          SELECT 1 FROM folders f
          WHERE f.owner_id = sqlc.arg(owner_id) AND f.id = sqlc.narg(destination_id)::uuid
            AND NOT workspace_folder_archived(f.owner_id, f.id)
      ))
    RETURNING CASE WHEN pages.id = sqlc.arg(item_id) THEN pages.revision ELSE 0 END AS moved_revision
)
SELECT coalesce(max(moved_revision), 0)::int FROM updated;

-- name: LockWorkspaceOrder :one
SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE;
