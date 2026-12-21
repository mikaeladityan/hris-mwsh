import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryActAsTargetDTO,
    RequestActAsSessionStartDTO,
    ResponseActAsSessionEndDTO,
    ResponseActAsStatusDTO,
    ResponseActAsTargetListDTO,
} from "@/lib/contract-types";
import { actAsEndFn, actAsResumeFn, actAsStartFn, actAsStatusFn, actAsTargetsFn } from "./act-as.functions";
import type { ResponseActAsOpenDTO } from "./act-as.schema";

// The wire carries `started_at` and `expires_at` as ISO strings; the callers read them as such.
export const status = async (): Promise<ResponseActAsStatusDTO> =>
    unwrapBff(await actAsStatusFn({ data: {} }));

export const listTargets = async (params: QueryActAsTargetDTO): Promise<ResponseActAsTargetListDTO> =>
    unwrapBff(await actAsTargetsFn({ data: { query: params } }));

// Start and resume keep the act-as token on the server and rotate the session ID (ADR 0033 §7).
export const startSession = async (body: RequestActAsSessionStartDTO): Promise<ResponseActAsOpenDTO> =>
    unwrapBff(await actAsStartFn({ data: { targetAccountId: body.target_account_id } }));

export const resumeSession = async (): Promise<ResponseActAsOpenDTO> =>
    unwrapBff(await actAsResumeFn());

/** Ends the act-as session of the current web session; the server holds the token. */
export const endSession = async (): Promise<ResponseActAsSessionEndDTO> =>
    unwrapBff(await actAsEndFn());
