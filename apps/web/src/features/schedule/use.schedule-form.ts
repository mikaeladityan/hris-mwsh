import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
import type { ApiClientError } from "@/lib/api-error";
import type {
    RequestScheduleAssignmentCreateDTO,
    RequestSchedulePatternCreateDTO,
    RequestScheduleVersionCreateDTO,
    RequestScheduleVersionUpdateDTO,
    ResponseScheduleAssignmentDTO,
    ResponseSchedulePatternDTO,
} from "@/lib/contract-types";
import { hasFieldIssues } from "@/lib/utils/error";
import { errorAtom, notificationAtom } from "@/shared/store";
import { SCHEDULE_KEY } from "./schedule.queries";
import * as scheduleService from "./schedule.service";

// The API answers 409 with this code when an idempotency key meets another body (`schedule/api.md` → Idempotency).
const SCHEDULE_RELEASE_CODES = ["IDEMPOTENCY_KEY_REUSED"] as const;

// Resend codes (FS12): none. No code is proven to come only after the replay check, so a rejected resend stays uncertain.
const SCHEDULE_POST_REPLAY_CODES: readonly string[] = [];

/** The create request without its key: the outcome layer adds one `idempotency_key` per attempt (FS10, FS12). */
export type SchedulePatternCreateCommand = Omit<RequestSchedulePatternCreateDTO, "idempotency_key">;
/** One create attempt per page: the page never edits a second record. */
type SchedulePatternCreateTarget = { kind: "schedule-pattern-create" };
export type SchedulePatternCreateSlot = SessionCommandSlot<SchedulePatternCreateCommand, SchedulePatternCreateTarget>;

/** The slot of the create page. Call it in the component that stays mounted while the form shows (FS12). */
export const useSchedulePatternCreateSlot = (): SchedulePatternCreateSlot =>
    useCommandAttemptSlot<SchedulePatternCreateCommand, SessionCommandIdentity, SchedulePatternCreateTarget>();

// ── WRITE ─────────────────────────────────────────────────────────────────────
/**
 * Create one work pattern with its first version in one command (AC1). One key stays with the payload while the page is
 * open; a lost answer is resent with the same key and payload and the API replays the first result.
 */
export function useFormSchedulePatternCreate(slot: SchedulePatternCreateSlot) {
    return useSessionCommand<SchedulePatternCreateCommand, ResponseSchedulePatternDTO, SchedulePatternCreateTarget>({
        slot,
        target: { kind: "schedule-pattern-create" },
        execute: (command, idempotency_key) => scheduleService.createPattern({ ...command, idempotency_key }),
        postReplayCodes: SCHEDULE_POST_REPLAY_CODES,
        releaseCodes: SCHEDULE_RELEASE_CODES,
        dependents: [SCHEDULE_KEY],
        successToast: () => ({ title: "Tambah Pola", message: "Pola kerja dibuat." }),
    });
}

/** The version create request without its key (FS10, FS12). */
export type ScheduleVersionCreateCommand = Omit<RequestScheduleVersionCreateDTO, "idempotency_key">;
/** The attempt names its pattern, so a late answer never settles the attempt of another pattern. */
export type ScheduleVersionCreatePayload = { id: string; body: ScheduleVersionCreateCommand };
type ScheduleVersionCreateTarget = { kind: "schedule-version-create"; id: string };
export type ScheduleVersionCreateSlot = SessionCommandSlot<ScheduleVersionCreatePayload, ScheduleVersionCreateTarget>;

/** The slot of the "Tambah Versi" page. Call it in the component that stays mounted while the form shows (FS12). */
export const useScheduleVersionCreateSlot = (): ScheduleVersionCreateSlot =>
    useCommandAttemptSlot<ScheduleVersionCreatePayload, SessionCommandIdentity, ScheduleVersionCreateTarget>();

/** Add a version to a pattern; the API closes the open version at `valid_from` (AC32). */
export function useFormScheduleVersionCreate(slot: ScheduleVersionCreateSlot, id: string) {
    return useSessionCommand<ScheduleVersionCreatePayload, ResponseSchedulePatternDTO, ScheduleVersionCreateTarget>({
        slot,
        target: { kind: "schedule-version-create", id },
        execute: (payload, idempotency_key) => scheduleService.createVersion(payload.id, { ...payload.body, idempotency_key }),
        postReplayCodes: SCHEDULE_POST_REPLAY_CODES,
        releaseCodes: SCHEDULE_RELEASE_CODES,
        dependents: [SCHEDULE_KEY],
        successToast: () => ({ title: "Tambah Versi", message: "Versi pola kerja dibuat." }),
    });
}

/** The assignment create request without its key (FS10, FS12). */
export type ScheduleAssignmentCreateCommand = Omit<RequestScheduleAssignmentCreateDTO, "idempotency_key">;
/** One create attempt per list screen: the panel never edits a second record. */
type ScheduleAssignmentCreateTarget = { kind: "schedule-assignment-create" };
export type ScheduleAssignmentCreateSlot = SessionCommandSlot<ScheduleAssignmentCreateCommand, ScheduleAssignmentCreateTarget>;

