import { apiFetch } from "@/lib/api";
import type {
    RequestAddressDTO,
    ResponseAddressItemDTO,
    ResponseAddressListDTO,
} from "@hris/shared/me/address/address.schema";

const BASE_PATH = "/me/addresses";

export const list = async (): Promise<ResponseAddressListDTO> =>
    apiFetch<ResponseAddressListDTO>(BASE_PATH);

export const create = async (body: RequestAddressDTO): Promise<ResponseAddressItemDTO> =>
    apiFetch<ResponseAddressItemDTO>(BASE_PATH, { method: "POST", json: body });

export const update = async (
    id: string,
    body: Partial<RequestAddressDTO>,
): Promise<ResponseAddressItemDTO> =>
    apiFetch<ResponseAddressItemDTO>(`${BASE_PATH}/${id}`, { method: "PATCH", json: body });

export const remove = async (id: string): Promise<void> =>
    apiFetch<void>(`${BASE_PATH}/${id}`, { method: "DELETE" });

export const setDefault = async (id: string): Promise<ResponseAddressItemDTO> =>
    apiFetch<ResponseAddressItemDTO>(`${BASE_PATH}/${id}/default`, { method: "PATCH" });
