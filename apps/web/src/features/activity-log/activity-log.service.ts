import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryActivityLogDTO,
    RequestActivityLogDTO,
    ResponseActivityLogListDTO,
} from "./activity-log.schema";
import { activityLogCleanFn, activityLogCleanStatusFn, activityLogListFn } from "./activity-log.functions";

export type CleanEnqueueResult = { jobId: string };
// The contract types `status` as a string; the callers compare it with the job states of `CLEAN_JOB_STATES`.
export type CleanStatusResult = { jobId: string; status: string; deleted?: number };

// A server function carries JSON, so Date filters are serialised to ISO strings here.
const toISO = (value: Date | string): string => (value instanceof Date ? value : new Date(value)).toISOString();

const toQuery = (q: QueryActivityLogDTO) => ({
    ...(q.search ? { search: q.search } : {}),
    ...(q.email ? { email: q.email } : {}),
    ...(q.activity ? { activity: q.activity } : {}),
    ...(q.date_from ? { date_from: toISO(q.date_from) } : {}),
    ...(q.date_to ? { date_to: toISO(q.date_to) } : {}),
    ...(q.page !== undefined ? { page: q.page } : {}),
    ...(q.take !== undefined ? { take: q.take } : {}),
});

// The wire carries `created_at` as an ISO string; the shared DTO holds a `Date`. The response is not parsed (Zod stays
// for forms), so this mapper makes the DTO type true.
// GET /activity-logs — list + filter (perm activity_log:read)
export const list = async (q: QueryActivityLogDTO = {}): Promise<ResponseActivityLogListDTO> => {
    const result = unwrapBff(await activityLogListFn({ data: { query: toQuery(q) } }));
    return { ...result, items: result.items.map((item) => ({ ...item, created_at: new Date(item.created_at) })) };
};

// POST /activity-logs/clean — enqueue async cleanup (perm activity_log:clean).
// 202 -> { jobId }; 409 if another clean is already running.
export const clean = async (body: RequestActivityLogDTO): Promise<CleanEnqueueResult> =>
    unwrapBff(await activityLogCleanFn({ data: { body } }));

// GET /activity-logs/clean/:jobId — poll job status (perm activity_log:clean).
export const getCleanStatus = async (jobId: string): Promise<CleanStatusResult> =>
    unwrapBff(await activityLogCleanStatusFn({ data: { params: { jobId } } }));
