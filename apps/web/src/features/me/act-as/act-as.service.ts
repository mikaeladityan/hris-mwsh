import { unwrapBff } from "@/lib/bff-result";
import type { PaginatedResponse } from "@hris/shared";
import {
    ResponseActAsStatusSchema,
    type QueryActAsTargetDTO,
    type RequestActAsSessionStartDTO,
    type ResponseActAsSessionEndDTO,
    type ResponseActAsStatusDTO,
    type ResponseActAsTargetDTO,
} from "@hris/shared/me/act-as/act-as.schema";
import { actAsEndFn, actAsResumeFn, actAsStartFn, actAsStatusFn, actAsTargetsFn } from "./act-as.functions";
import { ResponseActAsOpenSchema, type ResponseActAsOpenDTO } from "./act-as.schema";

type PaginatedWire<T> = { items: T[]; total: number; page: number; take: number };

// Responses with dates are parsed, so `started_at` and `expires_at` are real Date objects.
export const status = async (): Promise<ResponseActAsStatusDTO> =>
    ResponseActAsStatusSchema.parse(unwrapBff(await actAsStatusFn({ data: {} })));

// The contract types the `query` echo as a loose map. The echo is the query of this call, so the DTO gets it from here.
const withQueryEcho = <T, Q extends object>({ items, total, page, take }: PaginatedWire<T>, query: Q): PaginatedResponse<T, Q> => ({
    items,
    total,
    page,
    take,
    query,
});

export const listTargets = async (
    params: QueryActAsTargetDTO,
): Promise<PaginatedResponse<ResponseActAsTargetDTO, QueryActAsTargetDTO>> =>
    withQueryEcho(unwrapBff(await actAsTargetsFn({ data: { query: params } })), params);

// Start and resume keep the act-as token on the server and rotate the session ID (ADR 0033 §7).
export const startSession = async (body: RequestActAsSessionStartDTO): Promise<ResponseActAsOpenDTO> =>
    ResponseActAsOpenSchema.parse(unwrapBff(await actAsStartFn({ data: { targetAccountId: body.target_account_id } })));

export const resumeSession = async (): Promise<ResponseActAsOpenDTO> =>
    ResponseActAsOpenSchema.parse(unwrapBff(await actAsResumeFn()));

/** Ends the act-as session of the current web session; the server holds the token. */
export const endSession = async (): Promise<ResponseActAsSessionEndDTO> =>
    unwrapBff(await actAsEndFn());
