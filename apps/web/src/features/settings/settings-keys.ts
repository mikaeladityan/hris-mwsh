import { useAtomValue } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { useCommandKey } from "@/hooks/use-command-key";
import { RBAC_KEYS } from "@/features/rbac/rbac-keys";

/** Query roots of the Settings sub-features. Every Settings query key starts with one of them (FD05). */
export const SETTINGS_KEYS = {
    parameter: ["settings.parameter"],
    approval: ["settings.approval"],
    workflow: ["settings.workflow"],
    template: ["settings.template"],
    masterData: ["settings.master-data"],
    lookup: ["settings.lookup"],
    scopeTarget: ["settings.scope-target"],
} as const;

/**
 * The signed-in account id for the second part of every Settings query key. Settings data is company-scoped, so a
 * later session in the same tab never reads rows that an earlier account loaded (FS02). Invalidation by root still works.
 */
export function useSettingsScope(): string {
    return useAtomValue(currentUserAtom)?.id ?? "";
}

/** Page size of every Settings list (`ui.md` → List loading mode). */
export const SETTINGS_LIST_TAKE = 50;
/** Page size of the scope target and lookup comboboxes. */
export const SETTINGS_PICKER_TAKE = 20;
export const SETTINGS_LIST_STALE_TIME = 30_000;
/** The approvals tab count polls this often. */
export const SETTINGS_COUNT_POLL_MS = 60_000;

/** The API answers 409 with this code when a key meets another body (`api.md` → Writes and idempotency). */
export const SETTINGS_KEY_RELEASE_CODES = ["IDEMPOTENCY_KEY_REUSED"] as const;

/** One key per payload; the caller renews it with `reset` when a dialog or form opens (FS10). */
export function useSettingsCommandKey() {
    return useCommandKey(SETTINGS_KEY_RELEASE_CODES);
}

// A company, location, or reference item shows in lookups, scope targets, and the account company access.
export const MASTER_DATA_DEPENDENTS = [
    SETTINGS_KEYS.masterData,
    SETTINGS_KEYS.lookup,
    SETTINGS_KEYS.scopeTarget,
    RBAC_KEYS.account,
] as const;
