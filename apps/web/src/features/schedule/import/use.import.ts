import { useEffect, useRef } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import type { ApiClientError } from "@/lib/api-error";
import type { ImportEnqueuedDTO, ScheduleAssignmentImportPreviewDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { SCHEDULE_KEY } from "../schedule.queries";
import { assignmentImportQueries } from "./import.queries";
import * as importService from "./import.service";

// The import needs `schedule:manage` (Q-I3). `schedule:roster:manage` and `schedule:read` are not enough. The API
// `RequirePerm` stays the authority; the hooks only avoid a call that would answer 403.
function useImportAccess() {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    return { accountScope: user?.id ?? "", allowed: Boolean(user) && has(PERMISSIONS.schedule.manage) };
}

// ── READ ──────────────────────────────────────────────────────────────────────
/** The columns and limits of step 1. It waits for `schedule:manage`. */
export function useAssignmentImportConfig() {
    const { accountScope, allowed } = useImportAccess();
    const options = assignmentImportQueries.config(accountScope);
    return useQuery({ ...options, queryFn: allowed ? options.queryFn : skipToken });
}

/**
 * The run status of the loader and the result. It polls while the run is queued or active and stops at `completed` and
 * `failed` and on 401, 403, and 429. The schedule keys are invalidated once per `import_id` after a final state.
 */
export function useAssignmentImportStatus(importId: string | null | undefined) {
    const qc = useQueryClient();
    const { accountScope, allowed } = useImportAccess();
    const query = useQuery(assignmentImportQueries.status(accountScope, allowed ? importId : null));
    const state = query.data?.state;
    const invalidated = useRef<string | null>(null);
    useEffect(() => {
        if (!importId || (state !== "completed" && state !== "failed") || invalidated.current === importId) return;
        invalidated.current = importId;
        void qc.invalidateQueries({ queryKey: [...SCHEDULE_KEY], type: "all" });
    }, [importId, state, qc]);
    return query;
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
/** Step 1: uploads the file and returns the preview. A preview stores a run but changes no assignment. */
export function useFormAssignmentImportPreview() {
    return useMutation<ScheduleAssignmentImportPreviewDTO, ApiClientError, File>({
        mutationFn: (file) => importService.uploadPreview(file),
    });
}

// ── ACTION ────────────────────────────────────────────────────────────────────
/** "Mulai Impor": the body is the `import_id` only. A second execute of one run answers 409. */
export function useActionAssignmentImportExecute() {
    return useMutation<ImportEnqueuedDTO, ApiClientError, string>({
        mutationFn: (importId) => importService.execute(importId),
    });
}
