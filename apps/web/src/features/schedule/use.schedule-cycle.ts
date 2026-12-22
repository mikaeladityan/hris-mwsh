import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type { RequestScheduleCycleCreateDTO, RequestScheduleCycleReplaceDTO, ResponseScheduleCycleDTO } from "@/lib/contract-types";
import { errorAtom, notificationAtom } from "@/shared/store";
import { SCHEDULE_KEY } from "./schedule.queries";
import * as scheduleService from "./schedule.service";

/**
 * Save a Siklus (BR52): create with a key, replace with the row version, or turn it on or off. A refused call shows its message as a
 * toast and the form keeps its values (409 `CYCLE_NAME_TAKEN` and 422 read as the message of the API).
 */
export function useActionScheduleCycle() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const done = (title: string, message: string) => () => {
        setNotif({ title, message });
        qc.invalidateQueries({ queryKey: SCHEDULE_KEY, type: "all" });
    };
    const onError = (err: ApiClientError) => setErr({ message: err.message });

    const create = useMutation<ResponseScheduleCycleDTO, ApiClientError, RequestScheduleCycleCreateDTO>({
        mutationFn: (body) => scheduleService.createCycle(body),
        onSuccess: done("Tambah Siklus", "Siklus dibuat."),
        onError,
    });
    const replace = useMutation<ResponseScheduleCycleDTO, ApiClientError, { id: string; body: RequestScheduleCycleReplaceDTO }>({
        mutationFn: ({ id, body }) => scheduleService.replaceCycle(id, body),
        onSuccess: done("Simpan Siklus", "Siklus disimpan."),
        onError,
    });
    const setActive = useMutation<ResponseScheduleCycleDTO, ApiClientError, { id: string; active: boolean }>({
        mutationFn: ({ id, active }) => scheduleService.updateCycle(id, { active }),
        onSuccess: (_cycle, { active }) => done(active ? "Aktifkan Siklus" : "Nonaktifkan Siklus", active ? "Siklus diaktifkan." : "Siklus dinonaktifkan.")(),
        onError,
    });

    return { create, replace, setActive };
}
