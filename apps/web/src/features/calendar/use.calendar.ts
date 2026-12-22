import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue, useSetAtom } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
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
export function useCalendarList(params: QueryCalendarListDTO) {
    const q = useQuery(calendarQueries.list(params));
    return { items: q.data?.items ?? [], total: q.data?.total ?? 0, isLoading: q.isLoading, isFetching: q.isFetching, isError: q.isError, refetch: q.refetch };
}

export const useCalendarDetail = (id: string) => useQuery(calendarQueries.detail(id));
export const useCalendarEntries = (id: string, query: QueryCalendarEntryDTO) => useQuery(calendarQueries.entries(id, query));
export const useCalendarAssignments = (id: string) => useQuery(calendarQueries.assignments(id));
export const useCalendarChangeList = (params: QueryCalendarChangeListDTO) => useQuery(calendarQueries.changes(params));
export const useCalendarChange = (id: string) => useQuery(calendarQueries.change(id));
export const useSourceStatus = () => useQuery(calendarQueries.sourceStatus());
/** The run table; it polls while the newest run is QUEUED or RUNNING (C-AC51). */
export const useSourceRuns = () => useQuery(calendarQueries.sourceRuns());
export const useSourceDays = (year: number) => useQuery(calendarQueries.sourceDays(year));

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
