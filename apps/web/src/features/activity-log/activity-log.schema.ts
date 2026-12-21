import { LogActivities } from "@hris/shared/enums";

// The filter state and the clean form schema stay in `@hris/shared` (forms only); the answer types are generated.
export {
    QueryActivityLogSchema,
    type QueryActivityLogDTO,
    RequestActivityLogSchema,
    type RequestActivityLogDTO,
} from "@hris/shared/activity-log/activity-log.schema";
export type { ResponseActivityLogDTO, ResponseActivityLogListDTO } from "@/lib/contract-types";

export const LOG_ACTIVITIES = LogActivities;
export type LogActivity = (typeof LogActivities)[number];

export type ActivityLogFilters = {
    search?: string;
    email?: string;
    activity?: LogActivity;
    date_from?: string;
    date_to?: string;
};

export const CLEAN_JOB_STATES = [
    "waiting",
    "active",
    "completed",
    "failed",
    "delayed",
] as const;
export type CleanJobState = (typeof CLEAN_JOB_STATES)[number];
