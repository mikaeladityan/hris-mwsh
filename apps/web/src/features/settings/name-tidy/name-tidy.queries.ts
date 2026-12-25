import { queryOptions } from "@tanstack/react-query";
import { SETTINGS_KEYS, SETTINGS_LIST_STALE_TIME } from "../settings-keys";
import * as nameTidyService from "./name-tidy.service";

// The key sits under the parameter root, so a version write (it invalidates `SETTINGS_KEYS.parameter`) refreshes it.
// The key carries the signed-in account id (`scope`) as its second part.
export const nameTidyQueries = {
    summary: (scope: string) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.parameter, scope, "name-tidy", "summary"] as const,
            queryFn: () => nameTidyService.loadSummary(),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
};
