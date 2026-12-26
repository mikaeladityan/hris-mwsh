import { skipToken, useInfiniteQuery, useMutation, useQuery } from "@tanstack/react-query";
import { useAtomValue } from "jotai";
import { useRef } from "react";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
import type { ApiClientError } from "@/lib/api-error";
import type {
    PermohonanStatusDTO,
    QueryPermohonanFormOptionsDTO,
    QueryPermohonanInboxListDTO,
    QueryPermohonanListDTO,
    QueryPermohonanLookupEmployeesDTO,
    QueryPermohonanMeFormOptionsDTO,
    RequestPermohonanCancelDTO,
    RequestPermohonanCancellationDTO,
    RequestPermohonanCreateDTO,
    RequestPermohonanCreateOnBehalfDTO,
    RequestPermohonanDecisionDTO,
    RequestPermohonanPreviewDTO,
    RequestPermohonanPreviewOnBehalfDTO,
    ResponsePermohonanInboxOvertimeOrderDTO,
    ResponsePermohonanRequestDTO,
} from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { LEAVE_KEY } from "@/features/leave/leave.queries";
import { OVERTIME_KEY } from "@/features/overtime/overtime.queries";
import { PERMOHONAN_KEY, permohonanQueries } from "./permohonan.queries";
import * as permohonanService from "./permohonan.service";

// The API answers 409 with this code when an idempotency key meets another body (`permohonan/api.md` → Error cases, S11).
const PERMOHONAN_RELEASE_CODES = ["IDEMPOTENCY_CONFLICT"] as const;

// Resend codes (FS12): none. No code is proven to come only after the replay check, so a rejected resend stays uncertain.
const PERMOHONAN_POST_REPLAY_CODES: readonly string[] = [];

// The `API RequirePerm` stays the authority. The hooks only avoid a call that would answer 403 (FS01). The own-row reads
// (`/me/...`) need no key: they wait for the signed-in account only. The queue opens for any of four keys; the tab `team`
// needs `permohonan:approve`.
function usePermohonanAccess() {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const signedIn = Boolean(user);
    return {
        accountScope: user?.id ?? "",
        signedIn,
        canOpenInbox:
            signedIn &&
            (has(PERMISSIONS.permohonan.approve) ||
                has(PERMISSIONS.permohonan.hrStepApprove) ||
                has(PERMISSIONS.overtime.orderApprove) ||
                has(PERMISSIONS.overtime.hrStepApprove)),
        canOpenTeamTab: signedIn && has(PERMISSIONS.permohonan.approve),
        canOpenOvertimeOrder: signedIn && (has(PERMISSIONS.overtime.orderApprove) || has(PERMISSIONS.overtime.hrStepApprove)),
        canRead: signedIn && has(PERMISSIONS.permohonan.read),
        canReadRequest:
            signedIn &&
            (has(PERMISSIONS.permohonan.read) || has(PERMISSIONS.permohonan.approve) || has(PERMISSIONS.permohonan.hrStepApprove)),
        canCreateOnBehalf: signedIn && has(PERMISSIONS.permohonan.createOnbehalf),
    };
}

// ── READ: employee, own rows ──────────────────────────────────────────────────
/**
 * The own form options. `work_date` sets the date of `time_zone`. A new date keeps the last answer while it loads
 * (`isPlaceholderData`), so the form does not flash; the caller must not use a placeholder zone to convert a time.
 */
export function useMyPermohonanFormOptions(params: QueryPermohonanMeFormOptionsDTO) {
    const { accountScope, signedIn } = usePermohonanAccess();
    const options = permohonanQueries.meFormOptions(accountScope, params);
    return useQuery({
        ...options,
        queryFn: signedIn ? options.queryFn : skipToken,
        // Keep the last answer only for the same account that is still signed in (S05): a new account never sees the old options.
        placeholderData: (previous, previousQuery) => (signedIn && accountOfKey(previousQuery?.queryKey) === accountScope ? previous : undefined),
    });
}

/** The account scope of a permohonan query key: the element after the feature root (`permohonan.queries.ts`). */
const accountOfKey = (queryKey: readonly unknown[] | undefined): unknown => queryKey?.[PERMOHONAN_KEY.length];


