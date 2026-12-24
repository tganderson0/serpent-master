-- name: ListFolders :many
SELECT id, parent_id, name FROM folders WHERE owner_id = $1 ORDER BY lower(name), id;

-- name: CreateFolder :one
INSERT INTO folders (owner_id, parent_id, name)
VALUES ($1, $2, $3)
RETURNING id, parent_id, name;

-- name: ListPages :many
SELECT id, folder_id, title FROM pages WHERE owner_id = $1 ORDER BY lower(title), id;

-- name: CreatePage :one
INSERT INTO pages (owner_id, folder_id, title)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetPage :one
SELECT * FROM pages WHERE owner_id = $1 AND id = $2;

-- name: UpdatePage :one
UPDATE pages
SET title = sqlc.arg(title), folder_id = sqlc.narg(folder_id), markdown = sqlc.arg(markdown),
    revision = revision + 1
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND revision = sqlc.arg(revision)
RETURNING *;
