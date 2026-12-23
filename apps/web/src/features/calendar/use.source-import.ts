import { useEffect, useRef } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { usePermissions } from "@/features/auth/use.permissions";
import type { ApiClientError } from "@/lib/api-error";
import type { ImportEnqueuedDTO, SourceImportPreviewDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { CALENDAR_KEY } from "./calendar.queries";
import * as sourceImportService from "./source-import.service";
import { sourceImportQueries } from "./source-import.queries";

function useCanManage(): boolean {
    return usePermissions().has(PERMISSIONS.calendar.manage);
}

// ── READ ──────────────────────────────────────────────────────────────────────
/** The columns and limits of step 1. It waits for `calendar:manage`. */
export function useSourceImportConfig() {
    const options = sourceImportQueries.config();
    return useQuery({ ...options, queryFn: useCanManage() ? options.queryFn : skipToken });
}

/**
 * The run status of steps 3 and 4. It stops at `completed` and `failed` and on 401, 403, and 429. The calendar keys are
 * invalidated once per `import_id` after a final state (FD05, C-AC90).
 */
export function useSourceImportStatus(importId: string | null | undefined) {
    const qc = useQueryClient();
    const canManage = useCanManage();
    const query = useQuery(sourceImportQueries.status(canManage ? importId : null));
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
/** Step 1: uploads the file and returns the preview. A preview stores a run but changes no data. */
export function useFormSourceImportPreview() {
    return useMutation<SourceImportPreviewDTO, ApiClientError, File>({
        mutationFn: (file) => sourceImportService.uploadPreview(file),
    });
}

// ── ACTION ────────────────────────────────────────────────────────────────────
/** "Jalankan Impor": the body is the `import_id` only. 409 `SYNC_RUNNING` and 422 `IMPORT_HAS_ERRORS` reach the page. */
export function useActionSourceImportExecute() {
    return useMutation<ImportEnqueuedDTO, ApiClientError, string>({
        mutationFn: (importId) => sourceImportService.execute(importId),
    });
}
