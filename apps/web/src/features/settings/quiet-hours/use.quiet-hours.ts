import { skipToken, useQuery } from "@tanstack/react-query";
import { useSettingsScope } from "../settings-keys";
import { quietHoursQueries } from "./quiet-hours.queries";

// ── READ ──────────────────────────────────────────────────────────────────────
// The save uses `useFormParameterVersion` of the parameter feature with the key `notification.quiet_hours`.

/** The summary of the page. `enabled` is the `settings:read` check of the screen (FD10). */
export function useQuietHoursSummary(enabled = true) {
    const options = quietHoursQueries.summary(useSettingsScope());
    return useQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

/** The impact preview. A `null` date keeps it idle until the form holds a complete start date. */
export function useQuietHoursImpact(effectiveFrom: string | null) {
    const options = quietHoursQueries.impact(useSettingsScope(), effectiveFrom ?? "");
    return useQuery({ ...options, queryFn: effectiveFrom ? options.queryFn : skipToken });
}
