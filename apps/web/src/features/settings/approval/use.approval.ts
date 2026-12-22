import { skipToken, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import type {
    QuerySettingsChangeDTO,
    RequestSettingsChangeApproveDTO,
    RequestSettingsChangeRejectDTO,
    ResponseSettingsChangeDetailDTO,
} from "@/lib/contract-types";
import { useSettingsAttemptSlot, useSettingsCommand, type SettingsSlot } from "../settings-command";
import type { SettingsFeedFilters } from "../settings-feed";
import { SETTINGS_KEYS, useSettingsScope } from "../settings-keys";
import { approvalQueries } from "./approval.queries";
import * as approvalService from "./approval.service";

type WithoutKey<T> = Omit<T, "idempotency_key">;

// An approved change applies a version, a workflow version, or a template version.
const APPROVE_DEPENDENTS = [
    SETTINGS_KEYS.approval,
    SETTINGS_KEYS.parameter,
    SETTINGS_KEYS.workflow,
    SETTINGS_KEYS.template,
] as const;

// ── READ ──────────────────────────────────────────────────────────────────────
export function useApprovalList(filters: SettingsFeedFilters<QuerySettingsChangeDTO>, enabled = true) {
    const options = approvalQueries.list(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useApprovalDetail(changeId: string | undefined, enabled = true) {
    const options = approvalQueries.detail(useSettingsScope(), changeId ?? "");
    return useQuery({ ...options, queryFn: enabled && changeId ? options.queryFn : skipToken });
}

/** The count of one tab. Polls every 60 s while the screen is mounted. */
export function useApprovalCount(filters: SettingsFeedFilters<QuerySettingsChangeDTO>, enabled = true) {
    const options = approvalQueries.count(useSettingsScope(), filters);
    return useQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

// ── ACTION ────────────────────────────────────────────────────────────────────
// Resend codes (FS12): `CHANGE_EXPIRED` is raised only by `currentStep` and `decide`, after the replay check. A change
// that expired never has a stored result for this key, so the code proves that this key did not decide it. `CONFLICT`
// (also the answer of a replay whose stored result left the scope), `UNAUTHORIZED`, `FORBIDDEN`, and `NOT_FOUND`
// (the route guards raise them before the replay check) never resolve a resend.
const DECISION_POST_REPLAY_CODES: readonly string[] = ["CHANGE_EXPIRED"];

/** One decision: approve (with the password) or reject. The body holds no key (the outcome layer adds it). */
export type DecisionCommand =
    | { kind: "approve"; changeId: string; body: WithoutKey<RequestSettingsChangeApproveDTO> }
    | { kind: "reject"; changeId: string; body: WithoutKey<RequestSettingsChangeRejectDTO> };
type DecisionTarget = { kind: DecisionCommand["kind"]; changeId: string };
export type DecisionSlot = SettingsSlot<DecisionCommand, DecisionTarget>;

/** The slot of the decision pair. Approve and reject share it: one decision at a time (FS12). Call it above the terminal reads. */
export const useApprovalDecisionSlot = (): DecisionSlot => useSettingsAttemptSlot<DecisionCommand, DecisionTarget>();

function useDecision(slot: DecisionSlot, kind: DecisionCommand["kind"], changeId: string) {
    return useSettingsCommand<DecisionCommand, ResponseSettingsChangeDetailDTO, DecisionTarget>({
        slot,
        target: { kind, changeId },
        ownsAttempt: (attempt) => attempt.target.kind === kind && attempt.target.changeId === changeId,
        postReplayCodes: DECISION_POST_REPLAY_CODES,
        dependents: kind === "approve" ? APPROVE_DEPENDENTS : [SETTINGS_KEYS.approval],
        execute: (command, idempotency_key) =>
            command.kind === "approve"
                ? approvalService.approve(command.changeId, { ...command.body, idempotency_key })
                : approvalService.reject(command.changeId, { ...command.body, idempotency_key }),
        successToast: () =>
            kind === "approve"
                ? { title: "Setujui Perubahan", message: "Perubahan disetujui" }
                : { title: "Tolak Perubahan", message: "Perubahan ditolak" },
    });
}

/** Approve one change. 401 (wrong password) and 429 are mapped by the dialog. */
export const useActionApprove = (slot: DecisionSlot, changeId: string) => useDecision(slot, "approve", changeId);

/** Reject one change. */
export const useActionReject = (slot: DecisionSlot, changeId: string) => useDecision(slot, "reject", changeId);
