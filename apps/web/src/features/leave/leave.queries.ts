import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import { ApiClientError } from "@/lib/api-error";
import { importStatusPollInterval } from "@/lib/import-status-poll";
import type {
    QueryLeaveAdjustmentImportListDTO,
    QueryLeaveBalanceLedgerDTO,
    QueryLeaveBalanceListDTO,
    QueryLeaveLookupEmployeesDTO,
    QueryLeaveTypeListDTO,
} from "@/lib/contract-types";
import * as leaveService from "./leave.service";

export const LEAVE_KEY = ["leave"] as const;

/** `staleTime` of the backoffice paged lists and details (`leave/ui.md` → List mode). */
export const LEAVE_LIST_STALE_TIME = 30_000;

/** The employee history is infinite scroll with a keyset cursor and at most 100 rows loaded (user decision 2026-12-24, Q1). */
export const LEAVE_LEDGER_LIMIT = 25;
export const LEAVE_LEDGER_MAX_PAGES = 4;

// Balances and ledgers are personal data. Each key carries the signed-in account id, so a later session in the same tab
// never reads rows that an earlier account loaded (FS02). The root still invalidates all. The import status is never
// cached as fresh: it polls while the run is queued or active (FD10).
export const leaveQueries = {
    myBalances: (accountScope: string) =>
        queryOptions({
            queryKey: [...LEAVE_KEY, accountScope, "my-balances"] as const,
            queryFn: () => leaveService.myBalances(),
            staleTime: LEAVE_LIST_STALE_TIME,
        }),
    myLedger: (accountScope: string) =>
        infiniteQueryOptions({
            queryKey: [...LEAVE_KEY, accountScope, "my-ledger"] as const,
            initialPageParam: undefined as string | undefined,
            queryFn: ({ pageParam }) =>
                leaveService.myLedger(pageParam ? { cursor: pageParam, limit: LEAVE_LEDGER_LIMIT } : { limit: LEAVE_LEDGER_LIMIT }),
            // No page after the cap: `maxPages` would drop the first page when the fifth page arrives (leave ui.md → Q1).
            getNextPageParam: (last, pages) => (pages.length >= LEAVE_LEDGER_MAX_PAGES ? undefined : (last.next_cursor ?? undefined)),
            maxPages: LEAVE_LEDGER_MAX_PAGES,
            staleTime: LEAVE_LIST_STALE_TIME,
        }),
    balances: (accountScope: string, params: QueryLeaveBalanceListDTO) =>
        queryOptions({
            queryKey: [...LEAVE_KEY, accountScope, "balances", params] as const,
            queryFn: () => leaveService.listBalances(params),
            staleTime: LEAVE_LIST_STALE_TIME,
        }),
    balance: (accountScope: string, employeeId: string) =>
        queryOptions({
            queryKey: [...LEAVE_KEY, accountScope, "balance", employeeId] as const,
            queryFn: () => leaveService.balanceDetail(employeeId),
            staleTime: LEAVE_LIST_STALE_TIME,
        }),
    balanceLedger: (accountScope: string, employeeId: string, params: QueryLeaveBalanceLedgerDTO) =>
        queryOptions({
            queryKey: [...LEAVE_KEY, accountScope, "balance-ledger", employeeId, params] as const,
            queryFn: () => leaveService.balanceLedger(employeeId, params),
            staleTime: LEAVE_LIST_STALE_TIME,
        }),
    employeeLookup: (accountScope: string, params: QueryLeaveLookupEmployeesDTO) =>
        queryOptions({
            queryKey: [...LEAVE_KEY, accountScope, "employee-lookup", params] as const,
            queryFn: () => leaveService.lookupEmployees(params),
            staleTime: LEAVE_LIST_STALE_TIME,
        }),
    imports: (accountScope: string, params: QueryLeaveAdjustmentImportListDTO) =>
        queryOptions({
            queryKey: [...LEAVE_KEY, accountScope, "imports", params] as const,
            queryFn: () => leaveService.listImports(params),
            staleTime: LEAVE_LIST_STALE_TIME,
        }),
    importStatus: (accountScope: string, importId: string) =>
        queryOptions({
            queryKey: [...LEAVE_KEY, accountScope, "import-status", importId] as const,
            queryFn: () => leaveService.importStatus(importId),
            refetchInterval: (query) => importStatusPollInterval(query.state),
            staleTime: 0,
            // A 404 means an unknown, previewed, or foreign run: the page returns to step 1, so a retry only delays it.
            retry: (count, error) => !(error instanceof ApiClientError && error.status === 404) && count < 2,
        }),
    types: (accountScope: string, params: QueryLeaveTypeListDTO) =>
        queryOptions({
            queryKey: [...LEAVE_KEY, accountScope, "types", params] as const,
            queryFn: () => leaveService.listTypes(params),
            staleTime: LEAVE_LIST_STALE_TIME,
        }),
    type: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...LEAVE_KEY, accountScope, "type", id] as const,
            queryFn: () => leaveService.typeDetail(id),
            staleTime: LEAVE_LIST_STALE_TIME,
        }),
};
