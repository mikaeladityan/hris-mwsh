import { skipToken, useInfiniteQuery } from "@tanstack/react-query";
import type { QuerySettingsScopeTargetDTO } from "@/lib/contract-types";
import type { SettingsFeedFilters } from "../settings-feed";
import { useSettingsScope } from "../settings-keys";
import { scopeTargetQueries } from "./scope-target.queries";

/** Targets of one scope level for the version form. Gate it with `settings:read` through `enabled`. */
export function useScopeTargets(filters: SettingsFeedFilters<QuerySettingsScopeTargetDTO>, enabled = true) {
    const options = scopeTargetQueries.list(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}
