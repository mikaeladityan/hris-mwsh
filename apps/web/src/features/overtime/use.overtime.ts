import { skipToken, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useAtomValue } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { LEAVE_KEY } from "@/features/leave/leave.queries";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
import type {
    OvertimeHolidayWorkRowDTO,
    OvertimeOwnChipDTO,
    QueryOvertimeHolidayWorkListDTO,
    QueryOvertimeLookupEmployeesDTO,
    QueryOvertimeOrderListDTO,
    QueryOvertimeRealizationListDTO,
    RequestOvertimeAcceptDTO,
    RequestOvertimeDeclineDTO,
    RequestOvertimeHolidayDecisionDTO,
    RequestOvertimeOrderCancelDTO,
    RequestOvertimeOrderCreateDTO,
    RequestOvertimePreviewDTO,
    RequestOvertimeVerificationDTO,
    ResponseOvertimeMyOrderDTO,
    ResponseOvertimeOrderDTO,
    ResponseOvertimeRealizationDTO,
} from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { OVERTIME_KEY, overtimeQueries } from "./overtime.queries";
import * as overtimeService from "./overtime.service";

// The API answers 409 with this code when an idempotency key meets another body (`overtime/api.md` → Error cases, S11).
const OVERTIME_RELEASE_CODES = ["IDEMPOTENCY_CONFLICT"] as const;

// Resend codes (FS12): none. No code is proven to come only after the replay check, so a rejected resend stays uncertain.
const OVERTIME_POST_REPLAY_CODES: readonly string[] = [];

// The `API RequirePerm` stays the authority. The hooks only avoid a call that would answer 403 (FS01). The own-row reads
// (`/me/...`) need no key: they wait for the signed-in account only. A list route accepts several keys (`RequireAnyPerm`).
function useOvertimeAccess() {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const signedIn = Boolean(user);
    return {
        accountScope: user?.id ?? "",
        signedIn,
        canReadOrders:
            signedIn && (has(PERMISSIONS.overtime.orderCreate) || has(PERMISSIONS.overtime.orderApprove) || has(PERMISSIONS.overtime.read)),
        canCreateOrder: signedIn && has(PERMISSIONS.overtime.orderCreate),
        canReadRealizations: signedIn && (has(PERMISSIONS.overtime.verify) || has(PERMISSIONS.overtime.read)),
        canReadHolidayWork: signedIn && (has(PERMISSIONS.overtime.holidayWorkValidate) || has(PERMISSIONS.overtime.read)),
    };
}

// ── READ: employee, own rows ──────────────────────────────────────────────────
/** The own orders: infinite scroll by keyset cursor, at most 100 rows loaded (`overtime/ui.md`). */
export function useMyOvertimeOrders(params: { chip?: OvertimeOwnChipDTO }) {
    const { accountScope, signedIn } = useOvertimeAccess();
    const options = overtimeQueries.myOrders(accountScope, params);
    return useInfiniteQuery({ ...options, queryFn: signedIn ? options.queryFn : skipToken });
}

export function useMyOvertimeOrder(id: string | undefined) {
    const { accountScope, signedIn } = useOvertimeAccess();
    const options = overtimeQueries.myOrder(accountScope, id ?? "");
    return useQuery({ ...options, queryFn: signedIn && id ? options.queryFn : skipToken });
}

// ── READ: orders (`overtime:order:create`, `:approve`, or `overtime:read`) ────
export function useOvertimeOrderList(params: QueryOvertimeOrderListDTO) {
    const { accountScope, canReadOrders } = useOvertimeAccess();
    const options = overtimeQueries.orders(accountScope, params);
    return useQuery({ ...options, queryFn: canReadOrders ? options.queryFn : skipToken });
}

export function useOvertimeOrder(id: string | undefined) {
    const { accountScope, canReadOrders } = useOvertimeAccess();
    const options = overtimeQueries.order(accountScope, id ?? "");
    return useQuery({ ...options, queryFn: canReadOrders && id ? options.queryFn : skipToken });
}

