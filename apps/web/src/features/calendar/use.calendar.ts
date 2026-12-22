import { useCallback, useMemo } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useAtomValue, useSetAtom } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { useDebouncedUrlInput } from "@/shared/hooks";
import { PERMISSIONS } from "@/shared/permissions";
import type { QueryCalendarDTO } from "@hris/shared/calendar/calendar.schema";
import { useCommandOutcome } from "@/hooks/use-command-outcome";
import type { CommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import type { ApiClientError } from "@/lib/api-error";
import type {
    QueryCalendarChangeListDTO,
    QueryCalendarEntryDTO,
    QueryCalendarListDTO,
    RequestCalendarChangeCreateDTO,
    RequestCalendarChangeRejectDTO,
    RequestCalendarCreateDTO,
    RequestCalendarUpdateDTO,
    RequestLocationAssignmentCreateDTO,
    ResponseCalendarAssignmentDTO,
    ResponseCalendarChangeDTO,
    ResponseCalendarDTO,
    ResponseCalendarSourceRunDTO,
} from "@/lib/contract-types";
import { errorAtom, notificationAtom } from "@/shared/store";
import { CALENDAR_KEY, calendarQueries } from "./calendar.queries";
import * as calendarService from "./calendar.service";

// ── READ ──────────────────────────────────────────────────────────────────────
// Every read waits for `calendar:read` (L073). The API `RequirePerm` stays the authority.
function useCanRead(): boolean {
    return usePermissions().has(PERMISSIONS.calendar.read);
}

/** Page size of the calendar list (`calendar/ui.md` → List loading mode). */
export const CALENDAR_LIST_TAKE = 20;

export function useCalendarList(params: QueryCalendarListDTO) {
    const options = calendarQueries.list(params);
    const q = useQuery({ ...options, queryFn: useCanRead() ? options.queryFn : skipToken });
    return { items: q.data?.items ?? [], total: q.data?.total ?? 0, isLoading: q.isLoading, isFetching: q.isFetching, isError: q.isError, refetch: q.refetch };
}

export function useCalendarDetail(id: string) {
    const options = calendarQueries.detail(id);
    return useQuery({ ...options, queryFn: useCanRead() && id.length > 0 ? options.queryFn : skipToken });
}
export function useCalendarEntries(id: string, query: QueryCalendarEntryDTO) {
    const options = calendarQueries.entries(id, query);
    return useQuery({ ...options, queryFn: useCanRead() && id.length > 0 ? options.queryFn : skipToken });
}
export function useCalendarAssignments(id: string) {
    const options = calendarQueries.assignments(id);
    return useQuery({ ...options, queryFn: useCanRead() && id.length > 0 ? options.queryFn : skipToken });
}
export function useCalendarChangeList(params: QueryCalendarChangeListDTO) {
    const options = calendarQueries.changes(params);
    return useQuery({ ...options, queryFn: useCanRead() ? options.queryFn : skipToken });
}
export function useCalendarChange(id: string) {
    const options = calendarQueries.change(id);
    return useQuery({ ...options, queryFn: useCanRead() && id.length > 0 ? options.queryFn : skipToken });
}
export function useSourceStatus() {
    const options = calendarQueries.sourceStatus();
    return useQuery({ ...options, queryFn: useCanRead() ? options.queryFn : skipToken });
}
/** The run table; it polls while the newest run is QUEUED or RUNNING (C-AC51). */
export function useSourceRuns() {
    const options = calendarQueries.sourceRuns();
    return useQuery({ ...options, queryFn: useCanRead() ? options.queryFn : skipToken });
}
export function useSourceDays(year: number) {
    const options = calendarQueries.sourceDays(year);
    return useQuery({ ...options, queryFn: useCanRead() ? options.queryFn : skipToken });
}

// ── TableState — URL state of `/calendar` via TanStack Router (FD04) ──────────
// `useSearch` resolves `from` against the route ID (group included); `useNavigate` against the fullPath (group stripped).
const LIST_ROUTE_ID = "/(application)/calendar/";
const LIST_ROUTE_PATH = "/calendar/";

export function useCalendarTableState() {
    const navigate = useNavigate({ from: LIST_ROUTE_PATH });
    const search = useSearch({ from: LIST_ROUTE_ID });
    const patch = useCallback(
        (next: Partial<QueryCalendarDTO>) => navigate({ from: LIST_ROUTE_PATH, search: (prev: QueryCalendarDTO) => ({ ...prev, ...next }) }),
        [navigate],
    );
    const commitSearch = useCallback((value: string) => void patch({ search: value || undefined, page: 1 }), [patch]);
    const { value: searchInput, setValue: setSearchInput } = useDebouncedUrlInput(search.search ?? "", commitSearch);

    const queryParams = useMemo<QueryCalendarDTO>(
        () => ({
            take: search.take ?? CALENDAR_LIST_TAKE,
            page: search.page ?? 1,
            search: search.search,
            company_id: search.company_id,
            active: search.active,
        }),
        [search],
    );

    return {
        search: searchInput,
        setSearch: setSearchInput,
        queryParams,
        page: queryParams.page ?? 1,
        take: queryParams.take ?? CALENDAR_LIST_TAKE,
        setPage: (page: number) => patch({ page }),
        setCompany: (company_id?: string) => patch({ company_id, page: 1 }),
        setActive: (active?: boolean) => patch({ active, page: 1 }),
    };
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
/** Create and update a calendar, and link a location. Field errors are mapped by the panel (`handleApiFormError`). */
export function useFormCalendar() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const refresh = () => void qc.invalidateQueries({ queryKey: [...CALENDAR_KEY], type: "all" });

    const create = useMutation<ResponseCalendarDTO, ApiClientError, RequestCalendarCreateDTO>({
        mutationFn: (body) => calendarService.create(body),
        onSuccess: () => {
            setNotif({ title: "Tambah Kalender", message: "Kalender berhasil ditambahkan" });
            refresh();
        },
    });
    const update = useMutation<ResponseCalendarDTO, ApiClientError, { id: string; body: RequestCalendarUpdateDTO }>({
        mutationFn: ({ id, body }) => calendarService.update(id, body),
        onSuccess: (_data, { body }) => {
            const deactivated = body.active === false;
            setNotif({ title: deactivated ? "Nonaktifkan Kalender" : "Ubah Kalender", message: deactivated ? "Kalender dinonaktifkan" : "Kalender berhasil diperbarui" });
            refresh();
        },
    });
    const linkLocation = useMutation<ResponseCalendarAssignmentDTO, ApiClientError, RequestLocationAssignmentCreateDTO>({
        mutationFn: (body) => calendarService.linkLocation(body),
        onSuccess: () => {
            setNotif({ title: "Tautkan Lokasi", message: "Lokasi berhasil ditautkan" });
            refresh();
        },
    });
    return { create, update, linkLocation };
}

type ChangePayload = Omit<RequestCalendarChangeCreateDTO, "idempotency_key">;

/**
 * Submit a change request with one `idempotency_key` per payload (FS10, FS12, C-AC30). The page owns `slot`; a lost answer
 * becomes `uncertain`, and `resend` ("Kirim Ulang") sends the same payload with the same key (DS-M07).
 */
export function useFormCalendarChange<TTarget>(slot: CommandAttemptSlot<ChangePayload, string | null, TTarget>, target: TTarget) {
    const qc = useQueryClient();
    const identity = useAtomValue(currentUserAtom)?.id ?? null;
    return useCommandOutcome<ChangePayload, ResponseCalendarChangeDTO, string | null, TTarget>({
        execute: (payload, key) => calendarService.submitChange({ ...payload, idempotency_key: key }),
        readIdentity: () => identity,
        slot,
        target,
        refreshQueryKeys: [],
        onCommit: () => void qc.invalidateQueries({ queryKey: [...CALENDAR_KEY], type: "all" }),
    });
}

// ── ACTION ────────────────────────────────────────────────────────────────────
/**
 * Approve, reject, and cancel. The calendar root is invalidated after every answer, also a failed one: a 409
 * `CHANGE_EXPIRED` commits the expiry, so the screen must read the new state (C-AC14, C-AC68).
 */
export function useActionCalendarChange() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const refresh = () => void qc.invalidateQueries({ queryKey: [...CALENDAR_KEY], type: "all" });

    const approve = useMutation<ResponseCalendarChangeDTO, ApiClientError, string>({
        mutationFn: (id) => calendarService.approve(id),
        onSuccess: () => setNotif({ title: "Setujui Permintaan", message: "Permintaan disetujui" }),
        onSettled: refresh,
    });
    const reject = useMutation<ResponseCalendarChangeDTO, ApiClientError, { id: string; body: RequestCalendarChangeRejectDTO }>({
        mutationFn: ({ id, body }) => calendarService.reject(id, body),
        onSuccess: () => setNotif({ title: "Tolak Permintaan", message: "Permintaan ditolak" }),
        onSettled: refresh,
    });
    const cancel = useMutation<ResponseCalendarChangeDTO, ApiClientError, string>({
        mutationFn: (id) => calendarService.cancel(id),
        onSuccess: () => setNotif({ title: "Batalkan Permintaan", message: "Permintaan dibatalkan" }),
        onSettled: refresh,
    });
    return { approve, reject, cancel };
}

/** "Sinkronkan": starts one run. The run table then polls until the run ends (DS-M05, C-AC51). */
export function useActionSourceRun() {
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();
    const start = useMutation<ResponseCalendarSourceRunDTO, ApiClientError, void>({
        mutationFn: () => calendarService.startSourceRun(),
        // 409 SYNC_RUNNING and SYNC_DISABLED are shown as alerts by the page; the other errors go to the toast.
        onError: (err) => {
            if (err.status !== 409) setError({ message: err.message || "Gagal memulai sinkronisasi" });
        },
        onSettled: () => void qc.invalidateQueries({ queryKey: [...CALENDAR_KEY], type: "all" }),
    });
    return { start };
}
