import { useEffect, useRef } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { usePermissions } from "@/features/auth/use.permissions";
import { ApiClientError } from "@/lib/api-error";
import type { EntryImportPreviewDTO, ImportEnqueuedDTO } from "@/lib/contract-types";
import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";
import { PERMISSIONS } from "@/shared/permissions";
import { CALENDAR_KEY } from "./calendar.queries";
import { entryImportQueries } from "./entry-import.queries";
import * as entryImportService from "./entry-import.service";

/** The text of a failed upload or execute: the 429 gets the import text (the limiter answers in English). */
export const entryImportErrorMessage = (error: unknown): string | null => {
    if (!(error instanceof ApiClientError)) return null;
    return error.status === 429 ? IMPORT_RATE_LIMIT_MESSAGE : error.message;
};

function useCanManage(): boolean {
    return usePermissions().has(PERMISSIONS.calendar.manage);
}

// ── READ ──────────────────────────────────────────────────────────────────────
/** The columns and limits of step 1. It waits for `calendar:manage` (the API `RequirePerm` stays the authority). */
export function useEntryImportConfig() {
    const options = entryImportQueries.config();
    return useQuery({ ...options, queryFn: useCanManage() ? options.queryFn : skipToken });
}

/**
 * The run status of steps 3 and 4. It polls while the run is queued or active and stops at `completed` and `failed` and on
 * 401, 403, and 429. The list keys are invalidated once per `import_id` after a final state (FD05, C-AC86).
 */
export function useEntryImportStatus(importId: string | null | undefined) {
    const qc = useQueryClient();
    const canManage = useCanManage();
    const options = entryImportQueries.status(canManage ? importId : null);
    const query = useQuery(options);
    const state = query.data?.state;
    const invalidated = useRef<string | null>(null);
    useEffect(() => {
        if (!importId || (state !== "completed" && state !== "failed") || invalidated.current === importId) return;
        invalidated.current = importId;
        void qc.invalidateQueries({ queryKey: [...CALENDAR_KEY], type: "all" });
    }, [importId, state, qc]);
    return query;
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
export type EntryImportUpload = { file: File; reason: string };

/** Step 1: uploads the file with the `reason` and returns the preview. A preview stores a run but changes no calendar. */
export function useFormEntryImportPreview() {
    return useMutation<EntryImportPreviewDTO, ApiClientError, EntryImportUpload>({
        mutationFn: ({ file, reason }) => entryImportService.uploadPreview(file, reason),
    });
}

// ── ACTION ────────────────────────────────────────────────────────────────────
/** "Jalankan Impor": the body is the `import_id` only (BR48). A second execute of one run answers 409. */
export function useActionEntryImportExecute() {
    return useMutation<ImportEnqueuedDTO, ApiClientError, string>({
        mutationFn: (importId) => entryImportService.execute(importId),
    });
}
