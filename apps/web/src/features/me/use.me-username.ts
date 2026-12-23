import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type { RequestMeUsernameDTO, ResponseMeProfileDTO } from "@/lib/contract-types";
import { errorAtom, notificationAtom } from "@/shared/store";
import { ME_KEY } from "./me.queries";
import * as meService from "./me.service";

/**
 * Set the own username (BR59). A 409 (taken, too soon) and a 422 show on the field of the form, so this hook shows no
 * error toast for them; every other answer has no field, so the toast shows it (DS-M). The sign-in uses the new
 * username from the next sign-in on.
 */
export function useFormMeUsername() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const setUsername = useMutation<ResponseMeProfileDTO, ApiClientError, RequestMeUsernameDTO>({
        mutationFn: (body) => meService.setUsername(body),
        onSuccess: () => {
            setNotif({ title: "Ubah Username", message: "Username disimpan; masuk berikutnya memakai username baru" });
            qc.invalidateQueries({ queryKey: [ME_KEY] });
        },
        onError: (err) => {
            // A too-soon answer also refreshes the profile, so the next date on screen is the server's.
            if (err.status === 409) qc.invalidateQueries({ queryKey: [ME_KEY] });
            if (err.status !== 409 && err.status !== 422) setErr({ message: err.message });
        },
    });

    return { setUsername };
}
