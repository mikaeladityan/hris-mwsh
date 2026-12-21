import { unwrapBff } from "@/lib/bff-result";
import type {
    RequestAddressDTO,
    ResponseAddressItemDTO,
    ResponseAddressListDTO,
} from "@hris/shared/me/address/address.schema";
import {
    addressCreateFn,
    addressListFn,
    addressRemoveFn,
    addressSetDefaultFn,
    addressUpdateFn,
} from "./address.functions";

export const list = async (): Promise<ResponseAddressListDTO> =>
    unwrapBff(await addressListFn({ data: {} })) as unknown as ResponseAddressListDTO;

export const create = async (body: RequestAddressDTO): Promise<ResponseAddressItemDTO> =>
    unwrapBff(await addressCreateFn({ data: { body: body as never } })) as unknown as ResponseAddressItemDTO;

export const update = async (
    id: string,
    body: Partial<RequestAddressDTO>,
): Promise<ResponseAddressItemDTO> =>
    unwrapBff(await addressUpdateFn({ data: { params: { id }, body: body as never } })) as unknown as ResponseAddressItemDTO;

export const remove = async (id: string): Promise<void> => {
    unwrapBff(await addressRemoveFn({ data: { params: { id } } }));
};

export const setDefault = async (id: string): Promise<ResponseAddressItemDTO> =>
    unwrapBff(await addressSetDefaultFn({ data: { params: { id } } })) as unknown as ResponseAddressItemDTO;
