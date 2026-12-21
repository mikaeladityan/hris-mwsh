import { unwrapBff } from "@/lib/bff-result";
import type { RequestAddressFormValues as RequestAddressDTO } from "@hris/shared/me/address/address.schema";
import type { ResponseAddressItemDTO, ResponseAddressListDTO } from "@/lib/contract-types";
import {
    addressCreateFn,
    addressListFn,
    addressRemoveFn,
    addressSetDefaultFn,
    addressUpdateFn,
} from "./address.functions";

export const list = async (): Promise<ResponseAddressListDTO> =>
    unwrapBff(await addressListFn({ data: {} }));

export const create = async (body: RequestAddressDTO): Promise<ResponseAddressItemDTO> =>
    // The contract requires `is_default`; the form DTO leaves it optional (the schema default is false).
    unwrapBff(await addressCreateFn({ data: { body: { ...body, is_default: body.is_default ?? false } } }));

export const update = async (
    id: string,
    body: Partial<RequestAddressDTO>,
): Promise<ResponseAddressItemDTO> =>
    unwrapBff(await addressUpdateFn({ data: { params: { id }, body } }));

export const remove = async (id: string): Promise<void> => {
    unwrapBff(await addressRemoveFn({ data: { params: { id } } }));
};

export const setDefault = async (id: string): Promise<ResponseAddressItemDTO> =>
    unwrapBff(await addressSetDefaultFn({ data: { params: { id } } }));
