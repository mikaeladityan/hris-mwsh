import type { QueryClient } from "@tanstack/react-query";
import { ApiClientError } from "@/lib/api-error";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";

export const DECIDED_MESSAGE = "Perubahan ini sudah diputuskan atau kedaluwarsa.";
export const NOT_ALLOWED_MESSAGE = "Anda tidak berhak memutuskan perubahan ini.";

/**
 * The failures of approve and reject that belong to no field (`ui.md` → Forms): 409 (decided or expired, AC24, AC25)
 * and 403 (the maker, or a lost permission, AC21). Both show a toast, close the dialog, and reload the change.
 * Returns true when it handled the error.
 */
export function handleDecisionFailure(
    error: unknown,
    deps: { qc: QueryClient; toast: (message: string) => void; close: () => void },
): boolean {
    if (!(error instanceof ApiClientError) || (error.status !== 409 && error.status !== 403)) return false;
    deps.toast(error.status === 409 ? DECIDED_MESSAGE : NOT_ALLOWED_MESSAGE);
    invalidateKeys(deps.qc, [SETTINGS_KEYS.approval]);
    deps.close();
    return true;
}
