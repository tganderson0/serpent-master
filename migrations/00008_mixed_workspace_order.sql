-- +goose Up
-- Preserve the visible order when switching from separate folder and page ranks.
WITH ranks AS MATERIALIZED (
    SELECT id, is_folder, row_number() OVER (
        PARTITION BY owner_id, parent_id
        ORDER BY is_folder DESC, sort_order NULLS LAST, lower(label), id
    ) AS position
    FROM (
        SELECT id, owner_id, parent_id, true AS is_folder, sort_order, name AS label FROM folders
        UNION ALL
        SELECT id, owner_id, folder_id, false, sort_order, title FROM pages
    ) items
), updated_folders AS (
    UPDATE folders SET sort_order = ranks.position
    FROM ranks WHERE ranks.is_folder AND ranks.id = folders.id
)
UPDATE pages SET sort_order = ranks.position
FROM ranks WHERE NOT ranks.is_folder AND ranks.id = pages.id;

-- +goose Down
-- Shared ranks also preserve relative order when read separately by item type.
SELECT 1;
