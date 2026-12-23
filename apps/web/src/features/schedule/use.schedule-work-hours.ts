import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";
import { SCHEDULE_KEY } from "./schedule.queries";
import { allCreated, type WorkHoursResult } from "./work-hours.result";
import * as workHoursService from "./work-hours.service";
import type { WorkHoursRequest } from "./work-hours.values";

/**
 * Save the groups of "Atur Jam Kerja" (AC123). A refused call is a value in the result: the page shows it per group and
 * target. The mutation errors only when the whole call fails (a lost answer): the same form key then makes the resend safe (AC124).
 */
export function useActionScheduleWorkHours() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const save = useMutation<WorkHoursResult, ApiClientError, WorkHoursRequest>({
        mutationFn: (request) => workHoursService.saveWorkHours(request),
        onSuccess: (result) => {
            if (allCreated(result)) setNotif({ title: "Atur Jam Kerja", message: "Jam kerja disimpan." });
            qc.invalidateQueries({ queryKey: SCHEDULE_KEY, type: "all" });
        },
        onError: (err) => setErr({ message: err.message }),
    });

    return { save };
}