/** The server count and checks of the form. Waits while the body is null (the form is not valid yet). */
export function useMyPermohonanPreview(body: RequestPermohonanPreviewDTO | null) {
    const { accountScope, signedIn } = usePermohonanAccess();
    const options = permohonanQueries.mePreview(accountScope, body ?? { kind: "TIME_OFF" });
    return useQuery({ ...options, queryFn: signedIn && body ? options.queryFn : skipToken });
}

/** The own list: infinite scroll by page number, at most 100 rows loaded (`permohonan/ui.md`). */
export function useMyPermohonanRequests(params: { status?: PermohonanStatusDTO }) {
    const { accountScope, signedIn } = usePermohonanAccess();
    const options = permohonanQueries.meRequests(accountScope, params);
    return useInfiniteQuery({ ...options, queryFn: signedIn ? options.queryFn : skipToken });
}

export function useMyPermohonanRequest(id: string | undefined) {
    const { accountScope, signedIn } = usePermohonanAccess();
    const options = permohonanQueries.meRequest(accountScope, id ?? "");
    return useQuery({ ...options, queryFn: signedIn && id ? options.queryFn : skipToken });
}

// ── READ: approval queue ──────────────────────────────────────────────────────
/** Both tabs come from one call. A partial answer is data: the screen shows `Coba lagi` and no count (BR20). */
export function usePermohonanInbox(params: QueryPermohonanInboxListDTO) {
    const { accountScope, canOpenInbox, canOpenTeamTab } = usePermohonanAccess();
    const options = permohonanQueries.inbox(accountScope, params);
    const allowed = params.tab === "team" ? canOpenTeamTab : canOpenInbox;
    return useQuery({ ...options, queryFn: allowed ? options.queryFn : skipToken });
}

export function usePermohonanOvertimeOrder(id: string | undefined) {
    const { accountScope, canOpenOvertimeOrder } = usePermohonanAccess();
    const options = permohonanQueries.overtimeOrder(accountScope, id ?? "");
    return useQuery({ ...options, queryFn: canOpenOvertimeOrder && id ? options.queryFn : skipToken });
}

// ── READ: HR list and detail ──────────────────────────────────────────────────
export function usePermohonanList(params: QueryPermohonanListDTO) {
    const { accountScope, canRead } = usePermohonanAccess();
    const options = permohonanQueries.requests(accountScope, params);
    return useQuery({ ...options, queryFn: canRead ? options.queryFn : skipToken });
}

/** Readable for `permohonan:read`, and for an approver inside the read scope (`permohonan/api.md`). */
export function usePermohonanRequest(id: string | undefined) {
    const { accountScope, canReadRequest } = usePermohonanAccess();
    const options = permohonanQueries.request(accountScope, id ?? "");
    return useQuery({ ...options, queryFn: canReadRequest && id ? options.queryFn : skipToken });
}

/** The options of one employee. A new date of the same employee and account keeps the last answer; a new employee or account never does. */
export function usePermohonanFormOptions(params: QueryPermohonanFormOptionsDTO | undefined) {
    const { accountScope, canCreateOnBehalf } = usePermohonanAccess();
    const options = permohonanQueries.formOptions(accountScope, params ?? { employee_id: "" });
    return useQuery({
        ...options,
        queryFn: canCreateOnBehalf && params?.employee_id ? options.queryFn : skipToken,
        placeholderData: (previous, previousQuery) =>
            canCreateOnBehalf &&
            accountOfKey(previousQuery?.queryKey) === accountScope &&
            (previousQuery?.queryKey.at(-1) as QueryPermohonanFormOptionsDTO | undefined)?.employee_id === params?.employee_id
                ? previous
                : undefined,
    });
}

/** The server count and checks for the chosen employee. Waits while the body is null (no employee or an invalid form). */
export function usePermohonanPreviewOnBehalf(body: RequestPermohonanPreviewOnBehalfDTO | null) {
    const { accountScope, canCreateOnBehalf } = usePermohonanAccess();
    const options = permohonanQueries.previewOnBehalf(accountScope, body ?? { employee_id: "", kind: "TIME_OFF" });
    return useQuery({ ...options, queryFn: canCreateOnBehalf && body ? options.queryFn : skipToken });
}

