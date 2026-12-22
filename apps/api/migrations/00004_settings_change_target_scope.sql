-- +goose Up
-- A pending change keeps the scope rules of its target (BR22, BR24). 00003 checks that the scope
-- columns match "scope_level" only. This check ties "scope_level" to "target_type":
--   template  -> global only (a template has no scope);
--   workflow  -> global (all companies) or company (one company);
--   parameter -> every level the parameter rules allow (checked in the service).
-- The check is validated against existing rows: a row that breaks it fails the migration.
ALTER TABLE "settings_changes"
    ADD CONSTRAINT "settings_changes_target_scope_check" CHECK (
        "target_type" = 'parameter'
        OR ("target_type" = 'workflow' AND "scope_level" IN ('global', 'company'))
        OR ("target_type" = 'template' AND "scope_level" = 'global')
    );

-- +goose Down
ALTER TABLE "settings_changes" DROP CONSTRAINT "settings_changes_target_scope_check";
