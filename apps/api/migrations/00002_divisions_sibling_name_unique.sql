-- +goose Up
-- BR8 (docs/modules/rbac/README.md): a Division name is unique among the Divisions with the same
-- parent, case-insensitive. A hidden (soft-deleted) Division counts, so no "deleted_at" filter.
-- The root Divisions (no parent) are one sibling group: COALESCE maps a null parent to ''.
-- Existing duplicates are never changed. The check below fails the migration and names each group.
-- The index is not built CONCURRENTLY: goose runs this file in one transaction.

-- +goose StatementBegin
DO $$
DECLARE
    duplicate_groups TEXT;
BEGIN
    SELECT string_agg(
               format('parent %s: %s', COALESCE(parent_id, 'root'), names),
               '; ' ORDER BY COALESCE(parent_id, 'root'), key_name
           )
      INTO duplicate_groups
      FROM (
          SELECT parent_id,
                 lower(name) AS key_name,
                 string_agg(format('"%s" (%s)', name, id), ', ' ORDER BY name, id) AS names
            FROM "divisions"
           GROUP BY parent_id, lower(name)
          HAVING count(*) > 1
      ) AS duplicates;

    IF duplicate_groups IS NOT NULL THEN
        RAISE EXCEPTION 'Cannot add divisions_sibling_name_key. Duplicate Division names under the same parent: %', duplicate_groups;
    END IF;
END
$$;
-- +goose StatementEnd

CREATE UNIQUE INDEX "divisions_sibling_name_key" ON "divisions" (COALESCE("parent_id", ''), lower("name"));

-- +goose Down
DROP INDEX IF EXISTS "divisions_sibling_name_key";
