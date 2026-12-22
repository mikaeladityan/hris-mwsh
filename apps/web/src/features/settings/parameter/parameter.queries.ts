import { queryOptions } from "@tanstack/react-query";
import type {
    QuerySettingsHistoryDTO,
    QuerySettingsImpactDTO,
    QuerySettingsParameterDTO,
    QuerySettingsVersionDTO,
} from "@/lib/contract-types";
import { type SettingsFeedFilters, settingsFeed } from "../settings-feed";
import { SETTINGS_KEYS, SETTINGS_LIST_STALE_TIME, SETTINGS_LIST_TAKE } from "../settings-keys";
import * as parameterService from "./parameter.service";

// Every key carries the signed-in account id (`scope`) as its second part.
export const parameterQueries = {
    list: (scope: string, filters: SettingsFeedFilters<QuerySettingsParameterDTO>) =>
        settingsFeed([...SETTINGS_KEYS.parameter, scope, "list", filters], SETTINGS_LIST_TAKE, (paging) =>
            parameterService.list({ ...filters, ...paging }),
        ),
    detail: (scope: string, key: string) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.parameter, scope, "detail", key] as const,
            queryFn: () => parameterService.detail(key),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
    versions: (scope: string, key: string, filters: SettingsFeedFilters<QuerySettingsVersionDTO>) =>
        settingsFeed([...SETTINGS_KEYS.parameter, scope, "versions", key, filters], SETTINGS_LIST_TAKE, (paging) =>
            parameterService.listVersions(key, { ...filters, ...paging }),
        ),
    history: (scope: string, filters: SettingsFeedFilters<QuerySettingsHistoryDTO>) =>
        settingsFeed([...SETTINGS_KEYS.parameter, scope, "history", filters], SETTINGS_LIST_TAKE, (paging) =>
            parameterService.listHistory({ ...filters, ...paging }),
        ),
    impact: (scope: string, key: string, query: QuerySettingsImpactDTO) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.parameter, scope, "impact", key, query] as const,
            queryFn: () => parameterService.impact(key, query),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
};
