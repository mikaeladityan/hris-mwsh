import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
import type { ApiClientError } from "@/lib/api-error";
import type {
    RequestEmployeeCreateDTO,
    RequestEmployeeStatusChangeDTO,
    RequestEmployeeUpdateDTO,
    ResponseEmployeeDTO,
    ResponseOkDTO,
} from "@/lib/contract-types";
import { USER_LIST_KEY } from "@/features/rbac/rbac-keys";
import { hasFieldIssues } from "@/lib/utils/error";
import { errorAtom, notificationAtom } from "@/shared/store";
import { EMPLOYEE_KEY } from "./employee.queries";
import * as employeeService from "./employee.service";

// The API answers 409 with this code when an idempotency key meets another body (`employee/api.md` → Idempotency).
const EMPLOYEE_CREATE_RELEASE_CODES = ["IDEMPOTENCY_KEY_REUSED"] as const;

// Resend codes (FS12): none. The Go create route is not in this branch, so no code is proven to come only after its
// replay check (the generic `VALIDATION_ERROR` and `NOT_FOUND` also come from the route guards). A rejected resend
// stays uncertain. Revisit when the `be` track merges.
const EMPLOYEE_CREATE_POST_REPLAY_CODES: readonly string[] = [];

/** The create request without its key: the outcome layer adds one `idempotency_key` per attempt (FS10, FS12). */
export type EmployeeCreateCommand = Omit<RequestEmployeeCreateDTO, "idempotency_key">;
/** One create attempt per page: the target has no field, because the page never edits a second record. */
type EmployeeCreateTarget = { kind: "employee-create" };
export type EmployeeCreateSlot = SessionCommandSlot<EmployeeCreateCommand, EmployeeCreateTarget>;

/** The slot of the create page. Call it in the component that stays mounted while the form shows (FS12). */
export const useEmployeeCreateSlot = (): EmployeeCreateSlot =>
    useCommandAttemptSlot<EmployeeCreateCommand, SessionCommandIdentity, EmployeeCreateTarget>();

// ── WRITE ─────────────────────────────────────────────────────────────────────
/**
 * Create one employee with the shared session command (FS12). One key stays with the payload while the page is open;
 * a lost answer is resent with the same key and payload and the API replays the first result (E-AC43).
 */
export function useFormEmployeeCreate(slot: EmployeeCreateSlot) {
    return useSessionCommand<EmployeeCreateCommand, ResponseEmployeeDTO, EmployeeCreateTarget>({
        slot,
        target: { kind: "employee-create" },
        execute: (command, idempotency_key) => employeeService.create({ ...command, idempotency_key }),
        postReplayCodes: EMPLOYEE_CREATE_POST_REPLAY_CODES,
        releaseCodes: EMPLOYEE_CREATE_RELEASE_CODES,
        // The new account shows in the User list too.
        dependents: [EMPLOYEE_KEY, USER_LIST_KEY],
        successToast: () => ({ title: "Tambah Karyawan", message: "Karyawan dibuat. Akun login memakai kata sandi default; minta karyawan masuk dan menggantinya." }),
    });
}

/** Edit the personal data of one employee. */
export function useFormEmployee(id: string) {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const update = useMutation<ResponseEmployeeDTO, ApiClientError, RequestEmployeeUpdateDTO>({
        mutationFn: (body) => employeeService.update(id, body),
        onSuccess: () => {
            setNotif({ title: "Ubah Data Karyawan", message: "Data karyawan diperbarui" });
            qc.invalidateQueries({ queryKey: EMPLOYEE_KEY, type: "all" });
        },
        // An answer with validation issues shows on the fields of the panel; a toast too would say the same twice. An answer without them (a rule answer, EMPLOYEE_FINAL) has no field, so this toast shows it (DS-M).
        onError: (err) => {
            if (!hasFieldIssues(err)) setErr({ message: err.message });
        },
    });

    return { update };
}

// ── ACTION ────────────────────────────────────────────────────────────────────
/** Change the employment state. The API moves the account state in the same transaction (BR12). */
export function useActionEmployee(id: string) {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const changeStatus = useMutation<ResponseEmployeeDTO, ApiClientError, RequestEmployeeStatusChangeDTO>({
        mutationFn: (body) => employeeService.changeStatus(id, body),
        onSuccess: () => {
            setNotif({ title: "Ubah Status Karyawan", message: "Status karyawan diubah" });
            qc.invalidateQueries({ queryKey: EMPLOYEE_KEY, type: "all" });
            // The account of the employee changes state, so the User list is stale too.
            qc.invalidateQueries({ queryKey: USER_LIST_KEY, type: "all" });
        },
        // An answer with validation issues shows on the fields of the dialog; a toast too would say the same twice. An answer without them (an invalid transition) has no field, so this toast shows it (DS-M).
        onError: (err) => {
            if (!hasFieldIssues(err)) setErr({ message: err.message });
        },
    });

    return { changeStatus };
}

/**
 * Enable again the account that the password deadline disabled (BR39). No confirm dialog: the action is routine and
 * reversible (DS-M03). The detail and the User list reload, because the account state changes.
 */
export function useActionEmployeeAccount(id: string) {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const reactivate = useMutation<ResponseOkDTO, ApiClientError, void>({
        mutationFn: () => employeeService.reactivateAccount(id),
        onSuccess: () => {
            setNotif({ title: "Aktifkan Kembali Akun", message: "Akun diaktifkan kembali" });
            qc.invalidateQueries({ queryKey: EMPLOYEE_KEY, type: "all" });
            qc.invalidateQueries({ queryKey: USER_LIST_KEY, type: "all" });
        },
        // A 409 means the account is not locked by the deadline or the employee is not ACTIVE: the API message says which.
        onError: (err) => setErr({ message: err.message }),
    });

    return { reactivate };
}
