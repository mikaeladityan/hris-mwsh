import { queryOptions } from "@tanstack/react-query";
import type { QuerySettingsChangeDTO } from "@/lib/contract-types";
import { type SettingsFeedFilters, settingsFeed } from "../settings-feed";
import { SETTINGS_COUNT_POLL_MS, SETTINGS_KEYS, SETTINGS_LIST_STALE_TIME, SETTINGS_LIST_TAKE } from "../settings-keys";
import * as approvalService from "./approval.service";

// Every key carries the signed-in account id (`scope`) as its second part.
export const approvalQueries = {
    list: (scope: string, filters: SettingsFeedFilters<QuerySettingsChangeDTO>) =>
        settingsFeed([...SETTINGS_KEYS.approval, scope, "list", filters], SETTINGS_LIST_TAKE, (paging) =>
            approvalService.list({ ...filters, ...paging }),
        ),
    detail: (scope: string, changeId: string) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.approval, scope, "detail", changeId] as const,
            queryFn: () => approvalService.detail(changeId),
            staleTime: SETTINGS_LIST_STALE_TIME,
        }),
    // The tab count is the `total` of a one-row page. It polls like the notification badge.
    count: (scope: string, filters: SettingsFeedFilters<QuerySettingsChangeDTO>) =>
        queryOptions({
            queryKey: [...SETTINGS_KEYS.approval, scope, "count", filters] as const,
            queryFn: async () => (await approvalService.list({ ...filters, page: 1, take: 1 })).total,
            refetchInterval: SETTINGS_COUNT_POLL_MS,
        }),
};