export function usePermohonanEmployeeLookup(params: QueryPermohonanLookupEmployeesDTO) {
    const { accountScope, canCreateOnBehalf } = usePermohonanAccess();
    const options = permohonanQueries.employeeLookup(accountScope, params);
    return useQuery({ ...options, queryFn: canCreateOnBehalf ? options.queryFn : skipToken });
}

// ── ACTION: open an attachment ────────────────────────────────────────────────
/** The attachment to open and the window that the click opened before the URL arrived (`null` when a popup blocker stopped it). */
export type PermohonanAttachmentOpen = { attachmentId: string; popup: { location: { href: string }; close: () => void } | null };

/**
 * Open one attachment through its 60-second URL (BR13). The URL goes to the window inside the action and the mutation returns
 * nothing, so the signed URL never reaches the `MutationCache`. `me` is the own route. `approver` is the route of an approver
 * or HR step holder, which the server limits to its scope (AC37).
 */
export function useActionPermohonanAttachmentUrl(requestId: string, scope: "me" | "approver" = "me") {
    // The window of each click stays in a map, not in the variables: `MutationCache` keeps the variables, and the window holds the
    // signed URL after the assignment (tofe-r2-r2-s22-F1). The variables carry a call number, so two calls that overlap never swap
    // windows (tofe-r3-r3-s1-F1).
    const popups = useRef(new Map<number, PermohonanAttachmentOpen["popup"]>());
    const nextCall = useRef(0);
    const mutation = useMutation<void, ApiClientError, { attachmentId: string; call: number }>({
        mutationFn: async ({ attachmentId, call }) => {
            const popup = popups.current.get(call) ?? null;
            popups.current.delete(call);
            try {
                const { url } = await (scope === "approver"
                    ? permohonanService.attachmentUrl(requestId, attachmentId)
                    : permohonanService.meAttachmentUrl(requestId, attachmentId));
                if (popup) popup.location.href = url;
                else window.location.assign(url);
            } catch (error) {
                popup?.close();
                throw error;
            }
        },
    });
    const take = ({ attachmentId, popup }: PermohonanAttachmentOpen) => {
        const call = nextCall.current++;
        popups.current.set(call, popup);
        return { attachmentId, call };
    };
    return {
        ...mutation,
        mutate: (open: PermohonanAttachmentOpen) => mutation.mutate(take(open)),
        mutateAsync: (open: PermohonanAttachmentOpen) => mutation.mutateAsync(take(open)),
    };
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
/** The decision request without its key: the outcome layer adds one `idempotency_key` per attempt (FS10, FS12). */
export type PermohonanDecisionCommand = Omit<RequestPermohonanDecisionDTO, "idempotency_key">;
/** The attempt names its request, so a late answer never settles the attempt of another request. */
export type PermohonanDecisionPayload = { id: string; body: PermohonanDecisionCommand };

type PermohonanDecisionTarget = { kind: "permohonan-decision"; id: string };
export type PermohonanDecisionSlot = SessionCommandSlot<PermohonanDecisionPayload, PermohonanDecisionTarget>;

/** Call it in the component that stays mounted while the decision dialog closes (FS12). */
export const usePermohonanDecisionSlot = (): PermohonanDecisionSlot =>
    useCommandAttemptSlot<PermohonanDecisionPayload, SessionCommandIdentity, PermohonanDecisionTarget>();

/** Approve or reject the current step. `step_order` is the step the approver saw (409 `STALE_STEP` on a difference). */
export function useFormPermohonanDecision(slot: PermohonanDecisionSlot, id: string) {
    return useSessionCommand<PermohonanDecisionPayload, ResponsePermohonanRequestDTO, PermohonanDecisionTarget>({
        slot,
        target: { kind: "permohonan-decision", id },
        execute: (payload, idempotency_key) => permohonanService.decide(payload.id, { ...payload.body, idempotency_key }),
        postReplayCodes: PERMOHONAN_POST_REPLAY_CODES,
        releaseCodes: PERMOHONAN_RELEASE_CODES,
        dependents: [PERMOHONAN_KEY, LEAVE_KEY],
        successToast: (_response, payload) =>
            payload.body.decision === "APPROVE"
                ? { title: "Persetujuan", message: "Permohonan disetujui." }
                : { title: "Persetujuan", message: "Permohonan ditolak." },
    });
}

type PermohonanOvertimeDecisionTarget = { kind: "permohonan-overtime-decision"; id: string };
export type PermohonanOvertimeDecisionSlot = SessionCommandSlot<PermohonanDecisionPayload, PermohonanOvertimeDecisionTarget>;

export const usePermohonanOvertimeDecisionSlot = (): PermohonanOvertimeDecisionSlot =>
    useCommandAttemptSlot<PermohonanDecisionPayload, SessionCommandIdentity, PermohonanOvertimeDecisionTarget>();

/** Decide an overtime order item of the queue. The body is the body of a request decision. */
export function useFormPermohonanOvertimeDecision(slot: PermohonanOvertimeDecisionSlot, id: string) {
    return useSessionCommand<PermohonanDecisionPayload, ResponsePermohonanInboxOvertimeOrderDTO, PermohonanOvertimeDecisionTarget>({
        slot,
        target: { kind: "permohonan-overtime-decision", id },
        execute: (payload, idempotency_key) => permohonanService.decideOvertimeOrder(payload.id, { ...payload.body, idempotency_key }),
        postReplayCodes: PERMOHONAN_POST_REPLAY_CODES,
        releaseCodes: PERMOHONAN_RELEASE_CODES,
        dependents: [PERMOHONAN_KEY, OVERTIME_KEY],
        successToast: (_response, payload) =>
            payload.body.decision === "APPROVE"
                ? { title: "Persetujuan Lembur", message: "Perintah lembur disetujui." }
                : { title: "Persetujuan Lembur", message: "Perintah lembur ditolak." },
    });
}

/** Cancel an own `PENDING` request. The attempt names its request (FS12). */
export type PermohonanCancelPayload = { id: string };
type PermohonanCancelTarget = { kind: "permohonan-cancel"; id: string };
export type PermohonanCancelSlot = SessionCommandSlot<PermohonanCancelPayload, PermohonanCancelTarget>;

export const usePermohonanCancelSlot = (): PermohonanCancelSlot =>
    useCommandAttemptSlot<PermohonanCancelPayload, SessionCommandIdentity, PermohonanCancelTarget>();

/** A status change with no form fields (FD10, FF08): the button runs it, so the hook is an action. */
export function useActionPermohonanCancel(slot: PermohonanCancelSlot, id: string) {
    return useSessionCommand<PermohonanCancelPayload, ResponsePermohonanRequestDTO, PermohonanCancelTarget>({
        slot,
        target: { kind: "permohonan-cancel", id },
        execute: (payload, idempotency_key): Promise<ResponsePermohonanRequestDTO> =>
            permohonanService.meCancel(payload.id, { idempotency_key } satisfies RequestPermohonanCancelDTO),
        postReplayCodes: PERMOHONAN_POST_REPLAY_CODES,
        releaseCodes: PERMOHONAN_RELEASE_CODES,
        dependents: [PERMOHONAN_KEY, LEAVE_KEY],
        successToast: () => ({ title: "Batalkan Permohonan", message: "Permohonan dibatalkan." }),
    });
}

/** The cancellation request without its key. The attempt names its request (FS12). */
export type PermohonanCancellationCommand = Omit<RequestPermohonanCancellationDTO, "idempotency_key">;
export type PermohonanCancellationPayload = { id: string; body: PermohonanCancellationCommand };
type PermohonanCancellationTarget = { kind: "permohonan-cancellation"; id: string };
export type PermohonanCancellationSlot = SessionCommandSlot<PermohonanCancellationPayload, PermohonanCancellationTarget>;

export const usePermohonanCancellationSlot = (): PermohonanCancellationSlot =>
    useCommandAttemptSlot<PermohonanCancellationPayload, SessionCommandIdentity, PermohonanCancellationTarget>();

export function useFormPermohonanCancellation(slot: PermohonanCancellationSlot, id: string) {
    return useSessionCommand<PermohonanCancellationPayload, ResponsePermohonanRequestDTO, PermohonanCancellationTarget>({
        slot,
        target: { kind: "permohonan-cancellation", id },
        execute: (payload, idempotency_key) => permohonanService.meCancellation(payload.id, { ...payload.body, idempotency_key }),
        postReplayCodes: PERMOHONAN_POST_REPLAY_CODES,
        releaseCodes: PERMOHONAN_RELEASE_CODES,
        dependents: [PERMOHONAN_KEY, LEAVE_KEY],
        successToast: () => ({ title: "Pembatalan Permohonan", message: "Pengajuan pembatalan dikirim." }),
    });
}

/** The own create request without its key. With `files` it goes through the file route (multipart); without, as JSON. */
export type PermohonanCreateCommand = Omit<RequestPermohonanCreateDTO, "idempotency_key"> & { files?: readonly File[] };
type PermohonanCreateTarget = { kind: "permohonan-create" };
export type PermohonanCreateSlot = SessionCommandSlot<PermohonanCreateCommand, PermohonanCreateTarget>;

export const usePermohonanCreateSlot = (): PermohonanCreateSlot =>
    useCommandAttemptSlot<PermohonanCreateCommand, SessionCommandIdentity, PermohonanCreateTarget>();

export function useFormPermohonanCreate(slot: PermohonanCreateSlot) {
    return useSessionCommand<PermohonanCreateCommand, ResponsePermohonanRequestDTO, PermohonanCreateTarget>({
        slot,
        target: { kind: "permohonan-create" },
        execute: (command, idempotency_key) => {
            const { files, ...fields } = command;
            const body = { ...fields, idempotency_key } as RequestPermohonanCreateDTO;
            return files && files.length > 0 ? permohonanService.meCreateWithFiles(body, files) : permohonanService.meCreate(body);
        },
        postReplayCodes: PERMOHONAN_POST_REPLAY_CODES,
        releaseCodes: PERMOHONAN_RELEASE_CODES,
        dependents: [PERMOHONAN_KEY, LEAVE_KEY],
        successToast: () => ({ title: "Buat Permohonan", message: "Permohonan diajukan." }),
    });
}

/** The HR create request without its key. With `files` it goes through the HR file route (multipart); without, as JSON. */
export type PermohonanCreateOnBehalfCommand = Omit<RequestPermohonanCreateOnBehalfDTO, "idempotency_key"> & { files?: readonly File[] };
type PermohonanCreateOnBehalfTarget = { kind: "permohonan-create-onbehalf" };
export type PermohonanCreateOnBehalfSlot = SessionCommandSlot<PermohonanCreateOnBehalfCommand, PermohonanCreateOnBehalfTarget>;

export const usePermohonanCreateOnBehalfSlot = (): PermohonanCreateOnBehalfSlot =>
    useCommandAttemptSlot<PermohonanCreateOnBehalfCommand, SessionCommandIdentity, PermohonanCreateOnBehalfTarget>();

export function useFormPermohonanCreateOnBehalf(slot: PermohonanCreateOnBehalfSlot) {
    return useSessionCommand<PermohonanCreateOnBehalfCommand, ResponsePermohonanRequestDTO, PermohonanCreateOnBehalfTarget>({
        slot,
        target: { kind: "permohonan-create-onbehalf" },
        execute: (command, idempotency_key) => {
            const { files, ...fields } = command;
            const body = { ...fields, idempotency_key } as RequestPermohonanCreateOnBehalfDTO;
            return files && files.length > 0 ? permohonanService.createOnBehalfWithFiles(body, files) : permohonanService.createOnBehalf(body);
        },
        postReplayCodes: PERMOHONAN_POST_REPLAY_CODES,
        releaseCodes: PERMOHONAN_RELEASE_CODES,
        dependents: [PERMOHONAN_KEY, LEAVE_KEY],
        successToast: () => ({ title: "Buat untuk Karyawan", message: "Permohonan dibuat." }),
    });
}