/** The direct reports on `work_date`. It waits for a date: the list changes when the date changes. */
export function useOvertimeEmployeeLookup(params: QueryOvertimeLookupEmployeesDTO | undefined) {
    const { accountScope, canCreateOrder } = useOvertimeAccess();
    const options = overtimeQueries.employeeLookup(accountScope, params ?? { work_date: "" });
    return useQuery({ ...options, queryFn: canCreateOrder && params?.work_date ? options.queryFn : skipToken });
}

/** The server checks of the window (day type, caps). It waits while the body is null: no employee, or a window not ready. */
export function useOvertimeOrderPreview(body: RequestOvertimePreviewDTO | null) {
    const { accountScope, canCreateOrder } = useOvertimeAccess();
    const options = overtimeQueries.orderPreview(accountScope, body ?? { employee_id: "", window_start: "", window_end: "" });
    return useQuery({ ...options, queryFn: canCreateOrder && body ? options.queryFn : skipToken });
}

// ── READ: realizations (`overtime:verify` or `overtime:read`) ─────────────────
export function useOvertimeRealizationList(params: QueryOvertimeRealizationListDTO) {
    const { accountScope, canReadRealizations } = useOvertimeAccess();
    const options = overtimeQueries.realizations(accountScope, params);
    return useQuery({ ...options, queryFn: canReadRealizations ? options.queryFn : skipToken });
}

export function useOvertimeRealization(id: string | undefined) {
    const { accountScope, canReadRealizations } = useOvertimeAccess();
    const options = overtimeQueries.realization(accountScope, id ?? "");
    return useQuery({ ...options, queryFn: canReadRealizations && id ? options.queryFn : skipToken });
}

