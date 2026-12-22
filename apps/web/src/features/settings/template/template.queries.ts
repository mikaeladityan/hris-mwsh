import { queryOptions } from "@tanstack/react-query";
import type { QuerySettingsTemplateDTO, QuerySettingsTemplateVersionDTO } from "@/lib/contract-types";
import { type SettingsFeedFilters, settingsFeed } from "../settings-feed";
import { SETTINGS_KEYS, SETTINGS_LIST_STALE_TIME, SETTINGS_LIST_TAKE } from "../settings-keys";
import * as templateService from "./template.service";

// Every key carries the signed-in account id (`scope`) as its second part.
export const templateQueries = {
    list: (scope: string, filters: SettingsFeedFilters<QuerySettingsTemplateDTO>) =>
        settingsFeed([...SETTINGS_KEYS.template, scope, "list", filters], SETTINGS_LIST_TAKE, (paging) =>
            templateService.list({ ...filters, ...paging }),
        ),
    detail: (scope: string, key: string) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.template, scope, "detail", key] as const,
            queryFn: () => templateService.detail(key),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
    versions: (scope: string, key: string, filters: SettingsFeedFilters<QuerySettingsTemplateVersionDTO> = {}) =>
        settingsFeed([...SETTINGS_KEYS.template, scope, "versions", key, filters], SETTINGS_LIST_TAKE, (paging) =>
            templateService.listVersions(key, { ...filters, ...paging }),
        ),
};
