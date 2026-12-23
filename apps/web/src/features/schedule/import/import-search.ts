import { z } from "zod";

/**
 * URL state of `/schedule/assignments/import`: `import_id` appears after the execute answers 202, so a reload returns to the
 * loader or the result. Without it the page is in step 1 or 2 (the preview is not stored on the page).
 */
export const QueryAssignmentImportSchema = z.object({
    import_id: z.uuid().optional(),
});
export type QueryAssignmentImportDTO = z.infer<typeof QueryAssignmentImportSchema>;