/** The slot of the assignment panel. Call it in the component that stays mounted while the sheet closes (FS12). */
export const useScheduleAssignmentCreateSlot = (): ScheduleAssignmentCreateSlot =>
    useCommandAttemptSlot<ScheduleAssignmentCreateCommand, SessionCommandIdentity, ScheduleAssignmentCreateTarget>();

/** Assign a pattern to one target; the API closes the live row of the same target at `valid_from` (AC4, AC5, BR3). */
export function useFormScheduleAssignmentCreate(slot: ScheduleAssignmentCreateSlot) {
    return useSessionCommand<ScheduleAssignmentCreateCommand, ResponseScheduleAssignmentDTO, ScheduleAssignmentCreateTarget>({
        slot,
        target: { kind: "schedule-assignment-create" },
        execute: (command, idempotency_key) => scheduleService.createAssignment({ ...command, idempotency_key }),
        postReplayCodes: SCHEDULE_POST_REPLAY_CODES,
        releaseCodes: SCHEDULE_RELEASE_CODES,
        dependents: [SCHEDULE_KEY],
        successToast: () => ({ title: "Tambah Penetapan", message: "Penetapan pola dibuat." }),
    });
}

/** Edit an unbegun version. `row_version` guards the write (D12), so the request carries no idempotency key. */
export function useFormScheduleVersionUpdate(id: string, versionId: string) {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const update = useMutation<ResponseSchedulePatternDTO, ApiClientError, RequestScheduleVersionUpdateDTO>({
        mutationFn: (body) => scheduleService.updateVersion(id, versionId, body),
        onSuccess: () => {
            setNotif({ title: "Ubah Versi", message: "Versi pola kerja diperbarui." });
            qc.invalidateQueries({ queryKey: SCHEDULE_KEY, type: "all" });
        },
        // An answer with field issues shows on the fields; an answer without them (VERSION_BEGUN, STALE_VERSION) has no field, so this toast shows it (DS-M).
        onError: (err) => {
            if (!hasFieldIssues(err)) setErr({ message: err.message });
        },
    });

    return { update };
}

// ── ACTION ────────────────────────────────────────────────────────────────────
interface ScheduleVersionCancelRequest {
    versionId: string;
    reason: string;
}

/** Cancel an unbegun version (AC54, AC55). A begun version answers 422 `VERSION_BEGUN`; its message shows as a toast and the dialog stays open. */
export function useActionScheduleVersion(id: string) {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const cancel = useMutation<ResponseSchedulePatternDTO, ApiClientError, ScheduleVersionCancelRequest>({
        mutationFn: ({ versionId, reason }) => scheduleService.cancelVersion(id, versionId, { reason }),
        onSuccess: () => {
            setNotif({ title: "Batalkan Versi", message: "Versi pola kerja dibatalkan." });
            qc.invalidateQueries({ queryKey: SCHEDULE_KEY, type: "all" });
        },
        onError: (err) => setErr({ message: err.message }),
    });

    return { cancel };
}

interface ScheduleAssignmentEndRequest {
    id: string;
    valid_until: string;
}

interface ScheduleAssignmentCancelRequest {
    id: string;
    reason: string;
}

/**
 * End or cancel one assignment (AC56). The end date or the reason is the whole request, so neither call carries an
 * idempotency key. A refused call shows its message as a toast and the dialog stays open.
 */
export function useActionScheduleAssignment() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const onError = (err: ApiClientError) => setErr({ message: err.message });

    const end = useMutation<ResponseScheduleAssignmentDTO, ApiClientError, ScheduleAssignmentEndRequest>({
        mutationFn: ({ id, valid_until }) => scheduleService.endAssignment(id, { valid_until }),
        onSuccess: () => {
            setNotif({ title: "Akhiri Penetapan", message: "Penetapan pola diakhiri." });
            qc.invalidateQueries({ queryKey: SCHEDULE_KEY, type: "all" });
        },
        onError,
    });
    const cancel = useMutation<ResponseScheduleAssignmentDTO, ApiClientError, ScheduleAssignmentCancelRequest>({
        mutationFn: ({ id, reason }) => scheduleService.cancelAssignment(id, { reason }),
        onSuccess: () => {
            setNotif({ title: "Batalkan Penetapan", message: "Penetapan pola dibatalkan." });
            qc.invalidateQueries({ queryKey: SCHEDULE_KEY, type: "all" });
        },
        onError,
    });

    return { end, cancel };
}

interface SchedulePatternActiveRequest {
    id: string;
    active: boolean;
}

/** Turn a work pattern on or off (`Aktifkan`, `Nonaktifkan`). */
export function useActionSchedulePattern() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const setActive = useMutation<ResponseSchedulePatternDTO, ApiClientError, SchedulePatternActiveRequest>({
        mutationFn: ({ id, active }) => scheduleService.updatePattern(id, { active }),
        onSuccess: (_pattern, { active }) => {
            setNotif({ title: active ? "Aktifkan Pola" : "Nonaktifkan Pola", message: active ? "Pola kerja diaktifkan." : "Pola kerja dinonaktifkan." });
            qc.invalidateQueries({ queryKey: SCHEDULE_KEY, type: "all" });
        },
        onError: (err) => setErr({ message: err.message }),
    });

    return { setActive };
}
