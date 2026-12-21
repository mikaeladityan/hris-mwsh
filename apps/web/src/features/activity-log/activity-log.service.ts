import { unwrapBff } from "@/lib/bff-result";
import type {
    CleanJobState,
    QueryActivityLogDTO,
    RequestActivityLogDTO,
    ResponseActivityLogListDTO,
} from "./activity-log.schema";
import { activityLogCleanFn, activityLogCleanStatusFn, activityLogListFn } from "./activity-log.functions";

export type CleanEnqueueResult = { jobId: string };
export type CleanStatusResult = { jobId: string; status: CleanJobState; deleted?: number };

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

// GET /activity-logs — list + filter (perm activity_log:read)
export const list = async (q: QueryActivityLogDTO = {}): Promise<ResponseActivityLogListDTO> =>
    unwrapBff(await activityLogListFn({ data: { query: toQuery(q) as never } })) as unknown as ResponseActivityLogListDTO;

// POST /activity-logs/clean — enqueue async cleanup (perm activity_log:clean).
// 202 -> { jobId }; 409 if another clean is already running.
export const clean = async (body: RequestActivityLogDTO): Promise<CleanEnqueueResult> =>
    unwrapBff(await activityLogCleanFn({ data: { body: body as never } })) as unknown as CleanEnqueueResult;

// GET /activity-logs/clean/:jobId — poll job status (perm activity_log:clean).
export const getCleanStatus = async (jobId: string): Promise<CleanStatusResult> =>
    unwrapBff(await activityLogCleanStatusFn({ data: { params: { jobId } } })) as unknown as CleanStatusResult;
