import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type { RequestEmployeeAccountEmailDTO, ResponseEmployeeDTO } from "@/lib/contract-types";
import { USER_LIST_KEY } from "@/features/rbac/rbac-keys";
import { errorAtom, notificationAtom } from "@/shared/store";
import { EMPLOYEE_KEY } from "./employee.queries";
import * as employeeService from "./employee.service";

/**
 * Set the login email of a placeholder account (BR56). A 409 or a 422 maps to the field of the dialog, so this hook
 * shows no error toast; the dialog owns the message (DS-M).
 */
export function useFormEmployeeAccountEmail(id: string) {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const setEmail = useMutation<ResponseEmployeeDTO, ApiClientError, RequestEmployeeAccountEmailDTO>({
        mutationFn: (body) => employeeService.setAccountEmail(id, body),
        onSuccess: () => {
            setNotif({ title: "Isi Email", message: "Email akun disimpan; karyawan harus masuk ulang" });
            qc.invalidateQueries({ queryKey: EMPLOYEE_KEY, type: "all" });
            qc.invalidateQueries({ queryKey: USER_LIST_KEY, type: "all" });
        },
        // 409 and 422 show on the field; every other answer (403, 404, 5xx) has no field, so the toast shows it.
        onError: (err) => {
            if (err.status !== 409 && err.status !== 422) setErr({ message: err.message });
        },
    });

    return { setEmail };
}
