import { queryOptions } from "@tanstack/react-query";
import { ApiClientError } from "@/lib/api-error";
import { importStatusPollInterval } from "@/lib/import-status-poll";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";
import type { QueryEmployeeImportBatchDTO, QueryEmployeeImportRowDTO } from "@hris/shared/employee/employee-import-query.schema";
import * as importService from "./import.service";

/** Query root of the employee import (a sub-module of `employee` uses a dot prefix, FA06). */
export const EMPLOYEE_IMPORT_KEY = ["employee.import"] as const;

/** `staleTime` of the batch list and of the rows (`employee/ui.md` → List mode: paged, 25 per page). */
export const EMPLOYEE_IMPORT_LIST_STALE_TIME = 30_000;

/** The states in which a worker moves the batch: the detail polls only then (BR40). The other states wait for a person. */
export const EMPLOYEE_IMPORT_POLL_STATUSES = ["APPROVED", "PUBLISHING"] as const satisfies readonly ResponseEmployeeImportBatchDTO["status"][];

const isPolling = (status: ResponseEmployeeImportBatchDTO["status"]): boolean =>
    (EMPLOYEE_IMPORT_POLL_STATUSES as readonly string[]).includes(status);

// `importStatusPollInterval` reads a job `state` and stops at `completed` and `failed`, and on 401, 403, and 429.
// A batch has a `status`, so the adapter maps "a worker still moves it" to a running state and every other status to
// `completed`. A 404 also stops: a batch outside the scope never appears (FS08).
function detailPollInterval(state: { data?: ResponseEmployeeImportBatchDTO; error: unknown }): number | false {
    if (state.error instanceof ApiClientError && state.error.status === 404) return false;
    return importStatusPollInterval({
        data: state.data ? { state: isPolling(state.data.status) ? "running" : "completed" } : undefined,
        error: state.error,
    });
}

// Batches and rows hold personal data and are company-scoped: the key carries the signed-in account id, so a later
// session in the same tab never reads what an earlier account loaded (FS02). Invalidation by the root still works.
export const employeeImportQueries = {
    config: (accountScope: string) =>
        queryOptions({
            queryKey: [...EMPLOYEE_IMPORT_KEY, accountScope, "config"] as const,
            queryFn: () => importService.config(),
            staleTime: EMPLOYEE_IMPORT_LIST_STALE_TIME,
        }),
    list: (accountScope: string, params: QueryEmployeeImportBatchDTO) =>
        queryOptions({
            queryKey: [...EMPLOYEE_IMPORT_KEY, accountScope, "list", params] as const,
            queryFn: () => importService.listBatches(params),
            staleTime: EMPLOYEE_IMPORT_LIST_STALE_TIME,
        }),
    detail: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...EMPLOYEE_IMPORT_KEY, accountScope, "detail", id] as const,
            queryFn: () => importService.detail(id),
            // reason: another account approves or cancels the batch, and the worker moves it; a cached copy misleads.
            staleTime: 0,
            refetchInterval: (query) => detailPollInterval(query.state),
        }),
    // `publishing` changes only the freshness, never the key: the rows of a batch that a worker moves must not stay cached.
    rows: (accountScope: string, id: string, params: QueryEmployeeImportRowDTO, publishing: boolean) =>
        queryOptions({
            queryKey: [...EMPLOYEE_IMPORT_KEY, accountScope, "rows", id, params] as const,
            queryFn: () => importService.rows(id, params),
            staleTime: publishing ? 0 : EMPLOYEE_IMPORT_LIST_STALE_TIME,
        }),
};
