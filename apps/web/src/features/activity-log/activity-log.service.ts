import { apiFetch } from "@/lib/api";
import type {
    CleanJobState,
    QueryActivityLogDTO,
    RequestActivityLogDTO,
    ResponseActivityLogListDTO,
} from "./activity-log.schema";

const BASE = "/activity-logs";

export type CleanEnqueueResult = { jobId: string };
export type CleanStatusResult = { jobId: string; status: CleanJobState; deleted?: number };

// `apiFetch.searchParams` accepts only scalars, so Date filters are serialised
// to ISO here (mirrors the iam/audit `toQS` convention).
const toQS = (q: QueryActivityLogDTO): string => {
    const params = new URLSearchParams();
    if (q.search) params.set("search", q.search);
    if (q.email) params.set("email", q.email);
    if (q.activity) params.set("activity", q.activity);
    if (q.date_from) {
        const d = q.date_from instanceof Date ? q.date_from : new Date(q.date_from);
        params.set("date_from", d.toISOString());
    }
    if (q.date_to) {
        const d = q.date_to instanceof Date ? q.date_to : new Date(q.date_to);
        params.set("date_to", d.toISOString());
    }
    if (q.page !== undefined) params.set("page", String(q.page));
    if (q.take !== undefined) params.set("take", String(q.take));
    return params.toString();
};

// GET /activity-logs — list + filter (perm activity_log:read)
export const list = (q: QueryActivityLogDTO = {}): Promise<ResponseActivityLogListDTO> => {
    const qs = toQS(q);
    return apiFetch<ResponseActivityLogListDTO>(`${BASE}${qs ? `?${qs}` : ""}`);
};

// POST /activity-logs/clean — enqueue async cleanup (perm activity_log:clean).
// 202 -> { jobId }; 409 if another clean is already running.
export const clean = (body: RequestActivityLogDTO): Promise<CleanEnqueueResult> =>
    apiFetch<CleanEnqueueResult>(`${BASE}/clean`, { method: "POST", json: body });

// GET /activity-logs/clean/:jobId — poll job status (perm activity_log:clean).
export const getCleanStatus = (jobId: string): Promise<CleanStatusResult> =>
    apiFetch<CleanStatusResult>(`${BASE}/clean/${jobId}`);
