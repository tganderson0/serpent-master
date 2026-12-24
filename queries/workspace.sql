-- name: ListFolders :many
SELECT id, parent_id, name, archived FROM folders WHERE owner_id = $1 AND NOT workspace_folder_archived(owner_id, parent_id) ORDER BY lower(name), id;

-- name: CreateFolder :one
INSERT INTO folders (owner_id, parent_id, name)
SELECT sqlc.arg(owner_id)::uuid, sqlc.narg(parent_id)::uuid, sqlc.arg(name)::text
WHERE NOT workspace_folder_archived(sqlc.arg(owner_id), sqlc.narg(parent_id))
RETURNING id, parent_id, name, archived;

-- name: ListPages :many
SELECT id, folder_id, title, archived FROM pages WHERE owner_id = $1 AND NOT workspace_folder_archived(owner_id, folder_id) ORDER BY lower(title), id;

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
    revision = revision + 1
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
