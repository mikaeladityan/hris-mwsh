import { useCallback, useMemo } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useSetAtom } from "jotai";
import { usePermissions } from "@/features/auth/use.permissions";
import { useDebouncedUrlInput } from "@/shared/hooks";
import { PERMISSIONS } from "@/shared/permissions";
import type { QueryCalendarDTO } from "@hris/shared/calendar/calendar.schema";
import type { QueryCalendarChangeDTO } from "@hris/shared/calendar/change.schema";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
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
    ResponseCalendarSourceCsvDTO,
    ResponseCalendarSourceRunDTO,
} from "@/lib/contract-types";
import { errorAtom, notificationAtom } from "@/shared/store";
import type { CalendarSourceTab, QueryCalendarSourceDTO } from "./calendar-source-search";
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

/** Page size of the worklist (`calendar/ui.md` → List loading mode). */
export const CHANGE_LIST_TAKE = 25;
const CHANGES_ROUTE_ID = "/(application)/calendar/changes/";
const CHANGES_ROUTE_PATH = "/calendar/changes/";

/**
 * URL state of `/calendar/changes` (FD04): the tab `scope` and the page. Without `scope`, the first tab is "Menunggu Saya" for
 * a holder of `calendar:approve`, else "Saya Ajukan" (ui.md → List state in the URL). A tab change resets `page`.
 */
export function useCalendarChangeTableState() {
    const navigate = useNavigate({ from: CHANGES_ROUTE_PATH });
    const search = useSearch({ from: CHANGES_ROUTE_ID });
    const canApprove = usePermissions().has(PERMISSIONS.calendar.approve);
    const patch = useCallback(
        (next: Partial<QueryCalendarChangeDTO>) =>
            navigate({ from: CHANGES_ROUTE_PATH, search: (prev: QueryCalendarChangeDTO) => ({ ...prev, ...next }) }),
        [navigate],
    );
    const scope = search.scope ?? (canApprove ? "waiting_me" : "mine");
    const queryParams = useMemo<QueryCalendarChangeListDTO>(
        () => ({ scope, page: search.page ?? 1, take: search.take ?? CHANGE_LIST_TAKE }),
        [scope, search.page, search.take],
    );
    return {
        scope,
        queryParams,
        page: queryParams.page ?? 1,
        take: queryParams.take ?? CHANGE_LIST_TAKE,
        canApprove,
        setScope: (next: NonNullable<QueryCalendarChangeDTO["scope"]>) => patch({ scope: next, page: 1 }),
        setPage: (page: number) => patch({ page }),
    };
}

const SOURCE_ROUTE_ID = "/(application)/calendar/source";
const SOURCE_ROUTE_PATH = "/calendar/source";

/** URL state of `/calendar/source` (FD04): the tab and the year of "Data Sumber". Defaults: `status`, the current year. */
export function useCalendarSourceTableState() {
    const navigate = useNavigate({ from: SOURCE_ROUTE_PATH });
    const search = useSearch({ from: SOURCE_ROUTE_ID });
    const patch = useCallback(
        (next: Partial<QueryCalendarSourceDTO>) =>
            navigate({ from: SOURCE_ROUTE_PATH, search: (prev: QueryCalendarSourceDTO) => ({ ...prev, ...next }) }),
        [navigate],
    );
    return {
        tab: search.tab ?? "status",
        year: search.year ?? new Date().getFullYear(),
        setTab: (tab: CalendarSourceTab) => patch({ tab }),
        setYear: (year: number) => patch({ year }),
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

/** The change request without its key: the outcome layer adds one `idempotency_key` per attempt (FS10, FS12). */
export type CalendarChangeCommand = Omit<RequestCalendarChangeCreateDTO, "idempotency_key">;
export type CalendarChangeSlot<TTarget> = SessionCommandSlot<CalendarChangeCommand, TTarget>;

/** The slot of the request form. Call it in the component that stays mounted while the form shows (FS12). */
export const useCalendarChangeSlot = <TTarget>(): CalendarChangeSlot<TTarget> =>
    useCommandAttemptSlot<CalendarChangeCommand, SessionCommandIdentity, TTarget>();

// The key met another body (api.md endpoint 9). No resend code: no 4xx of this route is proven to come after its replay check.
const CHANGE_RELEASE_CODES = ["IDEMPOTENCY_KEY_REUSED"] as const;

/**
 * Submit a change request with the shared session command: one `idempotency_key` per payload (FS10, FS12, C-AC30). The
 * page owns `slot`; a lost answer becomes `uncertain`, and `resend` ("Kirim Ulang") sends the same payload with the same
 * key (DS-M07). A saved request makes every calendar read stale.
 */
export function useFormCalendarChange<TTarget>(slot: CalendarChangeSlot<TTarget>, target: TTarget) {
    return useSessionCommand<CalendarChangeCommand, ResponseCalendarChangeDTO, TTarget>({
        slot,
        target,
        execute: (command, idempotency_key) => calendarService.submitChange({ ...command, idempotency_key }),
        postReplayCodes: [],
        releaseCodes: CHANGE_RELEASE_CODES,
        dependents: [CALENDAR_KEY],
        successToast: () => ({ title: "Ajukan Perubahan", message: "Permintaan perubahan kalender diajukan" }),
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

/**
 * "Unggah" of the CSV panel (endpoint 18, C-AC49). The panel shows 422 (line numbers), 413, and 409 itself; every other
 * error goes to the toast. A saved file makes every calendar read stale.
 */
export function useActionSourceCsv() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();
    const upload = useMutation<ResponseCalendarSourceCsvDTO, ApiClientError, string>({
        mutationFn: (csvText) => calendarService.uploadSourceCsv(csvText),
        onSuccess: (data) => {
            setNotif({ title: "Unggah CSV", message: `CSV diproses: ${data.requests_created} permintaan perubahan dibuat` });
            void qc.invalidateQueries({ queryKey: [...CALENDAR_KEY], type: "all" });
        },
        onError: (err) => {
            if (![409, 413, 422].includes(err.status)) setError({ message: err.message || "Gagal mengunggah CSV" });
        },
    });
    return { upload };
}
