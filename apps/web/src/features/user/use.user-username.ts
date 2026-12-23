import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { EMPLOYEE_KEY } from "@/features/employee/employee.queries";
import { USER_LIST_KEY } from "@/features/rbac/rbac-keys";
import type { ApiClientError } from "@/lib/api-error";
import type { RequestUserUsernameDTO } from "@/lib/contract-types";
import { errorAtom, notificationAtom } from "@/shared/store";
import { USER_DETAIL_KEY } from "./user.queries";
import * as userService from "./user.service";

/**
 * HR sets the username of a user (BR59). A 409 and a 422 map to the field of the dialog; every other answer (403, 404,
 * 5xx) has no field, so the error toast shows it (DS-M).
 */
export function useFormUserUsername(id: string) {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const setUsername = useMutation<{ success: true }, ApiClientError, RequestUserUsernameDTO>({
        mutationFn: (body) => userService.setUsername(id, body),
        onSuccess: () => {
            setNotif({ title: "Ubah Username", message: "Username disimpan" });
            qc.invalidateQueries({ queryKey: USER_LIST_KEY, type: "all" });
            qc.invalidateQueries({ queryKey: [USER_DETAIL_KEY, id], type: "all" });
            // The employee detail shows the username too (AC131).
            qc.invalidateQueries({ queryKey: EMPLOYEE_KEY, type: "all" });
        },
        onError: (err) => {
            if (err.status !== 409 && err.status !== 422) setErr({ message: err.message });
        },
    });

    return { setUsername };
}
