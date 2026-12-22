import { queryOptions } from "@tanstack/react-query";
import type { QuerySettingsWorkflowDTO, QuerySettingsWorkflowVersionDTO } from "@/lib/contract-types";
import { type SettingsFeedFilters, settingsFeed } from "../settings-feed";
import { SETTINGS_KEYS, SETTINGS_LIST_STALE_TIME, SETTINGS_LIST_TAKE } from "../settings-keys";
import * as workflowService from "./workflow.service";

// Every key carries the signed-in account id (`scope`) as its second part.
export const workflowQueries = {
    list: (scope: string, filters: SettingsFeedFilters<QuerySettingsWorkflowDTO>) =>
        settingsFeed([...SETTINGS_KEYS.workflow, scope, "list", filters], SETTINGS_LIST_TAKE, (paging) =>
            workflowService.list({ ...filters, ...paging }),
        ),
    detail: (scope: string, key: string) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.workflow, scope, "detail", key] as const,
            queryFn: () => workflowService.detail(key),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
    versions: (scope: string, key: string, filters: SettingsFeedFilters<QuerySettingsWorkflowVersionDTO>) =>
        settingsFeed([...SETTINGS_KEYS.workflow, scope, "versions", key, filters], SETTINGS_LIST_TAKE, (paging) =>
            workflowService.listVersions(key, { ...filters, ...paging }),
        ),
    versionDetail: (scope: string, key: string, versionId: string) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.workflow, scope, "version", key, versionId] as const,
            queryFn: () => workflowService.versionDetail(key, versionId),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
};
