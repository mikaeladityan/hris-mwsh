import { z } from "zod";

/**
 * URL state of `/calendar/changes/import` (FD04, ui.md → URL state): `import_id` appears after the execute answers 202, so a
 * reload returns to step 3 or 4. Without it the page is in step 1 or 2.
 */
export const QueryEntryImportSchema = z.object({
    import_id: z.uuid().optional(),
});
export type QueryEntryImportDTO = z.infer<typeof QueryEntryImportSchema>;
