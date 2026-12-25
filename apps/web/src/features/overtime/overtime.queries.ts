import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import { apiErrorCode } from "@/lib/api-error";
import type {
    OvertimeOwnChipDTO,
    QueryOvertimeHolidayWorkListDTO,
    QueryOvertimeLookupEmployeesDTO,
    QueryOvertimeOrderListDTO,
    QueryOvertimeRealizationListDTO,
    RequestOvertimePreviewDTO,
} from "@/lib/contract-types";
import { opaqueKey } from "@/lib/opaque-key";
import * as overtimeService from "./overtime.service";

export const OVERTIME_KEY = ["overtime"] as const;

/** `staleTime` of the paged backoffice lists and details (`overtime/ui.md` → List mode). */
export const OVERTIME_LIST_STALE_TIME = 30_000;

/** The own list is infinite scroll with a keyset cursor and at most 100 rows loaded (user decision 2026-12-24, Q1). */
export const OVERTIME_ME_LIMIT = 25;
export const OVERTIME_ME_MAX_PAGES = 4;

/** A holiday work decision that answers one of these codes makes the screen reload the list row (`overtime/api.md`). */
const HOLIDAY_RELOAD_CODES: readonly string[] = ["STALE_PROPOSAL", "REALIZATION_PENDING"];
export const holidayRowNeedsReload = (error: unknown): boolean => HOLIDAY_RELOAD_CODES.includes(apiErrorCode(error) ?? "");

const orderListKeyParams = ({ search, ...rest }: QueryOvertimeOrderListDTO) => (search ? { ...rest, search: opaqueKey("search", search) } : rest);

// Orders are personal data. Each key carries the signed-in account id, so a later session in the same tab never reads
// rows that an earlier account loaded (FS02). The root still invalidates all.
export const overtimeQueries = {
    myOrders: (accountScope: string, params: { chip?: OvertimeOwnChipDTO }) =>
        infiniteQueryOptions({
            queryKey: [...OVERTIME_KEY, accountScope, "my-orders", params] as const,
            initialPageParam: undefined as string | undefined,
            queryFn: ({ pageParam }) =>
                overtimeService.myOrders(pageParam ? { ...params, cursor: pageParam, limit: OVERTIME_ME_LIMIT } : { ...params, limit: OVERTIME_ME_LIMIT }),
            // No page after the cap: `maxPages` would drop the first page when the next page arrives (overtime ui.md → Q1).
            getNextPageParam: (last, pages) => (pages.length >= OVERTIME_ME_MAX_PAGES ? undefined : (last.next_cursor ?? undefined)),
            maxPages: OVERTIME_ME_MAX_PAGES,
            staleTime: OVERTIME_LIST_STALE_TIME,
        }),
    myOrder: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...OVERTIME_KEY, accountScope, "my-order", id] as const,
            queryFn: () => overtimeService.myOrder(id),
            staleTime: OVERTIME_LIST_STALE_TIME,
        }),
    orders: (accountScope: string, params: QueryOvertimeOrderListDTO) =>
        queryOptions({
            // The search text can be a name: only an opaque id of it goes into the key (FS11).
            queryKey: [...OVERTIME_KEY, accountScope, "orders", orderListKeyParams(params)] as const,
            queryFn: () => overtimeService.listOrders(params),
            staleTime: OVERTIME_LIST_STALE_TIME,
        }),
    order: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...OVERTIME_KEY, accountScope, "order", id] as const,
            queryFn: () => overtimeService.orderDetail(id),
            staleTime: OVERTIME_LIST_STALE_TIME,
        }),
    employeeLookup: (accountScope: string, params: QueryOvertimeLookupEmployeesDTO) =>
        queryOptions({
            // The search text can be a name: only an opaque id of the params goes into the key (FS11).
            queryKey: [...OVERTIME_KEY, accountScope, "employee-lookup", params.work_date, opaqueKey("lookup", params)] as const,
            queryFn: () => overtimeService.lookupEmployees(params),
            staleTime: OVERTIME_LIST_STALE_TIME,
        }),
    // A POST that writes nothing. A 422 is a rule answer (cap, overlap), so it never retries and never reuses an old answer.
    orderPreview: (accountScope: string, body: RequestOvertimePreviewDTO) =>
        queryOptions({
            // The body ties an employee to a work window: only an opaque id of the body goes into the key (FS11).
            queryKey: [...OVERTIME_KEY, accountScope, "order-preview", opaqueKey("preview", body)] as const,
            queryFn: () => overtimeService.previewOrder(body),
            staleTime: 0,
            retry: false,
        }),
    realizations: (accountScope: string, params: QueryOvertimeRealizationListDTO) =>
        queryOptions({
            queryKey: [...OVERTIME_KEY, accountScope, "realizations", params] as const,
            queryFn: () => overtimeService.listRealizations(params),
            staleTime: OVERTIME_LIST_STALE_TIME,
        }),
    realization: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...OVERTIME_KEY, accountScope, "realization", id] as const,
            queryFn: () => overtimeService.realizationDetail(id),
            staleTime: OVERTIME_LIST_STALE_TIME,
        }),
    holidayWork: (accountScope: string, params: QueryOvertimeHolidayWorkListDTO) =>
        queryOptions({
            queryKey: [...OVERTIME_KEY, accountScope, "holiday-work", params] as const,
            queryFn: () => overtimeService.listHolidayWork(params),
            staleTime: OVERTIME_LIST_STALE_TIME,
        }),
};