// ── READ: holiday work (`overtime:holiday-work:validate` or `overtime:read`) ──
/** Every row carries `proposal_revision` and `ready`: the decision dialog reads them from the row. */
export function useOvertimeHolidayWork(params: QueryOvertimeHolidayWorkListDTO) {
    const { accountScope, canReadHolidayWork } = useOvertimeAccess();
    const options = overtimeQueries.holidayWork(accountScope, params);
    return useQuery({ ...options, queryFn: canReadHolidayWork ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
/** The accept request without its key: the outcome layer adds one `idempotency_key` per attempt (FS10, FS12). */
export type OvertimeAcceptCommand = Omit<RequestOvertimeAcceptDTO, "idempotency_key">;
/** The attempt names its order, so a late answer never settles the attempt of another order. */
export type OvertimeAcceptPayload = { id: string; body: OvertimeAcceptCommand };
type OvertimeAcceptTarget = { kind: "overtime-accept"; id: string };
export type OvertimeAcceptSlot = SessionCommandSlot<OvertimeAcceptPayload, OvertimeAcceptTarget>;

/** Call it in the component that stays mounted while the dialog closes (FS12). */
export const useOvertimeAcceptSlot = (): OvertimeAcceptSlot =>
    useCommandAttemptSlot<OvertimeAcceptPayload, SessionCommandIdentity, OvertimeAcceptTarget>();

/** Accept an own `APPROVED` order before its window starts. `expected_version` is the `row_version` the page loaded. */
export function useFormOvertimeAccept(slot: OvertimeAcceptSlot, id: string) {
    return useSessionCommand<OvertimeAcceptPayload, ResponseOvertimeMyOrderDTO, OvertimeAcceptTarget>({
        slot,
        target: { kind: "overtime-accept", id },
        execute: (payload, idempotency_key) => overtimeService.acceptOrder(payload.id, { ...payload.body, idempotency_key }),
        postReplayCodes: OVERTIME_POST_REPLAY_CODES,
        releaseCodes: OVERTIME_RELEASE_CODES,
        dependents: [OVERTIME_KEY],
        successToast: () => ({ title: "Terima Perintah", message: "Perintah diterima." }),
    });
}

export type OvertimeDeclineCommand = Omit<RequestOvertimeDeclineDTO, "idempotency_key">;
export type OvertimeDeclinePayload = { id: string; body: OvertimeDeclineCommand };
type OvertimeDeclineTarget = { kind: "overtime-decline"; id: string };
export type OvertimeDeclineSlot = SessionCommandSlot<OvertimeDeclinePayload, OvertimeDeclineTarget>;

export const useOvertimeDeclineSlot = (): OvertimeDeclineSlot =>
    useCommandAttemptSlot<OvertimeDeclinePayload, SessionCommandIdentity, OvertimeDeclineTarget>();

export function useFormOvertimeDecline(slot: OvertimeDeclineSlot, id: string) {
    return useSessionCommand<OvertimeDeclinePayload, ResponseOvertimeMyOrderDTO, OvertimeDeclineTarget>({
        slot,
        target: { kind: "overtime-decline", id },
        execute: (payload, idempotency_key) => overtimeService.declineOrder(payload.id, { ...payload.body, idempotency_key }),
        postReplayCodes: OVERTIME_POST_REPLAY_CODES,
        releaseCodes: OVERTIME_RELEASE_CODES,
        dependents: [OVERTIME_KEY],
        successToast: () => ({ title: "Tolak Perintah", message: "Perintah ditolak." }),
    });
}

/** The create request without its key (FS10, FS12). The server derives the day type, the status, and the steps (AB8). */
export type OvertimeOrderCreateCommand = Omit<RequestOvertimeOrderCreateDTO, "idempotency_key">;
type OvertimeOrderCreateTarget = { kind: "overtime-order-create" };
export type OvertimeOrderCreateSlot = SessionCommandSlot<OvertimeOrderCreateCommand, OvertimeOrderCreateTarget>;

export const useOvertimeOrderCreateSlot = (): OvertimeOrderCreateSlot =>
    useCommandAttemptSlot<OvertimeOrderCreateCommand, SessionCommandIdentity, OvertimeOrderCreateTarget>();

export function useFormOvertimeOrderCreate(slot: OvertimeOrderCreateSlot) {
    return useSessionCommand<OvertimeOrderCreateCommand, ResponseOvertimeOrderDTO, OvertimeOrderCreateTarget>({
        slot,
        target: { kind: "overtime-order-create" },
        execute: (command, idempotency_key) => overtimeService.createOrder({ ...command, idempotency_key }),
        postReplayCodes: OVERTIME_POST_REPLAY_CODES,
        releaseCodes: OVERTIME_RELEASE_CODES,
        dependents: [OVERTIME_KEY],
        successToast: () => ({ title: "Buat Perintah", message: "Perintah lembur dibuat." }),
    });
}

// ── ACTION ────────────────────────────────────────────────────────────────────
export type OvertimeCancelCommand = Omit<RequestOvertimeOrderCancelDTO, "idempotency_key">;
export type OvertimeCancelPayload = { id: string; body: OvertimeCancelCommand };
type OvertimeCancelTarget = { kind: "overtime-order-cancel"; id: string };
export type OvertimeCancelSlot = SessionCommandSlot<OvertimeCancelPayload, OvertimeCancelTarget>;

export const useOvertimeCancelSlot = (): OvertimeCancelSlot =>
    useCommandAttemptSlot<OvertimeCancelPayload, SessionCommandIdentity, OvertimeCancelTarget>();

/** Cancel an order before its window starts. The creator only. */
export function useActionOvertimeCancel(slot: OvertimeCancelSlot, id: string) {
    return useSessionCommand<OvertimeCancelPayload, ResponseOvertimeOrderDTO, OvertimeCancelTarget>({
        slot,
        target: { kind: "overtime-order-cancel", id },
        execute: (payload, idempotency_key) => overtimeService.cancelOrder(payload.id, { ...payload.body, idempotency_key }),
        postReplayCodes: OVERTIME_POST_REPLAY_CODES,
        releaseCodes: OVERTIME_RELEASE_CODES,
        dependents: [OVERTIME_KEY],
        successToast: () => ({ title: "Batalkan Perintah", message: "Perintah lembur dibatalkan." }),
    });
}

export type OvertimeVerificationCommand = Omit<RequestOvertimeVerificationDTO, "idempotency_key">;
/** The attempt names its realization, so a late answer never settles the attempt of another one. */
export type OvertimeVerificationPayload = { id: string; body: OvertimeVerificationCommand };
type OvertimeVerificationTarget = { kind: "overtime-verification"; id: string };
export type OvertimeVerificationSlot = SessionCommandSlot<OvertimeVerificationPayload, OvertimeVerificationTarget>;

export const useOvertimeVerificationSlot = (): OvertimeVerificationSlot =>
    useCommandAttemptSlot<OvertimeVerificationPayload, SessionCommandIdentity, OvertimeVerificationTarget>();

/** One verification. `expected_revision` is the `revision_no` the page loaded (409 `STALE_VERSION` on a difference). */
export function useFormOvertimeVerification(slot: OvertimeVerificationSlot, id: string) {
    return useSessionCommand<OvertimeVerificationPayload, ResponseOvertimeRealizationDTO, OvertimeVerificationTarget>({
        slot,
        target: { kind: "overtime-verification", id },
        execute: (payload, idempotency_key) => overtimeService.verifyRealization(payload.id, { ...payload.body, idempotency_key }),
        postReplayCodes: OVERTIME_POST_REPLAY_CODES,
        releaseCodes: OVERTIME_RELEASE_CODES,
        dependents: [OVERTIME_KEY],
        successToast: () => ({ title: "Verifikasi Lembur", message: "Verifikasi disimpan." }),
    });
}

export type OvertimeHolidayDecisionCommand = Omit<RequestOvertimeHolidayDecisionDTO, "idempotency_key">;
export type OvertimeHolidayDecisionPayload = { id: string; body: OvertimeHolidayDecisionCommand };
type OvertimeHolidayDecisionTarget = { kind: "overtime-holiday-decision"; id: string };
export type OvertimeHolidayDecisionSlot = SessionCommandSlot<OvertimeHolidayDecisionPayload, OvertimeHolidayDecisionTarget>;

export const useOvertimeHolidayDecisionSlot = (): OvertimeHolidayDecisionSlot =>
    useCommandAttemptSlot<OvertimeHolidayDecisionPayload, SessionCommandIdentity, OvertimeHolidayDecisionTarget>();

/**
 * Approve or refuse one holiday work record. `expected_proposal_revision` is the `proposal_revision` of the list row.
 * On `holidayRowNeedsReload(error)` the screen reloads the list row (`STALE_PROPOSAL`, `REALIZATION_PENDING`).
 */
export function useFormOvertimeHolidayDecision(slot: OvertimeHolidayDecisionSlot, id: string) {
    return useSessionCommand<OvertimeHolidayDecisionPayload, OvertimeHolidayWorkRowDTO, OvertimeHolidayDecisionTarget>({
        slot,
        target: { kind: "overtime-holiday-decision", id },
        execute: (payload, idempotency_key) => overtimeService.decideHolidayWork(payload.id, { ...payload.body, idempotency_key }),
        postReplayCodes: OVERTIME_POST_REPLAY_CODES,
        releaseCodes: OVERTIME_RELEASE_CODES,
        // An approval can add a `COMP_CREDIT` to the leave balance of the employee (BR11): the leave balances and ledger reload too.
        dependents: [OVERTIME_KEY, LEAVE_KEY],
        successToast: (_response, payload) =>
            payload.body.decision === "APPROVE"
                ? { title: "Kerja Hari Libur", message: "Kerja hari libur disetujui." }
                : { title: "Kerja Hari Libur", message: "Kerja hari libur ditolak." },
    });
}
