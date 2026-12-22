import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type { RequestScheduleEntriesSaveDTO, ResponseScheduleBoardDTO, ResponseScheduleEntriesSavedDTO } from "@/lib/contract-types";
import { errorAtom, notificationAtom } from "@/shared/store";
import { SCHEDULE_KEY } from "./schedule.queries";
import * as scheduleService from "./schedule.service";

/** What the board save needs: the board it came from, the entries, the keys of this attempt, and the scope of a filter (BR60). */
export interface ScheduleBoardSaveRequest {
    board: Pick<ResponseScheduleBoardDTO, "id" | "row_version" | "period_start"> & { location_id: string };
    entries: RequestScheduleEntriesSaveDTO["entries"];
    /** One key for the roster create and one for the entries save. They stay while the same attempt repeats. */
    keys: { create: string; save: string };
    scope?: { employee_ids: string[]; versions: { employee_id: string; version: string }[] };
}

export interface ScheduleBoardSaved extends ResponseScheduleEntriesSavedDTO {
    id: string;
}

/**
 * `Simpan Konsep`: the first save creates the Konsep (`POST /rosters`), then `PUT .../entries` (BR54). A refused call shows
 * its message as a toast; the page keeps the local cells. A 409 `STALE_SCOPE` also reaches the page as the mutation error.
 */
export function useActionScheduleBoardSave() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const save = useMutation<ScheduleBoardSaved, ApiClientError, ScheduleBoardSaveRequest>({
        mutationFn: async ({ board, entries, keys, scope }) => {
            let id = board.id;
            let rowVersion = board.row_version;
            if (id === null || rowVersion === null) {
                const created = await scheduleService.createRoster({ location_id: board.location_id, period_start: board.period_start, copy_previous: false, idempotency_key: keys.create });
                id = created.id;
                rowVersion = created.row_version;
            }
            const saved = await scheduleService.saveEntries(id, {
                idempotency_key: keys.save,
                row_version: rowVersion,
                entries,
                ...(scope ? { scope_employee_ids: scope.employee_ids, scope_versions: scope.versions } : {}),
            });
            return { ...saved, id };
        },
        onSuccess: () => {
            setNotif({ title: "Simpan Konsep", message: "Jadwal disimpan." });
            qc.invalidateQueries({ queryKey: SCHEDULE_KEY, type: "all" });
        },
        // 409 STALE_SCOPE shows as an Alert on the page, not as a toast.
        onError: (err) => {
            // ATTENDANCE_EXISTS shows as a page Alert with cell marks (BR34, AC69), also not as a toast.
            if (!/STALE_SCOPE|ATTENDANCE_EXISTS/.test(JSON.stringify(err.body ?? ""))) setErr({ message: err.message });
        },
    });

    return { save };
}
