import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue, useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";
import { PERMISSIONS } from "@/shared/permissions";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { useCommandKey } from "@/hooks/use-command-key";
import type {
    QueryRbacAccountDTO,
    RequestRbacAccountCompaniesDTO,
    RequestRbacAccountRoleDTO,
    ResponseRbacAccountCompaniesDTO,
} from "@/lib/contract-types";
import { invalidateKeys, RBAC_KEYS, USER_LIST_KEY } from "../rbac-keys";
import { rbacAccountQueries } from "./account.queries";
import * as accountService from "./account.service";

// The API answers 409 with this code when an idempotency key meets another body (`api.md` → Writes and idempotency).
// Kept here so `rbac` does not import `settings` (FA03: acyclic features); `settings` imports the `rbac` keys.
const COMPANY_ACCESS_RELEASE_CODES = ["IDEMPOTENCY_KEY_REUSED"] as const;

const ASSIGN_DEPENDENTS = [RBAC_KEYS.account, RBAC_KEYS.division, RBAC_KEYS.role, USER_LIST_KEY] as const;

// ── READ ──────────────────────────────────────────────────────────────────────
/** Account list for one Role or a search. Never fetches without `system:account:assign`. */
export function useRbacAccounts(params: QueryRbacAccountDTO, enabled: boolean) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const allowed = enabled && !!user && has(PERMISSIONS.system.accountAssign);
    const options = rbacAccountQueries.list(user?.id ?? "", params);
    return useQuery({ ...options, queryFn: allowed ? options.queryFn : skipToken });
}

/** Company access of one account. Never fetches without an id or without `system:account:assign`. */
export function useAccountCompanies(id: string | undefined, enabled: boolean) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const allowed = enabled && !!id && !!user && has(PERMISSIONS.system.accountAssign);
    const options = rbacAccountQueries.companies(user?.id ?? "", id ?? "");
    return useQuery({ ...options, queryFn: allowed ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
/** Replace the company access list. `resetKey` renews the idempotency key when the dialog opens (FS10). */
export function useFormAccountCompanies() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const commandKey = useCommandKey(COMPANY_ACCESS_RELEASE_CODES);

    const replaceCompanies = useMutation<
        ResponseRbacAccountCompaniesDTO,
        ApiClientError,
        { id: string; company_ids: RequestRbacAccountCompaniesDTO["company_ids"] }
    >({
        mutationFn: (vars) =>
            commandKey.send(vars, (idempotency_key) =>
                accountService.replaceCompanies(vars.id, { company_ids: vars.company_ids, idempotency_key }),
            ),
        onSuccess: () => {
            setNotif({ title: "Akses Perusahaan", message: "Akses perusahaan akun disimpan." });
            invalidateKeys(qc, [RBAC_KEYS.account]);
        },
    });
    return { replaceCompanies, resetKey: commandKey.reset };
}

// ── ACTION ────────────────────────────────────────────────────────────────────
export function useActionRbacAccount() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();

    const assignRole = useMutation<void, ApiClientError, { id: string; body: RequestRbacAccountRoleDTO }>({
        mutationFn: ({ id, body }) => accountService.assignRole(id, body),
        onSuccess: () => {
            setNotif({ title: "Assign Akun", message: "Akun dipindahkan ke jabatan ini. Sesi akun itu dicabut." });
            invalidateKeys(qc, ASSIGN_DEPENDENTS);
        },
        // 403 (self, system Role, delegation) and 409 (hidden Division) arrive here as a toast.
        onError: (err) => setError({ message: err.message || "Gagal memindahkan akun" }),
    });

    return { assignRole };
}
