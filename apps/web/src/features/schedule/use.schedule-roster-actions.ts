import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type { RequestScheduleRosterCorrectionDTO, RequestScheduleRosterSubmitDTO, ResponseScheduleRosterStateDTO } from "@/lib/contract-types";
import { errorAtom, notificationAtom } from "@/shared/store";
import { SCHEDULE_KEY } from "./schedule.queries";
import * as scheduleService from "./schedule.service";

type RosterId = { id: string };

/**
 * The state actions of a roster (ui.md → Jadwal Mingguan): `Ajukan` with a reason for each fired WARN rule, `Kembalikan` with a
 * reason, `Setujui`, `Kunci Jadwal`, `Buat Revisi`, and `Ubah Satu Hari`. A refused call shows its message as a toast and the dialog
 * stays open. A success refreshes every schedule read.
 */
export function useActionScheduleRoster() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const done = (title: string, message: string) => () => {
        setNotif({ title, message });
        qc.invalidateQueries({ queryKey: SCHEDULE_KEY, type: "all" });
    };
    const onError = (err: ApiClientError) => setErr({ message: err.message });

    const submit = useMutation<ResponseScheduleRosterStateDTO, ApiClientError, RosterId & { body: RequestScheduleRosterSubmitDTO }>({
        mutationFn: ({ id, body }) => scheduleService.submitRoster(id, body),
        onSuccess: done("Ajukan", "Jadwal diajukan."),
        onError,
    });
    const giveBack = useMutation<ResponseScheduleRosterStateDTO, ApiClientError, RosterId & { reason: string }>({
        mutationFn: ({ id, reason }) => scheduleService.returnRoster(id, { reason }),
        onSuccess: done("Kembalikan", "Jadwal dikembalikan."),
        onError,
    });
    const approve = useMutation<ResponseScheduleRosterStateDTO, ApiClientError, RosterId>({
        mutationFn: ({ id }) => scheduleService.approveRoster(id),
        onSuccess: done("Setujui", "Jadwal disetujui."),
        onError,
    });
    const lock = useMutation<ResponseScheduleRosterStateDTO, ApiClientError, RosterId>({
        mutationFn: ({ id }) => scheduleService.lockRoster(id),
        onSuccess: done("Kunci Jadwal", "Jadwal dikunci"),
        onError,
    });
    const revise = useMutation<ResponseScheduleRosterStateDTO, ApiClientError, RosterId & { key: string }>({
        mutationFn: ({ id, key }) => scheduleService.createRevision(id, { idempotency_key: key }),
        onSuccess: done("Buat Revisi", "Revisi dibuat."),
        onError,
    });
    const correct = useMutation<ResponseScheduleRosterStateDTO, ApiClientError, RosterId & { body: RequestScheduleRosterCorrectionDTO }>({
        mutationFn: ({ id, body }) => scheduleService.correctEntry(id, body),
        onSuccess: done("Ubah Satu Hari", "Hari diubah"),
        onError,
    });

    return { submit, giveBack, approve, lock, revise, correct };
}
