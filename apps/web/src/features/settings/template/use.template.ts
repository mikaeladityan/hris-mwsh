import { skipToken, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import type {
    QuerySettingsTemplateDTO,
    QuerySettingsTemplateVersionDTO,
    RequestSettingsTemplateVersionDTO,
    ResponseSettingsChangeDTO,
} from "@/lib/contract-types";
import { useSettingsAttemptSlot, useSettingsCommand, type SettingsSlot } from "../settings-command";
import type { SettingsFeedFilters } from "../settings-feed";
import { SETTINGS_KEYS, useSettingsScope } from "../settings-keys";
import { templateQueries } from "./template.queries";
import * as templateService from "./template.service";

// ── READ ──────────────────────────────────────────────────────────────────────
export function useTemplateList(filters: SettingsFeedFilters<QuerySettingsTemplateDTO>, enabled = true) {
    const options = templateQueries.list(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useTemplateDetail(key: string | undefined, enabled = true) {
    const options = templateQueries.detail(useSettingsScope(), key ?? "");
    return useQuery({ ...options, queryFn: enabled && key ? options.queryFn : skipToken });
}

export function useTemplateVersions(
    key: string,
    filters: SettingsFeedFilters<QuerySettingsTemplateVersionDTO> = {},
    enabled = true,
) {
    const options = templateQueries.versions(useSettingsScope(), key, filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
// Resend codes (FS12): none. The create handler runs its replay check before the `FORBIDDEN` (all-companies) and
// `VALIDATION_ERROR` guards, but the guards before it (act-as, `NOT_FOUND` of the template, scope load) answer the
// same codes as the route guards, so no code proves that the replay check ran first.
const TEMPLATE_POST_REPLAY_CODES: readonly string[] = [];

/** One template version write. The body holds no key (the outcome layer adds it). */
export interface TemplateVersionCommand {
    key: string;
    body: Omit<RequestSettingsTemplateVersionDTO, "idempotency_key">;
}
const TEMPLATE_TARGET = { command: "template-version" } as const;
type TemplateTarget = typeof TEMPLATE_TARGET;
export type TemplateVersionSlot = SettingsSlot<TemplateVersionCommand, TemplateTarget>;

/** The slot of the template page. Call it in the component that stays mounted while the panel hides (FS12). */
export const useTemplateVersionSlot = (): TemplateVersionSlot => useSettingsAttemptSlot<TemplateVersionCommand, TemplateTarget>();

/** Submit a template version. It always opens a pending change. */
export function useFormTemplateVersion(slot: TemplateVersionSlot) {
    return useSettingsCommand<TemplateVersionCommand, ResponseSettingsChangeDTO, TemplateTarget>({
        slot,
        target: TEMPLATE_TARGET,
        postReplayCodes: TEMPLATE_POST_REPLAY_CODES,
        dependents: [SETTINGS_KEYS.template, SETTINGS_KEYS.approval],
        execute: (command, idempotency_key) => templateService.createVersion(command.key, { ...command.body, idempotency_key }),
        successToast: () => ({ title: "Ajukan Templat", message: "Perubahan diajukan" }),
    });
}
