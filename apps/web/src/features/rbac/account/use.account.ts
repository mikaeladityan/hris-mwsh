import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue, useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";
import { PERMISSIONS } from "@/shared/permissions";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import type { QueryRbacAccountDTO, RequestRbacAccountRoleDTO } from "@hris/shared/rbac/account/account.schema";
import { invalidateKeys, RBAC_KEYS, USER_LIST_KEY } from "../rbac-keys";
import { rbacAccountQueries } from "./account.queries";
import * as accountService from "./account.service";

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
