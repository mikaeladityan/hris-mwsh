import { useEffect, useRef } from "react";
import { skipToken, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue, useSetAtom } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
import { ApiClientError } from "@/lib/api-error";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import type {
    ImportEnqueuedDTO,
    LeaveAdjustmentImportPreviewDTO,
    QueryLeaveAdjustmentImportListDTO,
    QueryLeaveBalanceLedgerDTO,
    QueryLeaveBalanceListDTO,
    QueryLeaveLookupEmployeesDTO,
    QueryLeaveTypeListDTO,
    RequestLeaveAdjustmentDTO,
    RequestLeaveTypeCreateDTO,
    RequestLeaveTypeUpdateDTO,
    ResponseLeaveAdjustmentDTO,
    ResponseLeaveTypeDTO,
} from "@/lib/contract-types";
import { PERMOHONAN_KEY } from "@/features/permohonan/permohonan.queries";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";
import { LEAVE_KEY, leaveQueries } from "./leave.queries";
import * as leaveService from "./leave.service";

// The API answers 409 with this code when an idempotency key meets another body (`leave/api.md` → Error cases, S11).
const LEAVE_RELEASE_CODES = ["IDEMPOTENCY_CONFLICT"] as const;

// Resend codes (FS12): none. No code is proven to come only after the replay check, so a rejected resend stays uncertain.
const LEAVE_POST_REPLAY_CODES: readonly string[] = [];

// The `API RequirePerm` stays the authority. The hooks only avoid a call that would answer 403 (FS01). The own-row reads
// (`/me/...`) need no key: they wait for the signed-in account only.
function useLeaveAccess() {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const signedIn = Boolean(user);
    return {
        accountScope: user?.id ?? "",
        signedIn,
        canReadBalance: signedIn && has(PERMISSIONS.leave.balanceRead),
        canAdjust: signedIn && has(PERMISSIONS.leave.balanceAdjust),
        canManageTypes: signedIn && has(PERMISSIONS.masterData.manage),
    };
}

// ── READ: employee, own rows ──────────────────────────────────────────────────
export function useMyLeaveBalances() {
    const { accountScope, signedIn } = useLeaveAccess();
    const options = leaveQueries.myBalances(accountScope);
    return useQuery({ ...options, queryFn: signedIn ? options.queryFn : skipToken });
}

/** The own history: infinite scroll by keyset cursor, at most 100 rows loaded (`leave/ui.md`). */
export function useMyLeaveLedger() {
    const { accountScope, signedIn } = useLeaveAccess();
    const options = leaveQueries.myLedger(accountScope);
    return useInfiniteQuery({ ...options, queryFn: signedIn ? options.queryFn : skipToken });
}

// ── READ: HR balances (`leave:balance:read`) ──────────────────────────────────
export function useLeaveBalanceList(params: QueryLeaveBalanceListDTO) {
    const { accountScope, canReadBalance } = useLeaveAccess();
    const options = leaveQueries.balances(accountScope, params);
    return useQuery({ ...options, queryFn: canReadBalance ? options.queryFn : skipToken });
}

export function useLeaveBalanceDetail(employeeId: string | undefined) {
    const { accountScope, canReadBalance } = useLeaveAccess();
    const options = leaveQueries.balance(accountScope, employeeId ?? "");
    return useQuery({ ...options, queryFn: canReadBalance && employeeId ? options.queryFn : skipToken });
}

export function useLeaveBalanceLedger(employeeId: string | undefined, params: QueryLeaveBalanceLedgerDTO) {
    const { accountScope, canReadBalance } = useLeaveAccess();
    const options = leaveQueries.balanceLedger(accountScope, employeeId ?? "", params);
    return useQuery({ ...options, queryFn: canReadBalance && employeeId ? options.queryFn : skipToken });
}

export function useLeaveEmployeeLookup(params: QueryLeaveLookupEmployeesDTO) {
    const { accountScope, canReadBalance } = useLeaveAccess();
    const options = leaveQueries.employeeLookup(accountScope, params);
    return useQuery({ ...options, queryFn: canReadBalance ? options.queryFn : skipToken });
}

// ── READ: adjustment import (`leave:balance:adjust`) ──────────────────────────
export function useLeaveImportList(params: QueryLeaveAdjustmentImportListDTO) {
    const { accountScope, canAdjust } = useLeaveAccess();
    const options = leaveQueries.imports(accountScope, params);
    return useQuery({ ...options, queryFn: canAdjust ? options.queryFn : skipToken });
}

/**
 * Polls while the run is queued or active and stops at `completed`, `failed`, and on 401, 403, and 429. The leave root is
 * marked stale once per `import_id` after a final state: the job wrote the balances after the execute answered (FD05).
 */
