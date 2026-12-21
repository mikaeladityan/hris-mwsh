import { unwrapBff } from "@/lib/bff-result";
import { toActivityLogQuery } from "@hris/shared/activity-log/activity-log.schema";
import type { RequestActivityLogDTO } from "./activity-log.schema";
import type { QueryActivityLogDTO, ResponseActivityLogListDTO } from "./activity-log.schema";
import { activityLogCleanFn, activityLogCleanStatusFn, activityLogListFn } from "./activity-log.functions";

export type CleanEnqueueResult = { jobId: string };
// The contract types `status` as a string; the callers compare it with the job states of `CLEAN_JOB_STATES`.
export type CleanStatusResult = { jobId: string; status: string; deleted?: number };

// GET /activity-logs — list + filter (perm activity_log:read). The wire carries `created_at` as an ISO string.
export const list = async (q: QueryActivityLogDTO = {}): Promise<ResponseActivityLogListDTO> =>
    unwrapBff(await activityLogListFn({ data: { query: toActivityLogQuery(q) } }));

// POST /activity-logs/clean — enqueue async cleanup (perm activity_log:clean).
// 202 -> { jobId }; 409 if another clean is already running.
export const clean = async (body: RequestActivityLogDTO): Promise<CleanEnqueueResult> =>
    unwrapBff(await activityLogCleanFn({ data: { body } }));

// GET /activity-logs/clean/:jobId — poll job status (perm activity_log:clean).
export const getCleanStatus = async (jobId: string): Promise<CleanStatusResult> =>
    unwrapBff(await activityLogCleanStatusFn({ data: { params: { jobId } } }));
