import { queryOptions } from "@tanstack/react-query";
import { SETTINGS_KEYS, SETTINGS_LIST_STALE_TIME } from "../settings-keys";
import * as quietHoursService from "./quiet-hours.service";

// The keys sit under the parameter root, so a version write (it invalidates `SETTINGS_KEYS.parameter`) refreshes them.
// Every key carries the signed-in account id (`scope`) as its second part.
export const quietHoursQueries = {
    summary: (scope: string) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.parameter, scope, "quiet-hours", "summary"] as const,
            queryFn: () => quietHoursService.loadSummary(),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
    impact: (scope: string, effectiveFrom: string) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.parameter, scope, "quiet-hours", "impact", effectiveFrom] as const,
            queryFn: () => quietHoursService.impact(effectiveFrom),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
};
