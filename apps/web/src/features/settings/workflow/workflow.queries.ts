import { queryOptions } from "@tanstack/react-query";
import type { QuerySettingsWorkflowDTO, QuerySettingsWorkflowVersionDTO } from "@/lib/contract-types";
import { type SettingsFeedFilters, settingsFeed } from "../settings-feed";
import { SETTINGS_KEYS, SETTINGS_LIST_STALE_TIME, SETTINGS_LIST_TAKE } from "../settings-keys";
import * as workflowService from "./workflow.service";

export const workflowQueries = {
    list: (filters: SettingsFeedFilters<QuerySettingsWorkflowDTO>) =>
        settingsFeed([...SETTINGS_KEYS.workflow, "list", filters], SETTINGS_LIST_TAKE, (paging) =>
            workflowService.list({ ...filters, ...paging }),
        ),
    detail: (key: string) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.workflow, "detail", key] as const,
            queryFn: () => workflowService.detail(key),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
    versions: (key: string, filters: SettingsFeedFilters<QuerySettingsWorkflowVersionDTO>) =>
        settingsFeed([...SETTINGS_KEYS.workflow, "versions", key, filters], SETTINGS_LIST_TAKE, (paging) =>
            workflowService.listVersions(key, { ...filters, ...paging }),
        ),
    versionDetail: (key: string, versionId: string) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.workflow, "version", key, versionId] as const,
            queryFn: () => workflowService.versionDetail(key, versionId),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
};
