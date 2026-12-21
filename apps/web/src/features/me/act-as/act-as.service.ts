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

// Responses with dates are parsed, so `started_at` and `expires_at` are real Date objects.
export const status = async (): Promise<ResponseActAsStatusDTO> =>
    ResponseActAsStatusSchema.parse(unwrapBff(await actAsStatusFn({ data: {} })));

export const listTargets = async (
    params: QueryActAsTargetDTO,
): Promise<PaginatedResponse<ResponseActAsTargetDTO, QueryActAsTargetDTO>> =>
    unwrapBff(await actAsTargetsFn({ data: { query: params as never } })) as unknown as PaginatedResponse<
        ResponseActAsTargetDTO,
        QueryActAsTargetDTO
    >;

// Start and resume keep the act-as token on the server and rotate the session ID (ADR 0033 §7).
export const startSession = async (body: RequestActAsSessionStartDTO): Promise<ResponseActAsOpenDTO> =>
    ResponseActAsOpenSchema.parse(unwrapBff(await actAsStartFn({ data: { targetAccountId: body.target_account_id } })));

export const resumeSession = async (): Promise<ResponseActAsOpenDTO> =>
    ResponseActAsOpenSchema.parse(unwrapBff(await actAsResumeFn()));

/** Ends the act-as session of the current web session; the server holds the token. */
export const endSession = async (): Promise<ResponseActAsSessionEndDTO> =>
    unwrapBff(await actAsEndFn()) as unknown as ResponseActAsSessionEndDTO;
