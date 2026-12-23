import { useEffect, useRef } from "react";
import { skipToken, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { EMPLOYEE_KEY } from "@/features/employee/employee.queries";
import { USER_LIST_KEY } from "@/features/rbac/rbac-keys";
import { PERMISSIONS } from "@/shared/permissions";
import type { QueryEmployeeImportBatchDTO, QueryEmployeeImportRowDTO } from "@hris/shared/employee/employee-import-query.schema";
import { EMPLOYEE_IMPORT_KEY, EMPLOYEE_IMPORT_POLL_STATUSES, employeeImportQueries } from "./import.queries";

/** Page size of the batch list and the rows (`employee/ui.md` → List mode, ADR 0026). */
export const EMPLOYEE_IMPORT_TAKE = 25;

const IMPORT_READ_KEYS = [PERMISSIONS.employee.import, PERMISSIONS.employee.importApprove] as const;

// ── READ ──────────────────────────────────────────────────────────────────────
// Every read waits for its permission key (L073). The API `RequirePerm` stays the authority.

/** The column list and the limits. Never fetches without `employee:import` (the API route needs it, BR26). */
export function useImportConfig() {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = employeeImportQueries.config(user?.id ?? "");
    return useQuery({ ...options, queryFn: user && has(PERMISSIONS.employee.import) ? options.queryFn : skipToken });
}

/** The batch list. Either import key opens it: the uploader and the approver read the batches in their company scope. */
export function useImportBatchList(params: QueryEmployeeImportBatchDTO) {
    const user = useAtomValue(currentUserAtom);
    const { hasAny } = usePermissions();
    const options = employeeImportQueries.list(user?.id ?? "", params);
    return useQuery({ ...options, queryFn: user && hasAny(IMPORT_READ_KEYS) ? options.queryFn : skipToken });
}

/**
 * One batch. It polls while a worker moves the batch (APPROVED, PUBLISHING; BR40). When a batch that this screen saw
 * running reaches a final state, the roots that the publish changed refresh once (FD05).
 */
export function useImportBatch(id: string | undefined) {
    const user = useAtomValue(currentUserAtom);
    const { hasAny } = usePermissions();
    const qc = useQueryClient();
    const options = employeeImportQueries.detail(user?.id ?? "", id ?? "");
    const query = useQuery({ ...options, queryFn: id && user && hasAny(IMPORT_READ_KEYS) ? options.queryFn : skipToken });

    const sawRunning = useRef(new Set<string>());
    const settled = useRef(new Set<string>());
    const status = query.data?.status;
    useEffect(() => {
        if (!id || !status) return;
        if ((EMPLOYEE_IMPORT_POLL_STATUSES as readonly string[]).includes(status)) {
            sawRunning.current.add(id);
            return;
        }
        if (!sawRunning.current.has(id) || settled.current.has(id)) return;
        if (status !== "PUBLISHED" && status !== "FAILED") return;
        settled.current.add(id);
        // The rows are purged at a final state, so the import caches change in both cases.
        void qc.invalidateQueries({ queryKey: EMPLOYEE_IMPORT_KEY, type: "all" });
        if (status === "PUBLISHED") {
            // The publish created employees and accounts.
            void qc.invalidateQueries({ queryKey: EMPLOYEE_KEY, type: "all" });
            void qc.invalidateQueries({ queryKey: USER_LIST_KEY, type: "all" });
        }
    }, [id, status, qc]);

    return query;
}

/** One page of rows (one status tab). `publishing` keeps the rows fresh while a worker moves the batch. */
export function useImportRows(id: string | undefined, params: QueryEmployeeImportRowDTO, publishing: boolean) {
    const user = useAtomValue(currentUserAtom);
    const { hasAny } = usePermissions();
    const options = employeeImportQueries.rows(user?.id ?? "", id ?? "", params, publishing);
    return useQuery({ ...options, queryFn: id && user && hasAny(IMPORT_READ_KEYS) ? options.queryFn : skipToken });
}
