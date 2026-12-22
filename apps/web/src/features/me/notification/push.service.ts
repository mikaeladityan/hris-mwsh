import { unwrapBff } from "@/lib/bff-result";
import type {
    RequestPushSubscriptionDTO,
    ResponsePushConfigDTO,
    ResponsePushSubscriptionDeletedDTO,
    ResponsePushSubscriptionDTO,
} from "@/lib/contract-types";
import { pushConfigFn, pushRegisterFn, pushRemoveFn, pushStatusFn } from "./push.functions";

export const config = async (): Promise<ResponsePushConfigDTO> => unwrapBff(await pushConfigFn({ data: {} }));

export const register = async (body: RequestPushSubscriptionDTO): Promise<ResponsePushSubscriptionDTO> =>
    unwrapBff(await pushRegisterFn({ data: { body } }));

/** Throws `ApiClientError` 404 when this browser has no row for the token account. */
export const status = async (endpointHash: string): Promise<ResponsePushSubscriptionDTO> =>
    unwrapBff(await pushStatusFn({ data: { params: { endpoint_hash: endpointHash } } }));

export const remove = async (endpointHash: string): Promise<ResponsePushSubscriptionDeletedDTO> =>
    unwrapBff(await pushRemoveFn({ data: { params: { endpoint_hash: endpointHash } } }));
