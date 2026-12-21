import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useSetAtom } from "jotai";
import { errorAtom } from "@/shared/store";
import { ApiClientError } from "@/lib/api-error";
import { useDebouncedUrlInput } from "@/shared/hooks";
import { activityLogKeys, activityLogQueries } from "./activity-log.queries";
import * as activityLogService from "./activity-log.service";
import type { CleanEnqueueResult, CleanStatusResult } from "./activity-log.service";
import type {
    ActivityLogFilters,
    QueryActivityLogDTO,
    RequestActivityLogDTO,
} from "./activity-log.schema";
import { buildActivityLogQueryParams } from "./activity-log.utils";

const POLL_INTERVAL_MS = 2000;
const isTerminal = (status?: string): boolean =>
    status === "completed" || status === "failed";

const ROUTE_ID = "/(application)/activity-log/" as const;
const NAV_ROUTE = "/activity-log/" as const;

const toDateInput = (value?: Date): string | undefined =>
    value ? value.toISOString().slice(0, 10) : undefined;

export function useActivityLogTableState() {
    const navigate = useNavigate({ from: NAV_ROUTE });
    const search = useSearch({ from: ROUTE_ID });
    const patch = useCallback(
        (next: Partial<QueryActivityLogDTO>) =>
            navigate({ replace: true, search: (previous) => ({ ...previous, ...next }) }),
        [navigate],
    );

    const commitSearch = useCallback(
        (value: string) => {
            void patch({ search: value || undefined, page: 1 });
        },
        [patch],
    );
    const commitEmail = useCallback(
        (value: string) => {
            void patch({ email: value || undefined, page: 1 });
        },
        [patch],
    );
    const { value: searchInput, setValue: setSearchInput } = useDebouncedUrlInput(search.search ?? "", commitSearch);
    const { value: emailInput, setValue: setEmailInput } = useDebouncedUrlInput(search.email ?? "", commitEmail);

    const filters = useMemo<ActivityLogFilters>(
        () => ({
            search: searchInput || undefined,
            email: emailInput || undefined,
            activity: search.activity,
            date_from: toDateInput(search.date_from),
            date_to: toDateInput(search.date_to),
        }),
        [emailInput, search.activity, search.date_from, search.date_to, searchInput],
    );

    const setFilters = useCallback(
        (next: ActivityLogFilters) => {
            setSearchInput(next.search ?? "");
            setEmailInput(next.email ?? "");
            patch({
                activity: next.activity,
                date_from: next.date_from ? new Date(`${next.date_from}T00:00:00+07:00`) : undefined,
                date_to: next.date_to ? new Date(`${next.date_to}T00:00:00+07:00`) : undefined,
                page: 1,
            });
        },
        [patch, setSearchInput, setEmailInput],
    );

    const setSearch = useCallback((value: string) => setSearchInput(value), [setSearchInput]);
    const setEmail = useCallback((value: string) => setEmailInput(value), [setEmailInput]);

    const queryParams = useMemo(
        () =>
            buildActivityLogQueryParams(
                {
                    ...filters,
                    search: search.search,
                    email: search.email,
                },
                search.page ?? 1,
                search.take ?? 20,
            ),
        [filters, search.email, search.page, search.search, search.take],
    );

    const resetFilters = useCallback(() => {
        setSearchInput("");
        setEmailInput("");
        patch({ search: undefined, email: undefined, activity: undefined, date_from: undefined, date_to: undefined, page: 1 });
    }, [patch, setSearchInput, setEmailInput]);

    return {
        filters,
        queryParams,
        setFilters,
        setSearch,
        setEmail,
        resetFilters,
        setPage: (page: number) => patch({ page }),
        setPageSize: (take: number) => patch({ take, page: 1 }),
    };
}

// ── READ ── (route loader: queryClient.query(activityLogQueries.list(params)))
export function useActivityLogs(params: QueryActivityLogDTO | null = {}) {
    return useQuery(activityLogQueries.list(params ?? {}, params !== null));
}

// ── ACTION ── enqueue clean → keep jobId for polling. 409 = a clean is already
// running (BE lock); surface a clear message instead of the generic error.
export function useActionCleanActivityLogs() {
    const setErr = useSetAtom(errorAtom);
    const [jobId, setJobId] = useState<string | null>(null);

    const mutation = useMutation<CleanEnqueueResult, ApiClientError, RequestActivityLogDTO>({
        mutationFn: (body) => activityLogService.clean(body),
        onSuccess: (res) => setJobId(res.jobId),
        onError: (err) => {
            if (err.status === 409) {
                setErr({ message: "Pembersihan log sedang berjalan di latar belakang." });
                return;
            }
            // Other errors are handled by form or globally
        },
    });

    return { ...mutation, jobId, resetJob: () => setJobId(null) };
}

// ── ACTION (poll status) ── refetch every 2s until terminal. `refetchInterval`
// only controls polling cadence (no side effects); the list invalidation runs
// once per job via the effect below.
export function useCleanStatus(jobId: string | null) {
    const qc = useQueryClient();
    const invalidatedFor = useRef<string | null>(null);

    const query = useQuery<CleanStatusResult>({
        queryKey: activityLogKeys.status(jobId ?? "__idle__"),
        queryFn: jobId ? () => activityLogService.getCleanStatus(jobId) : skipToken,
        refetchInterval: (q) => (isTerminal(q.state.data?.status) ? false : POLL_INTERVAL_MS),
    });

    const status = query.data?.status;
    useEffect(() => {
        if (!jobId || !isTerminal(status) || invalidatedFor.current === jobId) return;
        invalidatedFor.current = jobId;
        qc.invalidateQueries({ queryKey: activityLogKeys.all });
    }, [jobId, status, qc]);

    return query;
}
