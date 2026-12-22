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

export const parameterQueries = {
    list: (filters: SettingsFeedFilters<QuerySettingsParameterDTO>) =>
        settingsFeed([...SETTINGS_KEYS.parameter, "list", filters], SETTINGS_LIST_TAKE, (paging) =>
            parameterService.list({ ...filters, ...paging }),
        ),
    detail: (key: string) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.parameter, "detail", key] as const,
            queryFn: () => parameterService.detail(key),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
    versions: (key: string, filters: SettingsFeedFilters<QuerySettingsVersionDTO>) =>
        settingsFeed([...SETTINGS_KEYS.parameter, "versions", key, filters], SETTINGS_LIST_TAKE, (paging) =>
            parameterService.listVersions(key, { ...filters, ...paging }),
        ),
    history: (filters: SettingsFeedFilters<QuerySettingsHistoryDTO>) =>
        settingsFeed([...SETTINGS_KEYS.parameter, "history", filters], SETTINGS_LIST_TAKE, (paging) =>
            parameterService.listHistory({ ...filters, ...paging }),
        ),
    impact: (key: string, query: QuerySettingsImpactDTO) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.parameter, "impact", key, query] as const,
            queryFn: () => parameterService.impact(key, query),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
};
