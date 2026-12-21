import { apiFetch } from "@/lib/api";
import type { PaginatedResponse } from "@hris/shared";
import {
    ResponseActAsSessionSchema,
    ResponseActAsStatusSchema,
    type QueryActAsTargetDTO,
    type RequestActAsSessionStartDTO,
    type ResponseActAsSessionDTO,
    type ResponseActAsSessionEndDTO,
    type ResponseActAsStatusDTO,
    type ResponseActAsTargetDTO,
} from "@hris/shared/me/act-as/act-as.schema";

const BASE = "/me/act-as";

// Responses with dates are parsed, so `started_at` and `expires_at` are real Date objects.
export const status = async (): Promise<ResponseActAsStatusDTO> =>
    ResponseActAsStatusSchema.parse(await apiFetch<unknown>(BASE));

export const listTargets = (
    params: QueryActAsTargetDTO,
): Promise<PaginatedResponse<ResponseActAsTargetDTO, QueryActAsTargetDTO>> =>
    apiFetch<PaginatedResponse<ResponseActAsTargetDTO, QueryActAsTargetDTO>>(`${BASE}/targets`, {
        searchParams: params,
    });

export const startSession = async (body: RequestActAsSessionStartDTO): Promise<ResponseActAsSessionDTO> =>
    ResponseActAsSessionSchema.parse(
        await apiFetch<unknown>(`${BASE}/session`, { method: "POST", json: body }),
    );

export const resumeSession = async (): Promise<ResponseActAsSessionDTO> =>
    ResponseActAsSessionSchema.parse(await apiFetch<unknown>(`${BASE}/session/resume`, { method: "POST" }));

/**
 * Ends the caller's session. With `actAsToken` the call carries that act-as token, so the server ends
 * only the session of its `sid` (also when expired); without it the own token ends the current session.
 */
export const endSession = (actAsToken?: string): Promise<ResponseActAsSessionEndDTO> =>
    apiFetch<ResponseActAsSessionEndDTO>(`${BASE}/session`, {
        method: "DELETE",
        ...(actAsToken ? { headers: { Authorization: `Bearer ${actAsToken}` } } : {}),
    });
