import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
import type { ApiClientError } from "@/lib/api-error";
import type { RequestSchedulePatternCreateDTO, ResponseSchedulePatternDTO } from "@/lib/contract-types";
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

// ── ACTION ────────────────────────────────────────────────────────────────────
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
