import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type {
    RequestScheduleBulkFillDTO,
    RequestScheduleRosterCopyPreviousDTO,
    RequestScheduleRosterCreateDTO,
    ResponseScheduleBulkFillDTO,
    ResponseScheduleRosterDTO,
} from "@/lib/contract-types";
import { errorAtom, notificationAtom } from "@/shared/store";
import { SCHEDULE_KEY } from "./schedule.queries";
import * as scheduleService from "./schedule.service";

/**
 * The server side of the three fill actions of the grid (ui.md → Isi Sekaligus, Isi dari Siklus, Salin dari Minggu Lain). A dry run saves
 * nothing and answers the preview. The real fill and the copy refresh every schedule read. A refused call shows its message as a toast
 * (a 409 `STALE_SCOPE` and a 422 `EMPLOYEE_NOT_ON_BOARD` read as the API message; the panel stays open).
 */
export function useActionScheduleRosterFill() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const onError = (err: ApiClientError) => setErr({ message: err.message });
    const refresh = () => qc.invalidateQueries({ queryKey: SCHEDULE_KEY, type: "all" });

    const preview = useMutation<ResponseScheduleBulkFillDTO, ApiClientError, RequestScheduleBulkFillDTO>({
        mutationFn: (body) => scheduleService.bulkFill(body),
        onError,
    });
    const fill = useMutation<ResponseScheduleBulkFillDTO, ApiClientError, RequestScheduleBulkFillDTO>({
        mutationFn: (body) => scheduleService.bulkFill(body),
        onSuccess: () => {
            setNotif({ title: "Isi Jadwal", message: "Jadwal diisi." });
            refresh();
        },
        onError,
    });
    const copy = useMutation<ResponseScheduleRosterDTO, ApiClientError, { id: string; body: RequestScheduleRosterCopyPreviousDTO }>({
        mutationFn: ({ id, body }) => scheduleService.copyPrevious(id, body),
        onSuccess: () => {
            setNotif({ title: "Salin dari Minggu Lain", message: "Jadwal disalin." });
            refresh();
        },
        onError,
    });

    // Before the first save the board has no roster: the copy creates the Konsep with the copied cells (BR54, BR56).
    const copyFirst = useMutation<ResponseScheduleRosterDTO, ApiClientError, RequestScheduleRosterCreateDTO>({
        mutationFn: (body) => scheduleService.createRoster(body),
        onSuccess: () => {
            setNotif({ title: "Salin dari Minggu Lain", message: "Jadwal disalin." });
            refresh();
        },
        onError,
    });

    return { preview, fill, copy, copyFirst };
}
