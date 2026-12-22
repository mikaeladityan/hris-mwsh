import { useCallback } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue, useSetAtom, useStore } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";
import { PERMISSIONS } from "@/shared/permissions";
import { actAsSessionAtom, currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { useCommandAttemptSlot, type CommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useCommandOutcome } from "@/hooks/use-command-outcome";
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
/** The identity of the write is the account and the act-as state of the BFF session. */
type CompanyAccessIdentity = string;
export type CompanyAccessSlot = CommandAttemptSlot<CompanyAccessCommand, CompanyAccessIdentity, CompanyAccessTarget>;

/** The slot of the company access dialog. Call it in the component that stays mounted while the dialog hides (FS12). */
export const useCompanyAccessSlot = (): CompanyAccessSlot =>
    useCommandAttemptSlot<CompanyAccessCommand, CompanyAccessIdentity, CompanyAccessTarget>();

const STALE_AFTER_SAVE_MESSAGE = "Tersimpan, tetapi data terbaru gagal dimuat. Muat ulang halaman.";

/**
 * Replace the company access list of one account with the shared outcome layer (FS12). It lives here, and not in
 * `settings`, because `rbac` does not import `settings` (FA03). The refresh after the commit never changes the outcome.
 */
export function useFormAccountCompanies(slot: CompanyAccessSlot, accountId: string) {
    const qc = useQueryClient();
    const store = useStore();
    const setNotif = useSetAtom(notificationAtom);

    const outcome = useCommandOutcome<CompanyAccessCommand, ResponseRbacAccountCompaniesDTO, CompanyAccessIdentity, CompanyAccessTarget>({
        slot,
        target: { accountId },
        ownsAttempt: (attempt) => attempt.target.accountId === accountId,
        execute: (command, idempotency_key) =>
            accountService.replaceCompanies(command.id, { company_ids: command.company_ids, idempotency_key }),
        readIdentity: () => `${store.get(currentUserAtom)?.id ?? ""}|${store.get(actAsSessionAtom) ? "act-as" : "own"}`,
        postReplayCodes: COMPANY_ACCESS_POST_REPLAY_CODES,
        releaseCodes: COMPANY_ACCESS_RELEASE_CODES,
        // The refresh below is the status of the save. Invalidation without a fetch marks every cached read stale.
        onCommit: () => void qc.invalidateQueries({ queryKey: RBAC_KEYS.account, type: "all", refetchType: "none" }),
        refreshQueryKeys: () => qc.getQueryCache().findAll({ queryKey: RBAC_KEYS.account, type: "active" }).map((query) => query.queryKey),
        onRefreshResult: (fresh) => {
            if (!fresh) setNotif({ title: "Data Belum Terbarui", message: STALE_AFTER_SAVE_MESSAGE });
        },
    });

    const toast = () => setNotif({ title: "Akses Perusahaan", message: "Akses perusahaan disimpan" });
    const submit = async (command: CompanyAccessCommand) => {
        const result = await outcome.submit(command);
        if (result.sent) toast();
        return result;
    };
    const resend = async () => {
        const result = await outcome.resend();
        if (result.sent) toast();
        return result;
    };

    // The caller has shown a rejection: let the slot go when the rejection is a confirmed failure.
    const settle = useCallback((): boolean => {
        const held = slot.get();
        return held !== null && outcome.acknowledge(held.key);
    }, [outcome.acknowledge, slot.get]);

    // "Periksa Data": read the data again, then tell whether it worked. It never changes the attempt.
    const periksaData = async (): Promise<void> => {
        const fresh = await outcome.checkData();
        setNotif({
            title: "Periksa Data",
            message: fresh ? "Data terbaru dimuat. Periksa hasilnya sebelum Kirim Ulang." : "Data terbaru gagal dimuat. Coba lagi.",
        });
    };

    return {
        ...outcome,
        submit,
        resend,
        settle,
        periksaData,
        /** The dialog is read-only and shows "Kirim Ulang". */
        uncertain: outcome.status === "uncertain" || outcome.resending,
        /** The attempt of another account holds the slot, so this dialog cannot send. */
        lockedByOther: slot.attempt !== null && outcome.attempt === null,
    };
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
