import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import type {
    PermohonanStatusDTO,
    QueryPermohonanFormOptionsDTO,
    QueryPermohonanMeFormOptionsDTO,
    QueryPermohonanInboxListDTO,
    QueryPermohonanListDTO,
    QueryPermohonanLookupEmployeesDTO,
    RequestPermohonanPreviewDTO,
    RequestPermohonanPreviewOnBehalfDTO,
} from "@/lib/contract-types";
import { opaqueKey } from "@/lib/opaque-key";
import * as permohonanService from "./permohonan.service";

export const PERMOHONAN_KEY = ["permohonan"] as const;

/** `staleTime` of the queue (both tabs) and of the HR list (`permohonan/ui.md` → List mode). */
export const PERMOHONAN_INBOX_STALE_TIME = 15_000;
export const PERMOHONAN_LIST_STALE_TIME = 30_000;

/** The own list is infinite scroll by page number with at most 100 rows loaded (user decision 2026-12-24, Q1). */
export const PERMOHONAN_ME_TAKE = 25;
export const PERMOHONAN_ME_MAX_PAGES = 4;

/** The merge window of the queue: `page × take` above it answers 422 `PAGE_TOO_DEEP`; the screen then sends `cursor` (BR20). */
export const PERMOHONAN_INBOX_WINDOW = 1000;
export const isInsideInboxWindow = (page: number, take: number): boolean => page * take <= PERMOHONAN_INBOX_WINDOW;

// Every key carries the signed-in account id, so a later session in the same tab never reads rows that an earlier account
// loaded (FS02). The root still invalidates all. The queue holds a `cursor` in its params, so a cursor page never shares a
// key with a page number.
export const permohonanQueries = {
    meFormOptions: (accountScope: string, params: QueryPermohonanMeFormOptionsDTO) =>
        queryOptions({
            queryKey: [...PERMOHONAN_KEY, accountScope, "me-form-options", params] as const,
            queryFn: () => permohonanService.meFormOptions(params),
            staleTime: PERMOHONAN_LIST_STALE_TIME,
        }),
    // The preview is a POST that writes nothing. A 422 is a rule answer (`BACKDATE_LIMIT`), so it never retries and never stays stale.
    mePreview: (accountScope: string, body: RequestPermohonanPreviewDTO) =>
        queryOptions({
            // The body holds the kind and the dates of a request: only an opaque id of it goes into the key (FS11).
            queryKey: [...PERMOHONAN_KEY, accountScope, "me-preview", opaqueKey("preview", body)] as const,
            queryFn: () => permohonanService.mePreview(body),
            staleTime: 0,
            retry: false,
        }),
    meRequests: (accountScope: string, params: { status?: PermohonanStatusDTO }) =>
        infiniteQueryOptions({
            queryKey: [...PERMOHONAN_KEY, accountScope, "me-requests", params] as const,
            initialPageParam: 1,
            queryFn: ({ pageParam }) => permohonanService.meList({ ...params, page: pageParam, take: PERMOHONAN_ME_TAKE }),
            getNextPageParam: (last) => (last.page * last.take < last.total ? last.page + 1 : undefined),
            // `maxPages` drops the first page once the fifth loads: the first loaded page tells how to load the one before it.
            getPreviousPageParam: (first) => (first.page > 1 ? first.page - 1 : undefined),
            maxPages: PERMOHONAN_ME_MAX_PAGES,
            staleTime: PERMOHONAN_LIST_STALE_TIME,
        }),
    meRequest: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...PERMOHONAN_KEY, accountScope, "me-request", id] as const,
            queryFn: () => permohonanService.meDetail(id),
            staleTime: PERMOHONAN_LIST_STALE_TIME,
        }),
    inbox: (accountScope: string, params: QueryPermohonanInboxListDTO) =>
        queryOptions({
            queryKey: [...PERMOHONAN_KEY, accountScope, "inbox", params] as const,
            queryFn: () => permohonanService.inbox(params),
            staleTime: PERMOHONAN_INBOX_STALE_TIME,
        }),
    overtimeOrder: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...PERMOHONAN_KEY, accountScope, "overtime-order", id] as const,
            queryFn: () => permohonanService.overtimeOrderDetail(id),
            staleTime: PERMOHONAN_INBOX_STALE_TIME,
        }),
    requests: (accountScope: string, params: QueryPermohonanListDTO) =>
        queryOptions({
            queryKey: [...PERMOHONAN_KEY, accountScope, "requests", params] as const,
            queryFn: () => permohonanService.listRequests(params),
            staleTime: PERMOHONAN_LIST_STALE_TIME,
        }),
    request: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...PERMOHONAN_KEY, accountScope, "request", id] as const,
            queryFn: () => permohonanService.detail(id),
            staleTime: PERMOHONAN_LIST_STALE_TIME,
        }),
    formOptions: (accountScope: string, params: QueryPermohonanFormOptionsDTO) =>
        queryOptions({
            queryKey: [...PERMOHONAN_KEY, accountScope, "form-options", params] as const,
            queryFn: () => permohonanService.formOptions(params),
            staleTime: PERMOHONAN_LIST_STALE_TIME,
        }),
    // Same as the own preview: a POST that writes nothing, a 422 is a rule answer.
    previewOnBehalf: (accountScope: string, body: RequestPermohonanPreviewOnBehalfDTO) =>
        queryOptions({
            // The body ties an employee to a request: only an opaque id of it goes into the key (FS11).
            queryKey: [...PERMOHONAN_KEY, accountScope, "preview-onbehalf", opaqueKey("preview", body)] as const,
            queryFn: () => permohonanService.previewOnBehalf(body),
            staleTime: 0,
            retry: false,
        }),
    employeeLookup: (accountScope: string, params: QueryPermohonanLookupEmployeesDTO) =>
        queryOptions({
            // The search text can be a name: only an opaque id of the params goes into the key (FS11).
            queryKey: [...PERMOHONAN_KEY, accountScope, "employee-lookup", opaqueKey("lookup", params)] as const,
            queryFn: () => permohonanService.lookupEmployees(params),
            staleTime: PERMOHONAN_LIST_STALE_TIME,
        }),
};
