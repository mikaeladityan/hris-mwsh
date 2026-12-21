import { queryOptions, skipToken } from "@tanstack/react-query";
import * as activityLogService from "./activity-log.service";
import type { QueryActivityLogDTO } from "./activity-log.schema";

// Single source of the initial params — shared by the loader prefetch and the
// component's initial state so the cache key matches.
export const ACTIVITY_LOG_DEFAULT_PAGE = 1;
export const ACTIVITY_LOG_DEFAULT_TAKE = 20;
export const ACTIVITY_LOG_DEFAULT_PARAMS: QueryActivityLogDTO = {
    page: ACTIVITY_LOG_DEFAULT_PAGE,
    take: ACTIVITY_LOG_DEFAULT_TAKE,
};

export const activityLogKeys = {
    all: ["activity-log"] as const,
    list: (q: QueryActivityLogDTO) => [...activityLogKeys.all, "list", q] as const,
    status: (jobId: string) => [...activityLogKeys.all, "status", jobId] as const,
};

export const activityLogQueries = {
    list: (params: QueryActivityLogDTO = {}, enabled = true) =>
        queryOptions({
            queryKey: activityLogKeys.list(params),
            queryFn: enabled ? () => activityLogService.list(params) : skipToken,
        }),
};
