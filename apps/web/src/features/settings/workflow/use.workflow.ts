import { skipToken, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import type {
    QuerySettingsWorkflowDTO,
    QuerySettingsWorkflowVersionDTO,
    RequestSettingsWorkflowVersionDTO,
    ResponseSettingsChangeDTO,
} from "@/lib/contract-types";
import { useSettingsAttemptSlot, useSettingsCommand, type SettingsSlot } from "../settings-command";
import type { SettingsFeedFilters } from "../settings-feed";
import { SETTINGS_KEYS, useSettingsScope } from "../settings-keys";
import { workflowQueries } from "./workflow.queries";
import * as workflowService from "./workflow.service";

// ── READ ──────────────────────────────────────────────────────────────────────
export function useWorkflowList(filters: SettingsFeedFilters<QuerySettingsWorkflowDTO>, enabled = true) {
    const options = workflowQueries.list(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useWorkflowDetail(key: string | undefined, enabled = true) {
    const options = workflowQueries.detail(useSettingsScope(), key ?? "");
    return useQuery({ ...options, queryFn: enabled && key ? options.queryFn : skipToken });
}

export function useWorkflowVersions(
    key: string,
    filters: SettingsFeedFilters<QuerySettingsWorkflowVersionDTO>,
    enabled = true,
) {
    const options = workflowQueries.versions(useSettingsScope(), key, filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useWorkflowVersionDetail(key: string, versionId: string | undefined, enabled = true) {
    const options = workflowQueries.versionDetail(useSettingsScope(), key, versionId ?? "");
    return useQuery({ ...options, queryFn: enabled && versionId ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
// Resend codes (FS12): none. The create handler runs its replay check right after the process lookup, the act-as
// check, and the scope load. Every later guard (`FORBIDDEN`, `NOT_FOUND`, `VALIDATION_ERROR`) runs after it, and a
// replay returns the stored change first. The guards before it answer the same codes, so a code proves nothing.
const WORKFLOW_POST_REPLAY_CODES: readonly string[] = [];

/** One workflow version write. The body holds no key (the outcome layer adds it). */
export interface WorkflowVersionCommand {
    key: string;
    body: Omit<RequestSettingsWorkflowVersionDTO, "idempotency_key">;
}
const WORKFLOW_TARGET = { command: "workflow-version" } as const;
type WorkflowTarget = typeof WORKFLOW_TARGET;
export type WorkflowVersionSlot = SettingsSlot<WorkflowVersionCommand, WorkflowTarget>;

/** The slot of the workflow version page. Call it in the component that stays mounted above the terminal reads (FS12). */
export const useWorkflowVersionSlot = (): WorkflowVersionSlot => useSettingsAttemptSlot<WorkflowVersionCommand, WorkflowTarget>();

/** Submit a workflow version. It always opens a pending change. */
export function useFormWorkflowVersion(slot: WorkflowVersionSlot) {
    return useSettingsCommand<WorkflowVersionCommand, ResponseSettingsChangeDTO, WorkflowTarget>({
        slot,
        target: WORKFLOW_TARGET,
        postReplayCodes: WORKFLOW_POST_REPLAY_CODES,
        dependents: [SETTINGS_KEYS.workflow, SETTINGS_KEYS.approval],
        execute: (command, idempotency_key) => workflowService.createVersion(command.key, { ...command.body, idempotency_key }),
        successToast: () => ({ title: "Ajukan Alur Persetujuan", message: "Perubahan diajukan" }),
    });
}
