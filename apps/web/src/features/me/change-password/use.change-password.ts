import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom, useStore } from "jotai";
import { markPasswordChanged } from "@/features/auth/auth.shell";
import type { ApiClientError } from "@/lib/api-error";
import type { RequestMePasswordDTO } from "@/lib/contract-types";
import { notificationAtom } from "@/shared/store";
import * as meService from "../me.service";
import { SESSIONS_KEY } from "../sessions/sessions.queries";

/**
 * Change the own password. On success the API has cleared `must_change_password`; the tab clears its copy of the flag
 * and the cached `/me` answer, so the shell guard does not send the user back (employee BR23). The caller shows the
 * server errors on the fields (FF06), so this hook sets no error toast.
 */
export function useFormChangePassword() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const store = useStore();

    const changePassword = useMutation<void, ApiClientError, RequestMePasswordDTO>({
        mutationFn: (body) => meService.changePassword(body),
        onSuccess: () => {
            markPasswordChanged(store, qc);
            // Every other session ended: the cached device list is stale (SP-BR10).
            qc.invalidateQueries({ queryKey: [SESSIONS_KEY], type: "all" });
            setNotif({ title: "Ganti Kata Sandi", message: "Kata sandi diganti" });
        },
    });

    return { changePassword };
}