export function useLeaveImportStatus(importId: string | null | undefined) {
    const qc = useQueryClient();
    const { accountScope, canAdjust } = useLeaveAccess();
    const options = leaveQueries.importStatus(accountScope, importId ?? "");
    const query = useQuery({ ...options, queryFn: canAdjust && importId ? options.queryFn : skipToken });
    const state = query.data?.state;
    const invalidated = useRef<string | null>(null);
    useEffect(() => {
        if (!importId || (state !== "completed" && state !== "failed") || invalidated.current === importId) return;
        invalidated.current = importId;
        void qc.invalidateQueries({ queryKey: [...LEAVE_KEY], type: "all" });
    }, [importId, state, qc]);
    return query;
}

// ── READ: leave types (`master-data:manage`) ──────────────────────────────────
export function useLeaveTypeList(params: QueryLeaveTypeListDTO) {
    const { accountScope, canManageTypes } = useLeaveAccess();
    const options = leaveQueries.types(accountScope, params);
    return useQuery({ ...options, queryFn: canManageTypes ? options.queryFn : skipToken });
}

export function useLeaveType(id: string | undefined) {
    const { accountScope, canManageTypes } = useLeaveAccess();
    const options = leaveQueries.type(accountScope, id ?? "");
    return useQuery({ ...options, queryFn: canManageTypes && id ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
/** The adjustment request without its key: the outcome layer adds one `idempotency_key` per attempt (FS10, FS12). */
export type LeaveAdjustmentCommand = Omit<RequestLeaveAdjustmentDTO, "idempotency_key">;
/** The attempt names its employee, so a late answer never settles the attempt of another employee. */
export type LeaveAdjustmentPayload = { employeeId: string; body: LeaveAdjustmentCommand };
type LeaveAdjustmentTarget = { kind: "leave-adjustment" };
export type LeaveAdjustmentSlot = SessionCommandSlot<LeaveAdjustmentPayload, LeaveAdjustmentTarget>;

/** The slot of the adjust side panel. Call it in the component that stays mounted while the panel closes (FS12). */
export const useLeaveAdjustmentSlot = (): LeaveAdjustmentSlot =>
    useCommandAttemptSlot<LeaveAdjustmentPayload, SessionCommandIdentity, LeaveAdjustmentTarget>();

/** One manual adjustment. The body holds `days`, never `units` (AC18). */
export function useFormLeaveAdjustment(slot: LeaveAdjustmentSlot) {
    return useSessionCommand<LeaveAdjustmentPayload, ResponseLeaveAdjustmentDTO, LeaveAdjustmentTarget>({
        slot,
        target: { kind: "leave-adjustment" },
        execute: (payload, idempotency_key) => leaveService.adjust(payload.employeeId, { ...payload.body, idempotency_key }),
        postReplayCodes: LEAVE_POST_REPLAY_CODES,
        releaseCodes: LEAVE_RELEASE_CODES,
        dependents: [LEAVE_KEY],
        successToast: () => ({ title: "Penyesuaian Saldo", message: "Penyesuaian saldo dicatat." }),
    });
}

/**
 * A change of a leave type also makes the request forms stale: both forms read the type choices through the `permohonan`
 * form options, and an open form must not offer a type that was just deactivated (FD05).
 */
const TYPE_DEPENDENTS = [LEAVE_KEY, PERMOHONAN_KEY] as const;

/** The type create request without its key (FS10, FS12). */
export type LeaveTypeCreateCommand = Omit<RequestLeaveTypeCreateDTO, "idempotency_key">;
type LeaveTypeCreateTarget = { kind: "leave-type-create" };
export type LeaveTypeCreateSlot = SessionCommandSlot<LeaveTypeCreateCommand, LeaveTypeCreateTarget>;

export const useLeaveTypeCreateSlot = (): LeaveTypeCreateSlot =>
    useCommandAttemptSlot<LeaveTypeCreateCommand, SessionCommandIdentity, LeaveTypeCreateTarget>();

export function useFormLeaveTypeCreate(slot: LeaveTypeCreateSlot) {
    return useSessionCommand<LeaveTypeCreateCommand, ResponseLeaveTypeDTO, LeaveTypeCreateTarget>({
        slot,
        target: { kind: "leave-type-create" },
        execute: (command, idempotency_key) => leaveService.createType({ ...command, idempotency_key }),
        postReplayCodes: LEAVE_POST_REPLAY_CODES,
        releaseCodes: LEAVE_RELEASE_CODES,
        dependents: TYPE_DEPENDENTS,
        successToast: () => ({ title: "Tambah Jenis Cuti", message: "Jenis cuti dibuat." }),
    });
}

/** The type update request without its key. The attempt names its type (FS12). */
export type LeaveTypeUpdateCommand = Omit<RequestLeaveTypeUpdateDTO, "idempotency_key">;
export type LeaveTypeUpdatePayload = { id: string; body: LeaveTypeUpdateCommand };
type LeaveTypeUpdateTarget = { kind: "leave-type-update"; id: string };
export type LeaveTypeUpdateSlot = SessionCommandSlot<LeaveTypeUpdatePayload, LeaveTypeUpdateTarget>;

export const useLeaveTypeUpdateSlot = (): LeaveTypeUpdateSlot =>
    useCommandAttemptSlot<LeaveTypeUpdatePayload, SessionCommandIdentity, LeaveTypeUpdateTarget>();

export function useFormLeaveTypeUpdate(slot: LeaveTypeUpdateSlot, id: string) {
    return useSessionCommand<LeaveTypeUpdatePayload, ResponseLeaveTypeDTO, LeaveTypeUpdateTarget>({
        slot,
        target: { kind: "leave-type-update", id },
        execute: (payload, idempotency_key) => leaveService.updateType(payload.id, { ...payload.body, idempotency_key }),
        postReplayCodes: LEAVE_POST_REPLAY_CODES,
        releaseCodes: LEAVE_RELEASE_CODES,
        dependents: TYPE_DEPENDENTS,
        successToast: () => ({ title: "Ubah Jenis Cuti", message: "Jenis cuti diperbarui." }),
    });
}

// ── ACTION ────────────────────────────────────────────────────────────────────
/**
 * The row action of a type: `activate` or `deactivate`. The attempt names its type and its direction (FS12). The `name` is for
 * the resend notice: the row can be gone after a filter change, and the notice still says which type it sends again (DS-M07).
 */
export type LeaveTypeToggleCommand = { id: string; active: boolean; name: string };
type LeaveTypeToggleTarget = { kind: "leave-type-toggle"; id: string };
export type LeaveTypeToggleSlot = SessionCommandSlot<LeaveTypeToggleCommand, LeaveTypeToggleTarget>;

export const useLeaveTypeToggleSlot = (): LeaveTypeToggleSlot =>
    useCommandAttemptSlot<LeaveTypeToggleCommand, SessionCommandIdentity, LeaveTypeToggleTarget>();

/** Activate or deactivate a type. A request in flight keeps its snapshot (BR12), so there is no block. */
export function useActionLeaveTypeToggle(slot: LeaveTypeToggleSlot, id: string) {
    return useSessionCommand<LeaveTypeToggleCommand, ResponseLeaveTypeDTO, LeaveTypeToggleTarget>({
        slot,
        target: { kind: "leave-type-toggle", id },
        // The list holds one slot for every row: a row owns only its own attempt (tofe-r1-s8-F1).
        ownsAttempt: (attempt) => attempt.target.id === id,
        execute: ({ id: typeId, active }, idempotency_key) =>
            active ? leaveService.activateType(typeId, { idempotency_key }) : leaveService.deactivateType(typeId, { idempotency_key }),
        postReplayCodes: LEAVE_POST_REPLAY_CODES,
        releaseCodes: LEAVE_RELEASE_CODES,
        dependents: TYPE_DEPENDENTS,
        successToast: (_response, command) =>
            command.active
                ? { title: "Aktifkan Jenis Cuti", message: "Jenis cuti diaktifkan." }
                : { title: "Nonaktifkan Jenis Cuti", message: "Jenis cuti dinonaktifkan." },
    });
}

/** Step 1 of the wizard: uploads the file with the one reason and returns the preview. A preview stores a run, no balance. */
export function useFormLeaveAdjustmentPreview() {
    return useMutation<LeaveAdjustmentImportPreviewDTO, ApiClientError, { file: File; reason: string }>({
        mutationFn: ({ file, reason }) => leaveService.uploadAdjustmentPreview(file, reason),
    });
}

/**
 * The state of a run the server took, or `null` when the error is a plain rejection or the status cannot be read. Every state
 * the status endpoint returns shows a taken run, `failed` included: a failed run may keep adjustments it already saved. A run
 * that was only previewed gives 404 (leave api.md → status), so it stays an error (tofe-r2-r2-s3-F1).
 */
async function takenRunState(importId: string, error: unknown): Promise<ImportEnqueuedDTO["state"] | null> {
    const unsure = classifyMutationOutcome(error) === "uncertain" || (error instanceof ApiClientError && error.status === 409);
    if (!unsure) return null;
    try {
        const { state } = await leaveService.importStatus(importId);
        return state;
    } catch {
        return null;
    }
}

/** "Jalankan Penyesuaian": the body is the `import_id` only, so the request has no idempotency key. A second execute answers 409. */
export function useActionLeaveImportExecute() {
    const setErr = useSetAtom(errorAtom);
    const qc = useQueryClient();
    return useMutation<ImportEnqueuedDTO, ApiClientError, string>({
        mutationFn: async (importId) => {
            try {
                return await leaveService.executeImport(importId);
            } catch (error) {
                // A lost answer or a second execute (409) can follow a run that the server already took. The run status
                // tells it: then the wizard opens the progress page instead of an error (AC23).
                const state = await takenRunState(importId, error);
                if (state === null) throw error;
                return { import_id: importId, state };
            }
        },
        onSuccess: () => void qc.invalidateQueries({ queryKey: LEAVE_KEY, type: "all" }),
        onError: (err) => setErr({ message: err.message || "Gagal menjalankan penyesuaian" }),
    });
}
