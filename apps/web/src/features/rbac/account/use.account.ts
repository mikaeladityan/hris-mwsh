import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue, useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";
import { PERMISSIONS } from "@/shared/permissions";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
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
// Resend codes (FS12): none. The PUT answers `NOT_FOUND` and `FORBIDDEN` for the account before its replay check, and
// `NOT_FOUND` and the generic `VALIDATION_ERROR` for the companies after it. The route guards answer the same codes,
// so no code proves that the replay check ran first and a rejected resend always keeps the outcome uncertain.
const COMPANY_ACCESS_POST_REPLAY_CODES: readonly string[] = [];

/** One company access save. The body holds no key (the outcome layer adds it). */
export interface CompanyAccessCommand {
    id: string;
    company_ids: RequestRbacAccountCompaniesDTO["company_ids"];
}
/** The account the attempt is for: the slot keeps one attempt, and a dialog of another account cannot send (FS12). */
type CompanyAccessTarget = { accountId: string };
export type CompanyAccessSlot = SessionCommandSlot<CompanyAccessCommand, CompanyAccessTarget>;

/** The slot of the company access dialog. Call it in the component that stays mounted while the dialog hides (FS12). */
export const useCompanyAccessSlot = (): CompanyAccessSlot =>
    useCommandAttemptSlot<CompanyAccessCommand, SessionCommandIdentity, CompanyAccessTarget>();

/**
 * Replace the company access list of one account with the shared session command (FS12). The request, the codes, and
 * the toast are here. `rbac` does not import `settings` (FA03), so the shared part lives in `@/hooks`.
 */
export function useFormAccountCompanies(slot: CompanyAccessSlot, accountId: string) {
    return useSessionCommand<CompanyAccessCommand, ResponseRbacAccountCompaniesDTO, CompanyAccessTarget>({
        slot,
        target: { accountId },
        ownsAttempt: (attempt) => attempt.target.accountId === accountId,
        execute: (command, idempotency_key) =>
            accountService.replaceCompanies(command.id, { company_ids: command.company_ids, idempotency_key }),
        postReplayCodes: COMPANY_ACCESS_POST_REPLAY_CODES,
        releaseCodes: COMPANY_ACCESS_RELEASE_CODES,
        dependents: [RBAC_KEYS.account],
        successToast: () => ({ title: "Akses Perusahaan", message: "Akses perusahaan disimpan" }),
    });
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
